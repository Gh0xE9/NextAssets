package node

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"github.com/nats-io/nats.go/jetstream"
	"gorm.io/gorm"
)

// resultEnvelope agent 上报结果信封
type resultEnvelope struct {
	Type    string          `json:"type"`
	TaskID  uint            `json:"task_id"`
	NodeID  uint            `json:"node_id"`
	Attempt int             `json:"attempt"`
	Ts      string          `json:"ts"`
	Data    json.RawMessage `json:"data"`
	Sig     string          `json:"sig"`
}

// statusData type=status
// 契约字段为 state;旧版 agent 发送 status,两者都接受
type statusData struct {
	State    string `json:"state"`
	Status   string `json:"status"`
	Progress int    `json:"progress"`
}

// doneData type=done
type doneData struct {
	Summary string `json:"summary"`
}

// errorData type=error
type errorData struct {
	Message string `json:"message"`
}

// heartbeatPayload 节点心跳
// 节点心跳:不携带明文 token,用 sig(HMAC)证明节点身份
type heartbeatPayload struct {
	NodeID      uint     `json:"node_id"`
	Hostname    string   `json:"hostname"`
	Version     string   `json:"version"`
	IP          string   `json:"ip"`
	ActiveTasks int      `json:"active_tasks"`
	MaxTasks    int      `json:"max_tasks"`
	Engines     string   `json:"engines"`
	Tasks       []string `json:"tasks"`
	Ts          string   `json:"ts"`
	Sig         string   `json:"sig"`
}

// StartConsumers 启动结果消费者、心跳消费者与节点 sweeper
func StartConsumers(db *gorm.DB) {
	go func() {
		for {
			js := data.JS()
			if js == nil {
				time.Sleep(5 * time.Second)
				continue
			}
			if err := startResultConsumer(db, js); err != nil {
				log.Printf("failed to start the result consumer: %v; retrying in 5s", err)
				time.Sleep(5 * time.Second)
				continue
			}
			return
		}
	}()
	go func() {
		for {
			js := data.JS()
			if js == nil {
				time.Sleep(5 * time.Second)
				continue
			}
			if err := startHeartbeatConsumer(db, js); err != nil {
				log.Printf("failed to start the heartbeat consumer: %v; retrying in 5s", err)
				time.Sleep(5 * time.Second)
				continue
			}
			return
		}
	}()
	go startNodeSweeper(db)
}

func startResultConsumer(db *gorm.DB, js jetstream.JetStream) error {
	consumerCfg := jetstream.ConsumerConfig{
		Durable:       "backend-results",
		FilterSubject: "scan.results.>",
		AckPolicy:     jetstream.AckExplicitPolicy,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	consumer, err := js.CreateOrUpdateConsumer(ctx, "SCAN_RESULTS", consumerCfg)
	if err != nil {
		return err
	}
	_, err = consumer.Consume(func(msg jetstream.Msg) {
		handleResult(db, msg)
	})
	if err != nil {
		return err
	}
	log.Println("scan.results consumer started")
	return nil
}

func handleResult(db *gorm.DB, msg jetstream.Msg) {
	var env resultEnvelope
	if err := json.Unmarshal(msg.Data(), &env); err != nil {
		log.Printf("failed to parse result envelope: %v", err)
		_ = msg.Ack()
		return
	}
	// 身份校验:信封必须由任务所属节点签名,否则丢弃(防止伪造资产/漏洞/任务状态)
	var task struct {
		Status  string
		NodeID  *uint
		Attempt int
	}
	if err := db.Model(&ScanTask{}).Select("status", "node_id", "attempt").Where("id = ?", env.TaskID).Take(&task).Error; err != nil {
		log.Printf("dropped result: task %d does not exist (node=%d)", env.TaskID, env.NodeID)
		_ = msg.Ack()
		return
	}
	if task.NodeID == nil || *task.NodeID != env.NodeID {
		log.Printf("dropped result: task %d does not belong to node %d", env.TaskID, env.NodeID)
		_ = msg.Ack()
		return
	}
	// 主题中的节点 ID 必须与信封一致(节点级 NATS 权限只允许发布 scan.results.<自己>.>);
	// 节点级凭据模式下拒绝旧格式主题
	if sn, ok := subjectNode(msg.Subject()); ok {
		if sn != env.NodeID {
			log.Printf("dropped result: subject %s does not match envelope node %d", msg.Subject(), env.NodeID)
			_ = msg.Ack()
			return
		}
	} else if PerNodeNATS() {
		log.Printf("dropped result: legacy subject %s is not accepted in per-node credential mode", msg.Subject())
		_ = msg.Ack()
		return
	}
	if !validSig(nodeKeyHash(db, env.NodeID), envelopeSigningString(env.Type, env.TaskID, env.NodeID, env.Ts, env.Attempt, env.Data), env.Sig) {
		log.Printf("dropped result: envelope signature check failed for task %d (node=%d, type=%s)", env.TaskID, env.NodeID, env.Type)
		_ = msg.Ack()
		return
	}
	// 旧执行(暂停恢复 / 重试前的 attempt)的结果一律丢弃,并让它停下
	envAttempt, taskAttempt := env.Attempt, task.Attempt
	if envAttempt <= 0 {
		envAttempt = 1
	}
	if taskAttempt <= 0 {
		taskAttempt = 1
	}
	if envAttempt < taskAttempt {
		if env.Type == "status" {
			publishControl(&env.NodeID, env.TaskID, "supersede", envAttempt)
		}
		_ = msg.Ack()
		return
	}
	// 已取消/已结束的任务:丢弃状态类消息(agent 重投的残留),避免把终态改回运行中
	if task.Status == "cancelled" {
		_ = msg.Ack()
		return
	}
	if (task.Status == "completed" || task.Status == "failed") && (env.Type == "status" || env.Type == "done" || env.Type == "error") {
		_ = msg.Ack()
		return
	}
	ctx := context.Background()

	switch env.Type {
	case "asset":
		handleAssetResult(db, env)
	case "vuln":
		var vuln model.Vuln
		if err := json.Unmarshal(env.Data, &vuln); err == nil {
			vuln.ID = 0
			if err := db.Create(&vuln).Error; err != nil {
				log.Printf("failed to store vulnerability (task=%d): %v", env.TaskID, err)
			} else {
				linkVulnTask(db, vuln.ID, env.TaskID)
			}
		}
	case "log":
		line := string(env.Data)
		// 所有扫描结果持久化:日志逐行入库(scan_task_logs),Redis 仅作实时尾读缓存
		db.Create(&ScanTaskLog{TaskID: env.TaskID, Line: line})
		if err := data.RedisClient().RPush(ctx, fmt.Sprintf("scanlog:%d", env.TaskID), line).Err(); err == nil {
			data.RedisClient().LTrim(ctx, fmt.Sprintf("scanlog:%d", env.TaskID), -2000, -1)
		} else {
			// Redis 失败时兜底追加到任务 ResultSummary
			db.Model(&ScanTask{}).Where("id = ?", env.TaskID).
				Update("result_summary", gorm.Expr("COALESCE(result_summary, '') || ?", "\n"+line))
		}
	case "checkpoint":
		var cp struct {
			Key string `json:"key"`
		}
		if json.Unmarshal(env.Data, &cp) == nil {
			addCheckpoint(db, env.TaskID, cp.Key)
		}
	case "paused":
		db.Model(&ScanTask{}).Where("id = ? AND status = ?", env.TaskID, "paused").Update("result_summary", "Paused; can resume from the checkpoint")
		taskLog(db, env.TaskID, "The node stopped execution; checkpoint saved")
	case "status":
		var sd statusData
		if err := json.Unmarshal(env.Data, &sd); err == nil {
			pct := sd.Progress
			if pct < 0 {
				pct = 0
			}
			if pct > 100 {
				pct = 100
			}
			state := sd.State
			if state == "" {
				state = sd.Status
			}
			updates := map[string]interface{}{"progress": pct}
			// 暂停后仍在途的进度消息只更新进度,不把状态改回运行中
			if state == "running" && task.Status != "paused" {
				updates["status"] = "running"
			}
			db.Model(&ScanTask{}).Where("id = ?", env.TaskID).Updates(updates)
			// started_at 只记第一次进入运行态的时间
			if state == "running" {
				db.Model(&ScanTask{}).Where("id = ? AND started_at IS NULL", env.TaskID).Update("started_at", time.Now())
			}
		}
	case "done":
		var dd doneData
		summary := ""
		if err := json.Unmarshal(env.Data, &dd); err == nil {
			summary = dd.Summary
		}
		now := time.Now()
		db.Model(&ScanTask{}).Where("id = ?", env.TaskID).
			Updates(map[string]interface{}{"status": "completed", "progress": 100, "result_summary": summary, "finished_at": &now, "error": "", "next_retry_at": nil})
		db.Model(&ScanTask{}).Where("id = ? AND started_at IS NULL", env.TaskID).Update("started_at", now)
		onTaskCompleted(db, env.TaskID)
		InvalidateDashboardCache()
	case "error":
		var ed errorData
		errMsg := "unknown error"
		if err := json.Unmarshal(env.Data, &ed); err == nil && ed.Message != "" {
			errMsg = ed.Message
		}
		if task.Status == "paused" {
			break // 暂停导致的中止
		}
		if scheduleRetry(db, env.TaskID, errMsg) {
			break
		}
		now := time.Now()
		db.Model(&ScanTask{}).Where("id = ?", env.TaskID).
			Updates(map[string]interface{}{"status": "failed", "error": errMsg, "finished_at": &now})
		InvalidateDashboardCache()
	default:
		log.Printf("unknown result type: %s (task=%d)", env.Type, env.TaskID)
	}
	_ = msg.Ack()
}

func handleAssetResult(db *gorm.DB, env resultEnvelope) {
	var asset model.Asset
	if err := json.Unmarshal(env.Data, &asset); err != nil {
		log.Printf("failed to parse asset data (task=%d): %v", env.TaskID, err)
		return
	}
	asset.ID = 0
	var webParts map[string][]json.RawMessage
	asset.Context, webParts = splitWebResults(asset.Context)
	if asset.Hash == "" {
		asset.Hash = fmt.Sprintf("%x", md5.Sum([]byte(asset.IP+"|"+asset.Domain)))
	}
	var existing model.Asset
	err := db.Where("hash = ?", asset.Hash).First(&existing).Error
	if err == nil {
		// 已存在则更新（保留主键、创建时间、人工备注;标签取并集,不丢失手工打的标签）
		asset.ID = existing.ID
		asset.CreateTime = existing.CreateTime
		asset.Note = existing.Note
		asset.Tags = mergeTags(existing.Tags, asset.Tags)
		if err := db.Save(&asset).Error; err != nil {
			log.Printf("failed to update asset (hash=%s): %v", asset.Hash, err)
		}
		recordIngestChanges(db, env.TaskID, &existing, &asset)
		linkAssetTask(db, asset.ID, env.TaskID)
		storeWebResults(db, asset.ID, env.TaskID, webParts)
		return
	}
	if err := db.Create(&asset).Error; err != nil {
		log.Printf("failed to store asset (hash=%s): %v", asset.Hash, err)
	} else {
		recordIngestChanges(db, env.TaskID, nil, &asset)
		linkAssetTask(db, asset.ID, env.TaskID)
		storeWebResults(db, asset.ID, env.TaskID, webParts)
	}
}

func startHeartbeatConsumer(db *gorm.DB, js jetstream.JetStream) error {
	consumerCfg := jetstream.ConsumerConfig{
		Durable:       "backend-heartbeats",
		FilterSubject: "nodes.heartbeat.>",
		AckPolicy:     jetstream.AckExplicitPolicy,
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	consumer, err := js.CreateOrUpdateConsumer(ctx, "NODE_EVENTS", consumerCfg)
	if err != nil {
		return err
	}
	_, err = consumer.Consume(func(msg jetstream.Msg) {
		var hb heartbeatPayload
		if err := json.Unmarshal(msg.Data(), &hb); err != nil {
			log.Printf("failed to parse heartbeat: %v", err)
			_ = msg.Ack()
			return
		}
		var node ScannerNode
		if err := db.First(&node, hb.NodeID).Error; err != nil {
			log.Printf("heartbeat from unknown node: %d", hb.NodeID)
			_ = msg.Ack()
			return
		}
		if !validSig(node.Token, heartbeatSigningString(&hb), hb.Sig) {
			log.Printf("node %d heartbeat signature check failed (token mismatch or outdated agent)", hb.NodeID)
			_ = msg.Ack()
			return
		}
		// 防重放:心跳时间与平台时间相差超过 5 分钟视为无效
		if ts, err := time.Parse(time.RFC3339, hb.Ts); err != nil || time.Since(ts) > 5*time.Minute || time.Until(ts) > 5*time.Minute {
			log.Printf("node %d heartbeat timestamp invalid or clock skew too large: %s", hb.NodeID, hb.Ts)
			_ = msg.Ack()
			return
		}
		now := time.Now()
		updates := map[string]interface{}{
			"status":         "online",
			"last_heartbeat": &now,
			"active_tasks":   hb.ActiveTasks,
		}
		if hb.IP != "" {
			updates["ip"] = hb.IP
		}
		if hb.Version != "" {
			updates["version"] = hb.Version
		}
		// 主机名单独存储,不覆盖用户在界面上设置的节点名称
		if hb.Hostname != "" {
			updates["hostname"] = hb.Hostname
		}
		if hb.MaxTasks > 0 {
			updates["max_tasks"] = hb.MaxTasks
		}
		if hb.Engines != "" {
			updates["engines"] = hb.Engines
		}
		if err := db.Model(&node).Updates(updates).Error; err != nil {
			log.Printf("failed to update node heartbeat: %v", err)
		}
		// 每次心跳都补发该节点所有已取消任务的取消通知:
		// agent 重启后内存取消集合为空,重投的已取消任务会占槽执行——心跳补发让它们立即中止
		var cancelledIDs []uint
		recent := time.Now().Add(-7 * 24 * time.Hour)
		db.Model(&ScanTask{}).Where("node_id = ? AND status = ? AND updated_at > ?", node.ID, "cancelled", recent).Pluck("id", &cancelledIDs)
		if nc := data.NATSConn(); nc != nil && len(cancelledIDs) > 0 {
			for _, tid := range cancelledIDs {
				_ = nc.Publish(CancelSubject(&node.ID, tid), []byte(fmt.Sprintf(`{"task_id":%d}`, tid)))
			}
		}
		// 已暂停的任务同样补发(agent 重启后队列中的旧消息不会再执行)
		var paused []ScanTask
		db.Select("id", "attempt").Where("node_id = ? AND status = ? AND updated_at > ?", node.ID, "paused", recent).Find(&paused)
		for _, t := range paused {
			publishControl(&node.ID, t.ID, "pause", t.Attempt)
		}
		if versionAtLeast(hb.Version, "1.2.0") {
			checkMissingTasks(db, node.ID, hb.Tasks)
		}
		_ = msg.Ack()
	})
	if err != nil {
		return err
	}
	log.Println("nodes.heartbeat consumer started")
	return nil
}

// startNodeSweeper 每 30 秒将超过 60 秒无心跳的节点标记为 offline
func startNodeSweeper(db *gorm.DB) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		threshold := time.Now().Add(-60 * time.Second)
		var goingOffline []uint
		db.Model(&ScannerNode{}).Where("status = ? AND last_heartbeat IS NOT NULL AND last_heartbeat < ?", "online", threshold).Pluck("id", &goingOffline)
		if err := db.Model(&ScannerNode{}).
			Where("status = ? AND last_heartbeat IS NOT NULL AND last_heartbeat < ?", "online", threshold).
			Update("status", "offline").Error; err != nil {
			log.Printf("offline-node sweep failed: %v", err)
		}
		interruptNodeTasks(db, goingOffline)
		// 超时无心跳且从未上线的节点标记 offline
		if err := db.Model(&ScannerNode{}).
			Where("status = ? AND last_heartbeat IS NULL AND updated_at < ?", "unknown", threshold).
			Update("status", "offline").Error; err != nil {
			log.Printf("offline-node sweep failed: %v", err)
		}
	}
}

// taskProjectID 查询任务归属项目(无关联返回 nil)
func taskProjectID(db *gorm.DB, taskID uint) *uint {
	var t ScanTask
	if err := db.Select("project_id").First(&t, taskID).Error; err != nil || t.ProjectID == nil {
		return nil
	}
	return t.ProjectID
}

// linkAssetTask 记录资产-任务来源(去重)
func linkAssetTask(db *gorm.DB, assetID int64, taskID uint) {
	if assetID <= 0 || taskID == 0 {
		return
	}
	var n int64
	db.Model(&AssetTask{}).Where("asset_id = ? AND task_id = ?", assetID, taskID).Count(&n)
	if n > 0 {
		db.Model(&AssetTask{}).Where("asset_id = ? AND task_id = ?", assetID, taskID).Update("last_seen", time.Now())
		return
	}
	db.Create(&AssetTask{AssetID: assetID, TaskID: taskID, ProjectID: taskProjectID(db, taskID)})
}

// linkVulnTask 记录漏洞-任务来源
func linkVulnTask(db *gorm.DB, vulnID int64, taskID uint) {
	if vulnID <= 0 || taskID == 0 {
		return
	}
	var n int64
	db.Model(&VulnTask{}).Where("vuln_id = ? AND task_id = ?", vulnID, taskID).Count(&n)
	if n > 0 {
		return
	}
	db.Create(&VulnTask{VulnID: vulnID, TaskID: taskID, ProjectID: taskProjectID(db, taskID)})
}

// InvalidateDashboardCache 任务结束后清理首页统计缓存,让新资产立即可见
func InvalidateDashboardCache() {
	if rc := data.RedisClient(); rc != nil {
		rc.Del(context.Background(), "dashboard:overview", "dashboard:trends", "dashboard:geographic", "dashboard:security", "assets:full_stats")
	}
}

// mergeTags 合并逗号分隔的标签(去重,保持原顺序)
func mergeTags(a, b string) string {
	seen := map[string]bool{}
	var out []string
	for _, part := range strings.Split(a+","+b, ",") {
		part = strings.TrimSpace(part)
		if part == "" || seen[part] {
			continue
		}
		seen[part] = true
		out = append(out, part)
	}
	joined := strings.Join(out, ",")
	if len(joined) > 255 {
		joined = joined[:255]
	}
	return joined
}
