package v1

import (
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func TestValidatePolicy(t *testing.T) {
	t.Setenv("NEXTASSETS_SECRET_KEY", "test-secret-key-do-not-use-elsewhere")
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&cloudaccount.Account{}, &node.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	a, err := cloudaccount.Create(db, cloudaccount.Input{Provider: "tencent", Name: "fake", SecretID: "AKIDfaketestfaketestfaketest", SecretKey: "secret-fake"})
	if err != nil {
		t.Fatal(err)
	}
	base := func() policyReq {
		return policyReq{AccountID: a.ID, HostRule: "2c2g", MinNodes: 1, MaxNodes: 2, MaxInstances: 3, ScaleUpCooldownMin: 5, IdleTimeoutMin: 30}
	}
	ok := base()
	if err := ValidatePolicy(db, &ok); err != nil || ok.HostRule != "2C2G" {
		t.Fatalf("valid disabled policy rejected: %v (%s)", err, ok.HostRule)
	}
	bad := []func(*policyReq){
		func(r *policyReq) { r.MinNodes = 3 },
		func(r *policyReq) { r.MaxNodes = 4 },
		func(r *policyReq) { r.MaxInstances = 0 },
		func(r *policyReq) { r.ScaleUpCooldownMin = 0 },
		func(r *policyReq) { r.IdleTimeoutMin = 1 },
		func(r *policyReq) { r.ScheduleStart = "09:00" },
		func(r *policyReq) { r.ScheduleStart, r.ScheduleEnd = "25:00", "06:00" },
		func(r *policyReq) { r.HostRule = "big" },
		func(r *policyReq) { r.AccountID = 999 },
		func(r *policyReq) { r.Region = "ap guangzhou" },
		// Enabling needs a reachable NATS address for new nodes.
		func(r *policyReq) { r.Enabled = true },
	}
	for i, f := range bad {
		r := base()
		f(&r)
		if err := ValidatePolicy(db, &r); err == nil {
			t.Fatalf("case %d should fail", i)
		}
	}
	db.Save(&node.SystemSetting{Key: "platform.public_nats_url", Value: "nats://203.0.113.10:14222"})
	en := base()
	en.Enabled = true
	if err := ValidatePolicy(db, &en); err != nil {
		t.Fatalf("enabled policy with NATS set should pass: %v", err)
	}
}
