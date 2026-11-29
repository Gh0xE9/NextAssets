package node

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"github.com/nats-io/nats.go/jetstream"
	"gorm.io/gorm"
)

// resultEnvelope agent 上报结果信封
type resultEnvelope struct {
	Type   string          `json:"type"`
	TaskID uint            `json:"task_id"`
	NodeID uint            `json:"node_id"`
	Ts     string          `json:"ts"`
	Data   json.RawMessage `json:"data"`
}

// statusData type=status
type statusData struct {
	State    string `json:"state"`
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
type heartbeatPayload struct {
	NodeID      uint   `json:"node_id"`
	Token       string `json:"token"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	IP          string `json:"ip"`
	ActiveTasks int    `json:"active_tasks"`
	Ts          string `json:"ts"`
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
				log.Printf("启动结果消费者失败: %v，5秒后重试", err)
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
				log.Printf("启动心跳消费者失败: %v，5秒后重试", err)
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
	log.Println("scan.results 消费者已启动")
	return nil
}

func handleResult(db *gorm.DB, msg jetstream.Msg) {
	var env resultEnvelope
	if err := json.Unmarshal(msg.Data(), &env); err != nil {
		log.Printf("解析结果信封失败: %v", err)
		_ = msg.Ack()
		return
	}
	// 已取消的任务:丢弃一切后续消息(agent 重投的残留),避免污染状态
	var taskStatus struct{ Status string }
	if err := db.Model(&ScanTask{}).Select("status").First(&taskStatus, env.TaskID).Error; err == nil && taskStatus.Status == "cancelled" {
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
				log.Printf("写入漏洞失败(task=%d): %v", env.TaskID, err)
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
			updates := map[string]interface{}{"progress": pct}
			if sd.State == "running" {
				updates["status"] = "running"
				updates["started_at"] = time.Now()
			}
			db.Model(&ScanTask{}).Where("id = ?", env.TaskID).Updates(updates)
		}
	case "done":
		var dd doneData
		summary := ""
		if err := json.Unmarshal(env.Data, &dd); err == nil {
			summary = dd.Summary
		}
		now := time.Now()
		db.Model(&ScanTask{}).Where("id = ?", env.TaskID).
			Updates(map[string]interface{}{"status": "completed", "progress": 100, "result_summary": summary, "finished_at": &now})
	case "error":
		var ed errorData
		errMsg := "unknown error"
		if err := json.Unmarshal(env.Data, &ed); err == nil && ed.Message != "" {
			errMsg = ed.Message
		}
		now := time.Now()
		db.Model(&ScanTask{}).Where("id = ?", env.TaskID).
			Updates(map[string]interface{}{"status": "failed", "error": errMsg, "finished_at": &now})
	default:
		log.Printf("未知结果类型: %s (task=%d)", env.Type, env.TaskID)
	}
	_ = msg.Ack()
}

func handleAssetResult(db *gorm.DB, env resultEnvelope) {
	var asset model.Asset
	if err := json.Unmarshal(env.Data, &asset); err != nil {
		log.Printf("解析资产数据失败(task=%d): %v", env.TaskID, err)
		return
	}
	asset.ID = 0
	if asset.Hash == "" {
		asset.Hash = fmt.Sprintf("%x", md5.Sum([]byte(asset.IP+"|"+asset.Domain)))
	}
	var existing model.Asset
	err := db.Where("hash = ?", asset.Hash).First(&existing).Error
	if err == nil {
		// 已存在则更新（保留主键与创建时间）
		asset.ID = existing.ID
		asset.CreateTime = existing.CreateTime
		if err := db.Save(&asset).Error; err != nil {
			log.Printf("更新资产失败(hash=%s): %v", asset.Hash, err)
		}
		linkAssetTask(db, asset.ID, env.TaskID)
		return
	}
	if err := db.Create(&asset).Error; err != nil {
		log.Printf("写入资产失败(hash=%s): %v", asset.Hash, err)
	} else {
		linkAssetTask(db, asset.ID, env.TaskID)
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
			log.Printf("解析心跳失败: %v", err)
			_ = msg.Ack()
			return
		}
		var node ScannerNode
		if err := db.First(&node, hb.NodeID).Error; err != nil {
			log.Printf("心跳来自未知节点: %d", hb.NodeID)
			_ = msg.Ack()
			return
		}
		if node.Token != hb.Token {
			log.Printf("节点 %d 心跳 token 校验失败", hb.NodeID)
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
		if hb.Name != "" {
			updates["name"] = hb.Name
		}
		// 节点从离线转为上线时,自动补发该节点所有已取消任务的取消通知,
		// 让 agent(可能刚重启,内存取消集合为空)立即中止这些任务
		wasOnline := node.Status == "online"
		if err := db.Model(&node).Updates(updates).Error; err != nil {
			log.Printf("更新节点心跳失败: %v", err)
		}
		if !wasOnline {
			var cancelledIDs []uint
			db.Model(&ScanTask{}).Where("node_id = ? AND status = ?", node.ID, "cancelled").Pluck("id", &cancelledIDs)
			if nc := data.NATSConn(); nc != nil {
				for _, tid := range cancelledIDs {
					_ = nc.Publish(fmt.Sprintf("scan.cancel.%d", tid), []byte(fmt.Sprintf(`{"task_id":%d}`, tid)))
				}
				if len(cancelledIDs) > 0 {
					log.Printf("节点 %d 上线,补发 %d 条取消通知", node.ID, len(cancelledIDs))
				}
			}
		}
		_ = msg.Ack()
	})
	if err != nil {
		return err
	}
	log.Println("nodes.heartbeat 消费者已启动")
	return nil
}

// startNodeSweeper 每 30 秒将超过 60 秒无心跳的节点标记为 offline
func startNodeSweeper(db *gorm.DB) {
	ticker := time.NewTicker(30 * time.Second)
	defer ticker.Stop()
	for range ticker.C {
		threshold := time.Now().Add(-60 * time.Second)
		if err := db.Model(&ScannerNode{}).
			Where("status = ? AND last_heartbeat IS NOT NULL AND last_heartbeat < ?", "online", threshold).
			Update("status", "offline").Error; err != nil {
			log.Printf("节点离线扫描失败: %v", err)
		}
		// 超时无心跳且从未上线的节点标记 offline
		if err := db.Model(&ScannerNode{}).
			Where("status = ? AND last_heartbeat IS NULL AND updated_at < ?", "unknown", threshold).
			Update("status", "offline").Error; err != nil {
			log.Printf("节点离线扫描失败: %v", err)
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
