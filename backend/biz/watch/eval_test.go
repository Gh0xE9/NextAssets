package watch

import (
	"testing"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func watchDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&model.Asset{}, &Finding{}, &node.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestEvaluateCertAndPortAndNoSpam(t *testing.T) {
	db := watchDB(t)
	now := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	// 14 days left, critical port 22, an ordinary web port that should be ignored.
	if err := db.Create(&model.Asset{IP: "10.0.0.1", Domain: "a.example", Hash: "h1", Context: `{"port":443,"service":"https","cert":{"subject":"CN=a.example","not_after":"2026-12-15 00:00:00"}}`}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Asset{IP: "10.0.0.2", Domain: "", Hash: "h2", Context: `{"port":22,"service":"ssh"}`}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&model.Asset{IP: "10.0.0.3", Domain: "", Hash: "h3", Context: `{"port":80,"service":"http"}`}).Error; err != nil {
		t.Fatal(err)
	}

	res, err := Evaluate(db, now)
	if err != nil {
		t.Fatal(err)
	}
	if res.Certs != 1 || res.Ports != 1 || len(res.NewAlerts) != 2 {
		t.Fatalf("first pass: %+v alerts=%d", res, len(res.NewAlerts))
	}
	// Second pass immediately should not re-alert (cooldown).
	res2, err := Evaluate(db, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if len(res2.NewAlerts) != 0 {
		t.Fatalf("cooldown failed: %+v", res2.NewAlerts)
	}
	// Tightening the window (now only 6 days left) must alert again.
	db.Model(&model.Asset{}).Where("ip = ?", "10.0.0.1").Update("context", `{"port":443,"service":"https","cert":{"subject":"CN=a.example","not_after":"2026-12-07 00:00:00"}}`)
	res3, err := Evaluate(db, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(res3.NewAlerts) != 1 || res3.NewAlerts[0].Kind != KindCert || res3.NewAlerts[0].WindowDays != 7 {
		t.Fatalf("tightened window should alert: %+v", res3.NewAlerts)
	}
	// Closing: remove the cert / close port 22.
	db.Model(&model.Asset{}).Where("ip = ?", "10.0.0.1").Update("context", `{"port":80,"service":"http"}`)
	db.Model(&model.Asset{}).Where("ip = ?", "10.0.0.2").Update("context", `{"port":80,"service":"http"}`)
	res4, err := Evaluate(db, now)
	if err != nil {
		t.Fatal(err)
	}
	if res4.Open != 0 {
		t.Fatalf("findings should close when the exposure is gone, open=%d", res4.Open)
	}
}
