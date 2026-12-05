package node

import (
	"crypto/md5"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
)

// ImportAsset is one parsed external scan result.
type ImportAsset struct {
	IP     string
	Domain string
	Port   int
	Source string
}

// Hash computes the dedupe key the same way the scanner pipeline does, so an
// imported asset merges with later rescans of the same endpoint.
func (a ImportAsset) Hash() string {
	if a.Port > 0 {
		return fmt.Sprintf("%x", md5.Sum([]byte(fmt.Sprintf("%s:%d", a.IP, a.Port))))
	}
	return fmt.Sprintf("%x", md5.Sum([]byte(a.IP+"|"+a.Domain)))
}

// RecordImportedAssets stores imported results as a completed placeholder task
// so the assets are project-scoped, listed in the task center, and visible to
// project users with access to that project. Rows without an IP are skipped
// (the assets table requires an inet IP); they are counted, not dropped silently.
func RecordImportedAssets(db *gorm.DB, name string, projectID *uint, source string, items []ImportAsset) (taskID, created, dup, skipped uint, err error) {
	if len(items) == 0 {
		return 0, 0, 0, 0, fmt.Errorf("no assets to import")
	}
	now := time.Now()
	task := ScanTask{
		Name:      name,
		ProjectID: projectID,
		Status:    "completed",
		Source:    "import",
		Progress:  100,
		StartedAt: &now,
	}
	if err := db.Create(&task).Error; err != nil {
		return 0, 0, 0, 0, fmt.Errorf("failed to create import task: %w", err)
	}

	created, dup = 0, 0
	for _, it := range items {
		if strings.TrimSpace(it.IP) == "" {
			// Domain-only rows cannot be stored (the ip column is inet NOT NULL);
			// they still participate in the rescan targets chosen by the caller.
			skipped++
			continue
		}
		ctxMap := map[string]any{"engine": "import", "source": source}
		if it.Port > 0 {
			ctxMap["port"] = it.Port
			ctxMap["ports"] = []string{fmt.Sprintf("%d", it.Port)}
		}
		if it.Domain != "" {
			ctxMap["domain"] = it.Domain
		}
		ctxJSON, _ := json.Marshal(ctxMap)
		a := model.Asset{
			Domain:     it.Domain,
			IP:         it.IP,
			Hash:       it.Hash(),
			Context:    string(ctxJSON),
			Status:     1,
			CreateTime: now,
			UpdateTime: now,
		}
		var existing model.Asset
		if err := db.Where("hash = ?", a.Hash).First(&existing).Error; err == nil {
			dup++
			linkAssetTask(db, existing.ID, task.ID)
			continue
		}
		if err := db.Create(&a).Error; err != nil {
			dup++
			continue
		}
		created++
		recordIngestChanges(db, task.ID, nil, &a)
		linkAssetTask(db, a.ID, task.ID)
	}
	task.ResultSummary = fmt.Sprintf("imported %d assets (%d duplicates, %d domain-only skipped, source %s)", created, dup, skipped, source)
	_ = db.Model(&task).Updates(map[string]any{"result_summary": task.ResultSummary}).Error
	InvalidateDashboardCache()
	return task.ID, created, dup, skipped, nil
}
