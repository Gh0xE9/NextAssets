package vulnlink

import (
	"log"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
)

// CleanupResult summarizes a noise-reduction pass over existing vulns.
type CleanupResult struct {
	Scanned    int `json:"scanned"`
	Dropped    int `json:"dropped"`
	Unlinked   int `json:"unlinked"`
	Merged     int `json:"merged"`
	Kept       int `json:"kept"`
}

// CleanupNoisy detaches or removes uncorroborated and duplicate vulnerability
// rows. It does not delete assets or findings that still have at least one
// corroborated asset link. Safe to run on every boot and on an existing
// install that accumulated repeated fscan false positives.
func CleanupNoisy(db *gorm.DB) (CleanupResult, error) {
	var res CleanupResult
	if db == nil {
		return res, nil
	}
	var vulns []model.Vuln
	if err := db.Order("id ASC").Find(&vulns).Error; err != nil {
		return res, err
	}
	res.Scanned = len(vulns)
	seen := map[string]int64{}
	for _, v := range vulns {
		if v.Fingerprint == "" {
			targets := ExtractTargets(v.Name, v.Description, v.Response)
			port, host := 0, ""
			for _, t := range targets {
				if t.Port > 0 && port == 0 {
					port = t.Port
				}
				if host == "" {
					if t.IP != "" {
						host = t.IP
					} else {
						host = t.Host
					}
				}
			}
			svc := normalizeService("", v.Name, firstTarget(targets), v.Description+"\n"+v.Response)
			v.Fingerprint = DedupeKey(v.Name, host, port, svc, evidenceKey(v.Description, v.Response))
			if v.Fingerprint != "" {
				_ = db.Model(&model.Vuln{}).Where("id = ?", v.ID).Update("fingerprint", v.Fingerprint).Error
			}
		}
		if v.Fingerprint != "" {
			if keepID, ok := seen[v.Fingerprint]; ok && keepID != v.ID {
				var exists int64
				db.Model(&model.Vuln{}).Where("id = ?", keepID).Count(&exists)
				if exists == 0 {
					if err := deleteVuln(db, v.ID); err != nil {
						return res, err
					}
					res.Dropped++
					continue
				}
				if err := mergeInto(db, keepID, v.ID); err != nil {
					return res, err
				}
				res.Merged++
				continue
			}
		}
		kept, err := pruneInvalidLinks(db, v)
		if err != nil {
			return res, err
		}
		if kept == 0 && isWeakOrUnauth(v.Name, v.Description+"\n"+v.Response) && !AcceptVuln(v, "") {
			// Drop only uncorroborated weak-cred / unauth noise, not
			// other findings that simply have no asset link yet.
			if err := deleteVuln(db, v.ID); err != nil {
				return res, err
			}
			res.Dropped++
			continue
		}
		if v.Fingerprint != "" {
			seen[v.Fingerprint] = v.ID
		}
		res.Kept++
	}
	return res, nil
}

func mergeInto(db *gorm.DB, keepID, dropID int64) error {
	if keepID == 0 || dropID == 0 || keepID == dropID {
		return nil
	}
	var links []model.VulnAssets
	db.Where("vuln_id = ?", dropID).Find(&links)
	for _, l := range links {
		var n int64
		db.Model(&model.VulnAssets{}).Where("vuln_id = ? AND assets_id = ?", keepID, l.AssetsID).Count(&n)
		if n == 0 {
			_ = db.Create(&model.VulnAssets{VulnID: keepID, AssetsID: l.AssetsID}).Error
		}
	}
	type vt struct {
		VulnID    int64
		TaskID    uint
		ProjectID *uint
	}
	var tasks []vt
	db.Table("vuln_tasks").Where("vuln_id = ?", dropID).Find(&tasks)
	for _, t := range tasks {
		var n int64
		db.Table("vuln_tasks").Where("vuln_id = ? AND task_id = ?", keepID, t.TaskID).Count(&n)
		if n == 0 {
			_ = db.Table("vuln_tasks").Create(map[string]any{"vuln_id": keepID, "task_id": t.TaskID, "project_id": t.ProjectID}).Error
		}
	}
	return deleteVuln(db, dropID)
}

func deleteVuln(db *gorm.DB, id int64) error {
	if err := db.Where("vuln_id = ?", id).Delete(&model.VulnAssets{}).Error; err != nil {
		return err
	}
	if err := db.Exec("DELETE FROM vuln_tasks WHERE vuln_id = ?", id).Error; err != nil {
		return err
	}
	return db.Where("id = ?", id).Delete(&model.Vuln{}).Error
}

// RunBootMaintenance backfills links then reduces historical noise.
func RunBootMaintenance(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	if err := db.AutoMigrate(&model.Vuln{}, &model.VulnAssets{}); err != nil {
		return err
	}
	res, err := CleanupNoisy(db)
	if err != nil {
		return err
	}
	if res.Scanned > 0 {
		log.Printf("vulnerability cleanup: scanned=%d dropped=%d merged=%d kept=%d", res.Scanned, res.Dropped, res.Merged, res.Kept)
	}
	_, err = Backfill(db)
	return err
}
