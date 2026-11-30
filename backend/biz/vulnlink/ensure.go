package vulnlink

import (
	"log"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
)

// Ensure migrates the association table and backfills links from existing
// vulnerability text. It is safe to run on every boot.
func Ensure(db *gorm.DB) error {
	if err := db.AutoMigrate(&model.VulnAssets{}); err != nil {
		return err
	}
	var n int64
	db.Model(&model.Vuln{}).Count(&n)
	if n == 0 {
		return nil
	}
	var linked int64
	db.Model(&model.VulnAssets{}).Count(&linked)
	// Always try a backfill; LinkVuln is idempotent.
	res, err := Backfill(db)
	if err != nil {
		return err
	}
	log.Printf("vulnerability-asset backfill: vulns=%d new_or_existing_links=%d unmatched=%d (prior rows=%d)", res.Vulns, res.Linked, res.Unmatched, linked)
	return nil
}
