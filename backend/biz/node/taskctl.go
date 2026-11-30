package node

// 扫描稳定性:暂停 / 恢复 / 断点续扫 / 失败重试 / 中断自动续扫
//
//   - agent 每完成一个目标上报 checkpoint(目标键),平台累积在 scan_tasks.checkpoint
//   - 暂停:状态置 paused,向节点发 {"action":"pause","attempt":N},agent 停止并回报 paused
//   - 恢复 / 重试:attempt+1,带 skip=已完成目标 重新下发(可换节点);旧 attempt 的结果一律丢弃,
//     并向旧节点发 supersede 让残留执行停止
//   - 失败:剩余重试次数 > 0 时进入 retry_wait,按 backoff*2^n 延迟后自动续扫
//   - 中断:节点离线,或节点心跳里没有这个运行中任务(agent 重启)→ interrupted,
//     开启 scan.auto_resume 时自动续扫到在线节点

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	data "github.com/Gh0xE9/NextAssets/backend/db"
	"gorm.io/gorm"
)

// 可暂停 / 可恢复的状态
var (
	pausableStatus  = []string{"pending", "dispatched", "running", "interrupted", "retry_wait"}
	resumableStatus = []string{"paused", "interrupted", "failed", "retry_wait"}
)

func inList(s string, list []string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// publishControl 向任务所在节点发送控制消息(普通 NATS,节点只能订阅自己的)
func publishControl(nodeID *uint, taskID uint, action string, attempt int) {
	nc := data.NATSConn()
	if nc == nil || nodeID == nil {
		return
	}
	body, _ := json.Marshal(map[string]any{"task_id": taskID, "action": action, "attempt": attempt})
	_ = nc.Publish(CancelSubject(nodeID, taskID), body)
}

func taskLog(db *gorm.DB, taskID uint, msg string) {
	line, _ := json.Marshal(map[string]string{"message": msg})
	db.Create(&ScanTaskLog{TaskID: taskID, Line: string(line)})
	if rc := data.RedisClient(); rc != nil {
		key := fmt.Sprintf("scanlog:%d", taskID)
		if rc.RPush(context.Background(), key, string(line)).Err() == nil {
			rc.LTrim(context.Background(), key, -2000, -1)
		}
	}
}

// PauseTask 暂停任务:已完成的目标保留在断点中
func (p *Publisher) PauseTask(id uint) (*ScanTask, error) {
	var task ScanTask
	if err := p.db.First(&task, id).Error; err != nil {
		return nil, fmt.Errorf("Task not found")
	}
	if !inList(task.Status, pausableStatus) {
		return &task, fmt.Errorf("cannot pause in state %s", task.Status)
	}
	if err := p.db.Model(&task).Updates(map[string]any{"status": "paused", "next_retry_at": nil}).Error; err != nil {
		return nil, err
	}
	publishControl(task.NodeID, task.ID, "pause", task.Attempt)
	taskLog(p.db, task.ID, fmt.Sprintf("Task paused (attempt %d, %d targets done)", task.Attempt, task.DoneTargets))
	task.Status = "paused"
	return &task, nil
}

// ResumeTask 恢复 / 重试任务:跳过断点中已完成的目标,attempt+1 重新下发。
// preferNode 为 nil 时优先原节点,原节点不在线则选在线且负载最低的节点。
func (p *Publisher) ResumeTask(id uint, reason string) (*ScanTask, error) {
	var task ScanTask
	if err := p.db.First(&task, id).Error; err != nil {
		return nil, fmt.Errorf("Task not found")
	}
	if !inList(task.Status, resumableStatus) {
		return &task, fmt.Errorf("cannot resume in state %s", task.Status)
	}
	node, err := p.pickResumeNode(task.NodeID)
	if err != nil {
		return &task, err
	}
	var params TaskParams
	_ = json.Unmarshal([]byte(task.Params), &params)
	var targets []string
	_ = json.Unmarshal([]byte(task.Targets), &targets)
	skip := checkpointKeys(task.Checkpoint)

	oldNode, oldAttempt := task.NodeID, task.Attempt
	if oldAttempt <= 0 {
		oldAttempt = 1
	}
	attempt := oldAttempt + 1
	payload := taskPayload{
		TaskID:     task.ID,
		Name:       task.Name,
		NodeID:     node.ID,
		Targets:    targets,
		Ports:      params.Ports,
		Threads:    params.Threads,
		Brute:      params.Brute,
		Tags:       params.Tags,
		Screenshot: params.Screenshot,
		DirScan:    params.DirScan,
		Crawl:      params.Crawl,
		TimeoutSec: params.TimeoutSec,
		Engine:     task.Engine,
		FscanOpts:  params.FscanOpts,
		Attempt:    attempt,
		Skip:       skip,
	}
	body, _ := json.Marshal(payload)
	js := p.jetstreamJS()
	if js == nil {
		return &task, fmt.Errorf("NATS is not connected")
	}
	// 先让旧执行停下(旧节点可能仍在跑 / 消息仍在队列)
	publishControl(oldNode, task.ID, "supersede", oldAttempt)
	updates := map[string]any{
		"attempt": attempt, "node_id": node.ID, "status": "dispatched",
		"next_retry_at": nil, "finished_at": nil,
	}
	updates["error"] = "" // 中断 / 失败原因已写入任务日志
	if err := p.db.Model(&task).Updates(updates).Error; err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := js.Publish(ctx, fmt.Sprintf("scan.tasks.%d", node.ID), body); err != nil {
		p.db.Model(&task).Updates(map[string]any{"status": "interrupted", "error": "Dispatch failed: " + err.Error()})
		return nil, fmt.Errorf("failed to dispatch task to node: %v", err)
	}
	label := map[string]string{"manual": "Manual resume", "retry": "Automatic retry", "auto": "Automatic resume after interruption"}[reason]
	if label == "" {
		label = reason
	}
	taskLog(p.db, task.ID, fmt.Sprintf("%s: attempt %d on node %s, skipping %d completed targets", label, attempt, node.Name, len(skip)))
	p.db.First(&task, id)
	return &task, nil
}

func (p *Publisher) pickResumeNode(prefer *uint) (*ScannerNode, error) {
	var n ScannerNode
	if prefer != nil {
		if err := p.db.Where("id = ? AND status = ?", *prefer, "online").First(&n).Error; err == nil {
			return &n, nil
		}
	}
	if err := p.db.Where("status = ?", "online").Order("active_tasks ASC, id ASC").First(&n).Error; err != nil {
		return nil, fmt.Errorf("no online node available")
	}
	return &n, nil
}

func checkpointKeys(cp string) []string {
	var keys []string
	if cp != "" {
		_ = json.Unmarshal([]byte(cp), &keys)
	}
	return keys
}

// addCheckpoint 记录一个已完成目标
func addCheckpoint(db *gorm.DB, taskID uint, key string) {
	key = strings.TrimSpace(key)
	if key == "" || len(key) > 300 {
		return
	}
	var t ScanTask
	if err := db.Select("id", "checkpoint").First(&t, taskID).Error; err != nil {
		return
	}
	keys := checkpointKeys(t.Checkpoint)
	for _, k := range keys {
		if k == key {
			return
		}
	}
	keys = append(keys, key)
	b, _ := json.Marshal(keys)
	db.Model(&ScanTask{}).Where("id = ?", taskID).UpdateColumns(map[string]any{"checkpoint": string(b), "done_targets": len(keys)})
}

// scheduleRetry 失败时按设置决定是否进入 retry_wait,返回 true 表示已安排重试
func scheduleRetry(db *gorm.DB, taskID uint, errMsg string) bool {
	if errMsg == "cancelled" || strings.Contains(errMsg, "invalid port parameter") || strings.Contains(errMsg, "unknown engine") ||
		strings.Contains(errMsg, "端口参数错误") || strings.Contains(errMsg, "未知引擎") {
		return false
	}
	var t ScanTask
	if err := db.Select("id", "retry_count").First(&t, taskID).Error; err != nil {
		return false
	}
	max, _ := strconv.Atoi(GetSetting(db, "scan.retry_max"))
	if t.RetryCount >= max {
		return false
	}
	base, _ := strconv.Atoi(GetSetting(db, "scan.retry_backoff_sec"))
	if base < 5 {
		base = 30
	}
	delay := time.Duration(base) * time.Second << t.RetryCount
	if delay > time.Hour {
		delay = time.Hour
	}
	next := time.Now().Add(delay)
	db.Model(&ScanTask{}).Where("id = ?", taskID).Updates(map[string]any{
		"status": "retry_wait", "error": errMsg, "retry_count": t.RetryCount + 1, "next_retry_at": &next,
	})
	taskLog(db, taskID, fmt.Sprintf("Failed: %s; automatic retry %[3]d/%[4]d in %[2]s (from checkpoint)", errMsg, delay, t.RetryCount+1, max))
	return true
}

// markInterrupted 任务执行中断(节点离线 / 节点重启后不再执行)
func markInterrupted(db *gorm.DB, t *ScanTask, why string) {
	res := db.Model(&ScanTask{}).Where("id = ? AND status IN ? AND attempt = ?", t.ID, []string{"dispatched", "running"}, t.Attempt).
		Updates(map[string]any{"status": "interrupted", "error": why})
	if res.RowsAffected > 0 {
		taskLog(db, t.ID, "Task interrupted: "+why+fmt.Sprintf(" (%d targets done; can resume from checkpoint)", t.DoneTargets))
	}
}

// checkMissingTasks 节点心跳里没有的"运行中"任务视为中断(agent 重启 / 崩溃)
func checkMissingTasks(db *gorm.DB, nodeID uint, reported []string) {
	running := map[string]bool{}
	for _, k := range reported {
		running[k] = true
	}
	var tasks []ScanTask
	db.Select("id", "attempt", "done_targets").Where("node_id = ? AND status = ? AND updated_at < ?", nodeID, "running", time.Now().Add(-45*time.Second)).Find(&tasks)
	for i := range tasks {
		a := tasks[i].Attempt
		if a <= 0 {
			a = 1
		}
		if !running[fmt.Sprintf("%d:%d", tasks[i].ID, a)] {
			markInterrupted(db, &tasks[i], "the node heartbeat no longer lists this task (the node may have restarted)")
		}
	}
}

// interruptNodeTasks 节点离线时其未完成任务置为中断
func interruptNodeTasks(db *gorm.DB, nodeIDs []uint) {
	if len(nodeIDs) == 0 {
		return
	}
	var tasks []ScanTask
	db.Select("id", "attempt", "done_targets").Where("node_id IN ? AND status IN ?", nodeIDs, []string{"dispatched", "running"}).Find(&tasks)
	for i := range tasks {
		markInterrupted(db, &tasks[i], "the executing node went offline")
	}
}

var schedOnce sync.Once

// StartTaskScheduler 每 5 秒处理到期的失败重试与中断自动续扫
func StartTaskScheduler(db *gorm.DB) {
	schedOnce.Do(func() {
		go func() {
			pub := NewPublisher(db, nil)
			t := time.NewTicker(5 * time.Second)
			defer t.Stop()
			for range t.C {
				runTaskScheduler(db, pub)
			}
		}()
	})
}

func runTaskScheduler(db *gorm.DB, pub *Publisher) {
	var due []ScanTask
	db.Select("id").Where("status = ? AND next_retry_at IS NOT NULL AND next_retry_at <= ?", "retry_wait", time.Now()).Limit(20).Find(&due)
	for _, t := range due {
		if _, err := pub.ResumeTask(t.ID, "retry"); err != nil {
			// 没有在线节点:30 秒后再试
			next := time.Now().Add(30 * time.Second)
			db.Model(&ScanTask{}).Where("id = ? AND status = ?", t.ID, "retry_wait").Update("next_retry_at", &next)
		}
	}
	runMonitors(db, pub)
	if GetSetting(db, "scan.auto_resume") != "true" {
		return
	}
	var interrupted []ScanTask
	db.Select("id").Where("status = ? AND updated_at < ?", "interrupted", time.Now().Add(-20*time.Second)).Limit(20).Find(&interrupted)
	for _, t := range interrupted {
		if _, err := pub.ResumeTask(t.ID, "auto"); err != nil {
			db.Model(&ScanTask{}).Where("id = ?", t.ID).Update("updated_at", time.Now()) // 没有在线节点,稍后再试
		}
	}
}

// versionAtLeast 比较 "1.2.0" 形式的版本号
func versionAtLeast(v, min string) bool {
	pa, pb := strings.Split(v, "."), strings.Split(min, ".")
	for i := 0; i < len(pb); i++ {
		var a, b int
		if i < len(pa) {
			a, _ = strconv.Atoi(pa[i])
		}
		b, _ = strconv.Atoi(pb[i])
		if a != b {
			return a > b
		}
	}
	return true
}
