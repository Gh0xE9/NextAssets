package node

import (
	"strings"
	"time"

	"gorm.io/gorm"
)

// ArchiveByInstanceIDs marks scanner nodes whose cloud instance was
// terminated. Local nodes (no instance_id) and already archived rows
// are left untouched. Status becomes "terminated".
func ArchiveByInstanceIDs(db *gorm.DB, instanceIDs []string) int64 {
	ids := uniqueIDs(instanceIDs)
	if db == nil || len(ids) == 0 {
		return 0
	}
	now := time.Now()
	res := db.Model(&ScannerNode{}).
		Where("archived_at IS NULL AND instance_id <> '' AND instance_id IN ?", ids).
		Updates(map[string]any{"archived_at": now, "status": "terminated", "active_tasks": 0, "updated_at": now})
	return res.RowsAffected
}

// ReconcileAccountInstances archives cloud nodes for accountID whose
// instance is missing from a successful DescribeInstances result, or whose
// state is already terminated/shutting down. liveIDs should contain only
// instances that are still present and not in a terminal state.
func ReconcileAccountInstances(db *gorm.DB, accountID uint, liveIDs []string) int64 {
	if db == nil || accountID == 0 {
		return 0
	}
	q := db.Model(&ScannerNode{}).
		Where("archived_at IS NULL AND cloud_account_id = ? AND instance_id <> ''", accountID)
	live := uniqueIDs(liveIDs)
	if len(live) > 0 {
		q = q.Where("instance_id NOT IN ?", live)
	}
	now := time.Now()
	res := q.Updates(map[string]any{"archived_at": now, "status": "terminated", "active_tasks": 0, "updated_at": now})
	return res.RowsAffected
}

func uniqueIDs(ids []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, id := range ids {
		id = strings.TrimSpace(id)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		out = append(out, id)
	}
	return out
}

// InstanceStateGone reports whether a cloud instance state means the
// machine will not run a scanner again (terminated / shutting down / missing).
func InstanceStateGone(state string) bool {
	switch strings.ToLower(strings.TrimSpace(state)) {
	case "terminated", "shutting-down", "terminating", "shutdown", "missing", "launch_failed":
		return true
	default:
		return false
	}
}
