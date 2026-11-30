package autoscale

import (
	"context"
	"errors"
	"github.com/Gh0xE9/NextAssets/backend/config"
	"testing"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudnode"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	// Point task logs at a closed port so tests never touch a real Redis.
	t.Setenv("NEXTASSETS_REDIS_HOST", "127.0.0.1")
	t.Setenv("NEXTASSETS_REDIS_PORT", "1")
	config.Init()
	t.Setenv("NEXTASSETS_SECRET_KEY", "test-secret-key-do-not-use-elsewhere")
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := node.EnsureNodeTables(db); err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&cloudaccount.Account{}); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(db); err != nil {
		t.Fatal(err)
	}
	return db
}

type harness struct {
	db    *gorm.DB
	cloud *FakeCloud
	ctl   *Controller
	now   time.Time
	acct  cloudaccount.Account
}

func newHarness(t *testing.T) *harness {
	db := testDB(t)
	a, err := cloudaccount.Create(db, cloudaccount.Input{Provider: "tencent", Name: "fake", SecretID: "AKIDfaketestfaketestfaketest", SecretKey: "secret-fake", Region: "ap-guangzhou"})
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{db: db, cloud: NewFakeCloud(), now: time.Now(), acct: a}
	h.ctl = &Controller{DB: db, Now: func() time.Time { return h.now },
		Provider: DispatchProvider{DB: db, NewDriver: h.cloud.Factory(), UserData: func(*gorm.DB) (cloudnode.UserDataFunc, error) {
			return func(nodeID, token string) (string, error) { return "#cloud-config", nil }, nil
		}}}
	p := DefaultPolicy()
	p.Enabled, p.AccountID, p.HostRule, p.MinNodes, p.MaxNodes, p.MaxInstances = true, a.ID, "2C2G", 2, 3, 3
	if err := db.Save(&p).Error; err != nil {
		t.Fatal(err)
	}
	return h
}

func (h *harness) tick(t *testing.T) *Result {
	t.Helper()
	res, err := h.ctl.Tick(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func (h *harness) heartbeat(ids ...uint) {
	hb := h.now
	h.db.Model(&node.ScannerNode{}).Where("id IN ?", ids).Updates(map[string]any{"status": "online", "last_heartbeat": &hb})
}

func managedIDs(db *gorm.DB) []uint {
	var ids []uint
	db.Model(&ManagedNode{}).Where("state = ?", "active").Order("node_id").Pluck("node_id", &ids)
	return ids
}

func TestControllerScalesUpAndReplacesLostNode(t *testing.T) {
	h := newHarness(t)
	h.tick(t)
	ids := managedIDs(h.db)
	if len(ids) != 2 || len(h.cloud.Instances) != 2 {
		t.Fatalf("want 2 nodes provisioned through Dispatch, got %v / %d", ids, len(h.cloud.Instances))
	}
	// Booting nodes are not provisioned twice.
	h.now = h.now.Add(6 * time.Minute)
	h.tick(t)
	if len(h.cloud.Instances) != 2 {
		t.Fatalf("booting nodes must count, got %d instances", len(h.cloud.Instances))
	}
	h.heartbeat(ids...)

	// A running task on node 1 with one target already checkpointed.
	task := node.ScanTask{Name: "t", NodeID: &ids[0], Status: "running", Attempt: 1, Targets: `["a","b"]`, Checkpoint: `["a"]`, DoneTargets: 1}
	h.db.Create(&task)

	// The instance of node 1 disappears (for example reclaimed by the cloud).
	var n1 node.ScannerNode
	h.db.First(&n1, ids[0])
	h.cloud.SetState(n1.InstanceID, "missing")
	h.now = h.now.Add(6 * time.Minute)
	h.heartbeat(ids[1])
	res := h.tick(t)
	if len(res.Plan.Lost) != 1 || res.Plan.ScaleUp != 1 {
		t.Fatalf("want 1 lost + 1 replacement, got %+v", res.Plan)
	}
	h.db.First(&n1, ids[0])
	if n1.Status != "offline" {
		t.Fatalf("lost node must be offline, got %s", n1.Status)
	}
	var got node.ScanTask
	h.db.First(&got, task.ID)
	if got.Status != "interrupted" || got.Attempt != 1 || got.Checkpoint != `["a"]` {
		t.Fatalf("task must be requeued with its checkpoint, got %s attempt=%d cp=%s", got.Status, got.Attempt, got.Checkpoint)
	}
	if now := managedIDs(h.db); len(now) != 2 || now[0] == ids[0] {
		t.Fatalf("lost node replaced, got %v", now)
	}
	var events []Event
	h.db.Order("id").Find(&events)
	if len(events) < 3 || events[0].Action != "scale_up" || events[1].Action != "lost" || events[2].Action != "scale_up" {
		t.Fatalf("unexpected events %+v", events)
	}
}

func TestControllerBacksOffOnProviderError(t *testing.T) {
	h := newHarness(t)
	h.cloud.ProvisionErr = errors.New("[TencentCloudSDKError] Code=InsufficientBalance, Message=balance is not enough")
	res := h.tick(t)
	if len(res.Done) == 0 {
		t.Fatal("expected a failure report")
	}
	p := Load(h.db)
	if p.FailCount != 1 || p.NextAttemptAt == nil || p.NextAttemptAt.Sub(h.now) < 29*time.Minute || p.LastError == "" {
		t.Fatalf("want a 30m backoff and a visible error, got %+v", p)
	}
	calls := h.cloud.Provisions
	h.now = h.now.Add(10 * time.Minute)
	h.tick(t)
	if h.cloud.Provisions != calls {
		t.Fatal("must not retry during backoff")
	}
	var n int64
	h.db.Model(&node.ScannerNode{}).Count(&n)
	if n != 0 {
		t.Fatalf("failed provisions must not leave node records, got %d", n)
	}
	h.cloud.ProvisionErr = nil
	h.now = h.now.Add(25 * time.Minute)
	h.tick(t)
	if p = Load(h.db); p.FailCount != 0 || len(managedIDs(h.db)) != 2 {
		t.Fatalf("recovered after backoff, got fail=%d managed=%v", p.FailCount, managedIDs(h.db))
	}
}

func TestControllerScaleDownOnlyIdlePolicyNodes(t *testing.T) {
	h := newHarness(t)
	h.tick(t)
	ids := managedIDs(h.db)
	h.heartbeat(ids...)
	// A manual cloud node that is idle and must never be touched.
	manual := node.ScannerNode{Name: "manual", Token: "x", Status: "online", CloudAccountID: h.acct.ID, InstanceID: "ins-manual"}
	h.db.Create(&manual)
	h.cloud.Instances["ins-manual"] = &cloudnode.Instance{InstanceID: "ins-manual", InstanceState: "RUNNING"}
	busy := node.ScanTask{Name: "busy", NodeID: &ids[0], Status: "running", Attempt: 1}
	h.db.Create(&busy)

	p := Load(h.db)
	p.MinNodes, p.MaxNodes, p.ScaleDownEnabled, p.IdleTimeoutMin = 1, 1, true, 30
	h.db.Save(&p)
	h.now = h.now.Add(time.Hour)
	h.heartbeat(ids...)
	h.db.Model(&node.ScannerNode{}).Where("id = ?", manual.ID).Update("last_heartbeat", h.now)
	res := h.tick(t)
	if len(h.cloud.Terminated) != 1 {
		t.Fatalf("want only the idle policy node terminated, got %v (plan %+v)", h.cloud.Terminated, res.Plan)
	}
	var n2 node.ScannerNode
	h.db.First(&n2, ids[1])
	if h.cloud.Terminated[0] != n2.InstanceID {
		t.Fatalf("terminated the wrong instance %v", h.cloud.Terminated)
	}
	if _, ok := h.cloud.Instances["ins-manual"]; !ok {
		t.Fatal("manual node must survive")
	}
}

func TestDryRunDoesNotAct(t *testing.T) {
	h := newHarness(t)
	p := Load(h.db)
	p.Enabled = false
	h.db.Save(&p)
	res, err := h.ctl.Tick(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if res.Plan.ScaleUp != 2 || h.cloud.Provisions != 0 {
		t.Fatalf("dry run must plan +2 and provision nothing, got %+v / %d", res.Plan, h.cloud.Provisions)
	}
	if res.Policy.Enabled {
		t.Fatal("dry run must report the saved (disabled) policy")
	}
	var n int64
	h.db.Model(&Event{}).Count(&n)
	if n != 0 {
		t.Fatal("dry run must not write events")
	}
}
