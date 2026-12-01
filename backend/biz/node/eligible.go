package node

import (
	"fmt"
	"time"

	"gorm.io/gorm"
)

// ScopeEligible limits a query to nodes that may receive new scan work:
// online, not user-disabled, and not archived.
func ScopeEligible(db *gorm.DB) *gorm.DB {
	return db.Where("status = ? AND disabled_at IS NULL AND archived_at IS NULL", "online")
}

// IsEligible reports whether a loaded node can be assigned new work.
func IsEligible(n *ScannerNode) bool {
	return n != nil && n.Status == "online" && n.DisabledAt == nil && n.ArchivedAt == nil
}

// CountEligible returns how many nodes can currently take new work.
func CountEligible(db *gorm.DB) (int64, error) {
	var n int64
	err := ScopeEligible(db.Model(&ScannerNode{})).Count(&n).Error
	return n, err
}

// NodeAssignError is a user-facing reason a specific node cannot take work.
func NodeAssignError(n *ScannerNode) error {
	if n == nil {
		return fmt.Errorf("node not found")
	}
	if n.ArchivedAt != nil {
		return fmt.Errorf("node %s is archived", n.Name)
	}
	if n.DisabledAt != nil {
		return fmt.Errorf("node %s is disabled", n.Name)
	}
	if n.Status != "online" {
		return fmt.Errorf("node %s is offline", n.Name)
	}
	return nil
}

// pendingReassignStatus are tasks that have not started on a node yet (or
// are waiting to be retried) and can be moved off a disabled node.
var pendingReassignStatus = []string{"pending", "retry_wait", "interrupted"}

// DisableNode marks a node as disabled so it is skipped by dispatch, the
// work queue, and auto-scaling assignment.
//
// In-flight dispatched or running tasks are left to finish on that node
// (same idea as leaving a still-working node alone, rather than the
// force-delete / offline path that requeues mid-flight work). Pending,
// retrying, or interrupted tasks assigned to it are unassigned so another
// eligible node can pick them up. EnableNode returns the node to the pool.
func DisableNode(db *gorm.DB, id uint) (*ScannerNode, int64, error) {
	var n ScannerNode
	if err := db.First(&n, id).Error; err != nil {
		return nil, 0, err
	}
	if n.ArchivedAt != nil {
		return nil, 0, fmt.Errorf("archived nodes cannot be disabled")
	}
	now := time.Now()
	if err := db.Model(&ScannerNode{}).Where("id = ?", id).Update("disabled_at", now).Error; err != nil {
		return nil, 0, err
	}
	n.DisabledAt = &now

	var pending []ScanTask
	if err := db.Select("id").Where("node_id = ? AND status IN ?", id, pendingReassignStatus).Find(&pending).Error; err != nil {
		return &n, 0, err
	}
	if len(pending) == 0 {
		return &n, 0, nil
	}
	ids := make([]uint, 0, len(pending))
	for _, t := range pending {
		ids = append(ids, t.ID)
	}
	res := db.Model(&ScanTask{}).Where("id IN ?", ids).
		Updates(map[string]any{"node_id": nil, "error": "queued: node disabled, waiting for another node"})
	if res.Error != nil {
		return &n, 0, res.Error
	}
	for _, id := range ids {
		taskLog(db, id, "Node "+n.Name+" was disabled; this task was returned to the queue")
	}
	return &n, res.RowsAffected, nil
}

// EnableNode clears the disabled flag so the node can receive new work again
// once it is online.
func EnableNode(db *gorm.DB, id uint) (*ScannerNode, error) {
	var n ScannerNode
	if err := db.First(&n, id).Error; err != nil {
		return nil, err
	}
	if err := db.Model(&ScannerNode{}).Where("id = ?", id).Update("disabled_at", nil).Error; err != nil {
		return nil, err
	}
	n.DisabledAt = nil
	return &n, nil
}
