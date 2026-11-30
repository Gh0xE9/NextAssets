package node

import (
	"time"

	"gorm.io/gorm"
)

// AutoResumeOverride lets another module (the auto-scaling controller) force
// interrupted tasks to resume on new nodes even when scan.auto_resume is off.
var AutoResumeOverride func(db *gorm.DB) bool

func autoResumeEnabled(db *gorm.DB) bool {
	if GetSetting(db, "scan.auto_resume") == "true" {
		return true
	}
	return AutoResumeOverride != nil && AutoResumeOverride(db)
}

// stalePendingAge is how long a task may sit in "pending" on a lost node before
// it is treated as interrupted. CreateTask moves a task to "dispatched" right
// after publishing, so a pending task this old never reached its node.
const stalePendingAge = 2 * time.Minute

// RequeueNodeTasks hands the unfinished work of nodes that are gone (offline,
// stopped or terminated) back to the scheduler. Dispatched and running tasks
// become "interrupted" for their current attempt, so the scheduler resumes them
// from their checkpoint on another online node with attempt+1; results that the
// old attempt sends later are discarded by the consumer, and completed targets
// are skipped through the checkpoint, so nothing is rerun or duplicated.
// Pending tasks that never reached the lost node are requeued the same way.
// It returns how many tasks were requeued.
func RequeueNodeTasks(db *gorm.DB, nodeIDs []uint, why string) int {
	if len(nodeIDs) == 0 {
		return 0
	}
	if why == "" {
		why = "the executing node went offline"
	}
	n := 0
	var tasks []ScanTask
	db.Select("id", "attempt", "done_targets").Where("node_id IN ? AND status IN ?", nodeIDs, []string{"dispatched", "running"}).Find(&tasks)
	for i := range tasks {
		res := db.Model(&ScanTask{}).Where("id = ? AND status IN ? AND attempt = ?", tasks[i].ID, []string{"dispatched", "running"}, tasks[i].Attempt).
			Updates(map[string]any{"status": "interrupted", "error": why})
		if res.RowsAffected > 0 {
			n++
			taskLog(db, tasks[i].ID, "Task interrupted: "+why+" (requeued; it resumes from its checkpoint on another node)")
		}
	}
	var pending []ScanTask
	db.Select("id").Where("node_id IN ? AND status = ? AND created_at < ?", nodeIDs, "pending", time.Now().Add(-stalePendingAge)).Find(&pending)
	for _, t := range pending {
		res := db.Model(&ScanTask{}).Where("id = ? AND status = ?", t.ID, "pending").Updates(map[string]any{"status": "interrupted", "error": why})
		if res.RowsAffected > 0 {
			n++
			taskLog(db, t.ID, "Task requeued: "+why)
		}
	}
	return n
}

// MarkNodesLost marks nodes offline and requeues their unfinished tasks.
func MarkNodesLost(db *gorm.DB, nodeIDs []uint, why string) int {
	if len(nodeIDs) == 0 {
		return 0
	}
	db.Model(&ScannerNode{}).Where("id IN ?", nodeIDs).Updates(map[string]any{"status": "offline", "active_tasks": 0})
	return RequeueNodeTasks(db, nodeIDs, why)
}

// QueuedTaskCount counts tasks waiting for a node to resume them: interrupted
// or waiting for a retry.
func QueuedTaskCount(db *gorm.DB) int64 {
	var n int64
	db.Model(&ScanTask{}).Where("status IN ?", []string{"interrupted", "retry_wait"}).Count(&n)
	return n
}

// BusyNodeIDs returns nodes that currently have dispatched or running tasks.
func BusyNodeIDs(db *gorm.DB, nodeIDs []uint) map[uint]bool {
	out := map[uint]bool{}
	if len(nodeIDs) == 0 {
		return out
	}
	var ids []uint
	db.Model(&ScanTask{}).Where("node_id IN ? AND status IN ?", nodeIDs, []string{"dispatched", "running", "pausing"}).Distinct("node_id").Pluck("node_id", &ids)
	for _, id := range ids {
		out[id] = true
	}
	return out
}

// ForceRequeueNodeTasks is used when a node is force-deleted: every unfinished
// task (including fresh pending and pausing work) is handed back to the scheduler.
func ForceRequeueNodeTasks(db *gorm.DB, nodeIDs []uint, why string) int {
	n := RequeueNodeTasks(db, nodeIDs, why)
	if len(nodeIDs) == 0 {
		return n
	}
	var extra []ScanTask
	db.Select("id", "status").Where("node_id IN ? AND status IN ?", nodeIDs, []string{"pending", "pausing", "paused"}).Find(&extra)
	for _, t := range extra {
		res := db.Model(&ScanTask{}).Where("id = ? AND status IN ?", t.ID, []string{"pending", "pausing", "paused"}).
			Updates(map[string]any{"status": "interrupted", "error": why})
		if res.RowsAffected > 0 {
			n++
			taskLog(db, t.ID, "Task requeued: "+why)
		}
	}
	return n
}
