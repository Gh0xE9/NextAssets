package vulnlink

import (
	"log"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
)

// Ensure migrates association tables, reduces historical false positives
// and duplicate rows, then backfills links from remaining vulnerability
// text. It is safe to run on every boot.
func Ensure(db *gorm.DB) error {
	if err := db.AutoMigrate(&model.Vuln{}, &model.VulnAssets{}); err != nil {
		return err
	}
	var n int64
	db.Model(&model.Vuln{}).Count(&n)
	if n == 0 {
		return nil
	}
	var linked int64
	db.Model(&model.VulnAssets{}).Count(&linked)
	if err := RunBootMaintenance(db); err != nil {
		return err
	}
	var after int64
	db.Model(&model.VulnAssets{}).Count(&after)
	log.Printf("vulnerability-asset maintenance: vulns=%d prior_links=%d links_now=%d", n, linked, after)
	return nil
}
