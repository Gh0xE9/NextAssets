package vulnlink

import (
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type assetTaskRow struct {
	ID        uint `gorm:"primaryKey"`
	AssetID   int64
	TaskID    uint
	ProjectID *uint
}

func (assetTaskRow) TableName() string { return "asset_tasks" }

type vulnTaskRow struct {
	ID        uint `gorm:"primaryKey"`
	VulnID    int64
	TaskID    uint
	ProjectID *uint
}

func (vulnTaskRow) TableName() string { return "vuln_tasks" }

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Asset{}, &model.Vuln{}, &model.VulnAssets{}, &assetTaskRow{}, &vulnTaskRow{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestMatchAndBackfill(t *testing.T) {
	db := testDB(t)
	a1 := model.Asset{IP: "172.21.0.7", Domain: "", Hash: AssetHash("172.21.0.7", 80), Context: `{"port":80,"title":"demo"}`}
	a2 := model.Asset{IP: "172.21.0.7", Domain: "demo.local", Hash: AssetHash("172.21.0.7", 443), Context: `{"port":443,"cert":"{}"}`}
	a3 := model.Asset{IP: "10.0.0.9", Domain: "other.example", Hash: AssetHash("10.0.0.9", 22), Context: `{"port":22}`}
	if err := db.Create(&a1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&a2).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&a3).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&assetTaskRow{AssetID: a1.ID, TaskID: 11})
	db.Create(&assetTaskRow{AssetID: a2.ID, TaskID: 11})

	v1 := model.Vuln{Name: "path disclosure", Description: "Target 172.21.0.7:80 (http) matched vulnerability: path disclosure", Risk: "medium"}
	if err := db.Create(&v1).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&vulnTaskRow{VulnID: v1.ID, TaskID: 11})

	n, err := LinkVuln(db, v1, 11)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected 1 link to port 80, got %d", n)
	}
	vulns, err := ListForAsset(db, a1.ID)
	if err != nil || len(vulns) != 1 || vulns[0].ID != v1.ID {
		t.Fatalf("asset 1 should have the vuln, got %v %v", vulns, err)
	}
	if got := CountsByAsset(db, []int64{a1.ID, a2.ID, a3.ID}); got[a1.ID] != 1 || got[a2.ID] != 0 || got[a3.ID] != 0 {
		t.Fatalf("counts: %+v", got)
	}

	v2 := model.Vuln{Name: "info", Description: "Weak credentials found on 172.21.0.7: username root, password ****", Risk: "high"}
	db.Create(&v2)
	n, err = LinkVuln(db, v2, 11)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("port-less findings must not attach to every port on the host, got %d", n)
	}
	v2b := model.Vuln{Name: "info", Description: "Weak credentials found on 172.21.0.7:80: username root, password ****", Risk: "high"}
	db.Create(&v2b)
	n, err = LinkVuln(db, v2b, 11)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected 1 link to port 80, got %d", n)
	}

	ids, err := MatchAssets(db, ExtractTargets("10.9.9.9:22"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 0 {
		t.Fatalf("unexpected match: %v", ids)
	}

	v3 := model.Vuln{Name: "tls", Description: "https://172.21.0.7:443/login", Risk: "low"}
	db.Create(&v3)
	db.Create(&vulnTaskRow{VulnID: v3.ID, TaskID: 11})
	res, err := Backfill(db)
	if err != nil {
		t.Fatal(err)
	}
	if res.Vulns != 4 {
		t.Fatalf("vulns=%d", res.Vulns)
	}
	if CountsByAsset(db, []int64{a2.ID})[a2.ID] < 1 {
		t.Fatal("backfill should link the 443 vuln to asset 2")
	}
	if _, err := Backfill(db); err != nil {
		t.Fatal(err)
	}
}

func TestAssetHashMatchesScannerForm(t *testing.T) {
	h := AssetHash("172.21.0.7", 80)
	if len(h) != 32 {
		t.Fatalf("md5 hex length: %s", h)
	}
	if AssetHash("172.21.0.7", 80) != h {
		t.Fatal("hash must be stable")
	}
	if AssetHash("172.21.0.7", 443) == h {
		t.Fatal("different ports must not collide")
	}
}
