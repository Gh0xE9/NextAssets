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
	"github.com/Gh0xE9/NextAssets/backend/biz/vulnlink"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"github.com/nats-io/nats.go/jetstream"
	"gorm.io/gorm"
)

type resultEnvelope struct {
	Type    string          `json:"type"`
	TaskID  uint            `json:"task_id"`
	NodeID  uint            `json:"node_id"`
	Attempt int             `json:"attempt"`
	Ts      string          `json:"ts"`
	Data    json.RawMessage `json:"data"`
	Sig     string          `json:"sig"`
}

type statusData struct {
	State    string `json:"state"`
	Status   string `json:"status"`
	Progress int    `json:"progress"`
}

type doneData struct {
	Summary string `json:"summary"`
}

type errorData struct {
	Message string `json:"message"`
}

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
			res, err := vulnlink.Store(db, vuln, env.TaskID)
			if err != nil {
				log.Printf("failed to store vulnerability (task=%d): %v", env.TaskID, err)
			} else if res.Dropped {
				log.Printf("dropped uncorroborated vulnerability (task=%d name=%s)", env.TaskID, vuln.Name)
			} else {
				var ids []int64
				if res.Linked > 0 && res.Vuln.ID > 0 {
					var rows []model.VulnAssets
					db.Where("vuln_id = ?", res.Vuln.ID).Find(&rows)
					for _, r := range rows {
						ids = append(ids, r.AssetsID)
					}
				}
				if res.Created {
					NotifyNewVuln(db, env.TaskID, res.Vuln.Name, res.Vuln.Risk, ids)
				}
			}
		}
	case "log":
		line := string(env.Data)

		db.Create(&ScanTaskLog{TaskID: env.TaskID, Line: line})
		if err := data.RedisClient().RPush(ctx, fmt.Sprintf("scanlog:%d", env.TaskID), line).Err(); err == nil {
			data.RedisClient().LTrim(ctx, fmt.Sprintf("scanlog:%d", env.TaskID), -2000, -1)
		} else {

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

			if state == "running" && task.Status != "paused" {
				updates["status"] = "running"
			}
			db.Model(&ScanTask{}).Where("id = ?", env.TaskID).Updates(updates)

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
		clearFalseHeartbeatInterrupt(db, env.TaskID)
		onTaskCompleted(db, env.TaskID)
		InvalidateDashboardCache()
	case "error":
		var ed errorData
		errMsg := "unknown error"
		if err := json.Unmarshal(env.Data, &ed); err == nil && ed.Message != "" {
			errMsg = ed.Message
		}
		if task.Status == "paused" {
			break
		}
		if scheduleRetry(db, env.TaskID, errMsg) {
			break
		}
		now := time.Now()
		db.Model(&ScanTask{}).Where("id = ?", env.TaskID).
			Updates(map[string]interface{}{"status": "failed", "error": errMsg, "finished_at": &now})
		var failed ScanTask
		if db.First(&failed, env.TaskID).Error == nil {
			NotifyTaskFinished(db, &failed, false)
		}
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
		mergeIncomingAsset(&existing, &asset)
		if err := db.Save(&asset).Error; err != nil {
			log.Printf("failed to update asset (hash=%s): %v", asset.Hash, err)
		}
		recordIngestChanges(db, env.TaskID, &existing, &asset)
		linkAssetTask(db, asset.ID, env.TaskID)
		storeWebResults(db, asset.ID, env.TaskID, webParts)
		return
	}
	if err := db.Create(&asset).Error; err != nil {
		// Handle concurrent duplicate-hash insert race by re-fetching and merging.
		var raced model.Asset
		if db.Where("hash = ?", asset.Hash).First(&raced).Error == nil {
			mergeIncomingAsset(&raced, &asset)
			_ = db.Save(&asset).Error
			recordIngestChanges(db, env.TaskID, &raced, &asset)
			linkAssetTask(db, asset.ID, env.TaskID)
			storeWebResults(db, asset.ID, env.TaskID, webParts)
			return
		}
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

		var cancelledIDs []uint
		recent := time.Now().Add(-7 * 24 * time.Hour)
		db.Model(&ScanTask{}).Where("node_id = ? AND status = ? AND updated_at > ?", node.ID, "cancelled", recent).Pluck("id", &cancelledIDs)
		if nc := data.NATSConn(); nc != nil && len(cancelledIDs) > 0 {
			for _, tid := range cancelledIDs {
				_ = nc.Publish(CancelSubject(&node.ID, tid), []byte(fmt.Sprintf(`{"task_id":%d}`, tid)))
			}
		}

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
		if len(goingOffline) > 0 {
			NotifyNodeOffline(db, goingOffline)
		}
		interruptNodeTasks(db, goingOffline)

		if err := db.Model(&ScannerNode{}).
			Where("status = ? AND last_heartbeat IS NULL AND updated_at < ?", "unknown", threshold).
			Update("status", "offline").Error; err != nil {
			log.Printf("offline-node sweep failed: %v", err)
		}
	}
}

func taskProjectID(db *gorm.DB, taskID uint) *uint {
	var t ScanTask
	if err := db.Select("project_id").First(&t, taskID).Error; err != nil || t.ProjectID == nil {
		return nil
	}
	return t.ProjectID
}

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

func InvalidateDashboardCache() {
	if rc := data.RedisClient(); rc != nil {
		rc.Del(context.Background(), "dashboard:overview", "dashboard:overview:v2", "dashboard:trends", "dashboard:geographic", "dashboard:security", "assets:full_stats")
	}
}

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
	if runes := []rune(joined); len(runes) > 255 {
		joined = string(runes[:255])
	}
	return joined
}
