package vulnlink

import (
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
)

// BackfillResult is a summary of a backfill pass.
type BackfillResult struct {
	Vulns     int `json:"vulns"`
	Linked    int `json:"linked"`
	Unmatched int `json:"unmatched"`
}

// Backfill walks existing vulnerabilities and attaches them to assets
// using their text and, when available, the task they were reported on.
func Backfill(db *gorm.DB) (BackfillResult, error) {
	var res BackfillResult
	if db == nil {
		return res, nil
	}
	var vulns []model.Vuln
	if err := db.Find(&vulns).Error; err != nil {
		return res, err
	}
	res.Vulns = len(vulns)
	for _, v := range vulns {
		var taskID uint
		var row struct{ TaskID uint }
		if err := db.Table("vuln_tasks").Select("task_id").Where("vuln_id = ?", v.ID).Order("id ASC").Take(&row).Error; err == nil {
			taskID = row.TaskID
		}
		n, err := LinkVuln(db, v, taskID)
		if err != nil {
			return res, err
		}
		if n == 0 {
			res.Unmatched++
		} else {
			res.Linked += n
		}
	}
	return res, nil
}

// CountsByAsset returns the number of distinct vulns per asset ID.
func CountsByAsset(db *gorm.DB, assetIDs []int64) map[int64]int {
	out := map[int64]int{}
	if db == nil || len(assetIDs) == 0 {
		return out
	}
	var rows []struct {
		AssetsID int64
		N        int
	}
	db.Table("vuln_assets").
		Select("assets_id, COUNT(DISTINCT vuln_id) AS n").
		Where("assets_id IN ?", assetIDs).
		Group("assets_id").Scan(&rows)
	for _, r := range rows {
		out[r.AssetsID] = r.N
	}
	return out
}

// ListForAsset returns vulnerabilities linked to one asset, newest first.
func ListForAsset(db *gorm.DB, assetID int64) ([]model.Vuln, error) {
	var vulns []model.Vuln
	if db == nil || assetID <= 0 {
		return vulns, nil
	}
	err := db.Table("vuln").Distinct().
		Joins("JOIN vuln_assets ON vuln_assets.vuln_id = vuln.id").
		Where("vuln_assets.assets_id = ?", assetID).
		Order("vuln.id DESC").Find(&vulns).Error
	return vulns, err
}
