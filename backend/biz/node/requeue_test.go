package node

import (
	"github.com/Gh0xE9/NextAssets/backend/config"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func requeueDB(t *testing.T) *gorm.DB {
	t.Helper()
	// Point task logs at a closed port so tests never touch a real Redis.
	t.Setenv("NEXTASSETS_REDIS_HOST", "127.0.0.1")
	t.Setenv("NEXTASSETS_REDIS_PORT", "1")
	config.Init()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := EnsureNodeTables(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestRequeueNodeTasks(t *testing.T) {
	db := requeueDB(t)
	lost, other := uint(1), uint(2)
	db.Create(&ScannerNode{ID: lost, Name: "lost", Token: "a", Status: "online", ActiveTasks: 2})
	db.Create(&ScannerNode{ID: other, Name: "other", Token: "b", Status: "online"})
	old := time.Now().Add(-10 * time.Minute)
	tasks := []ScanTask{
		{ID: 1, NodeID: &lost, Status: "running", Attempt: 2, Checkpoint: `["10.0.0.1"]`, DoneTargets: 1},
		{ID: 2, NodeID: &lost, Status: "dispatched", Attempt: 1},
		{ID: 3, NodeID: &lost, Status: "completed", Attempt: 1},
		{ID: 4, NodeID: &lost, Status: "paused", Attempt: 1},
		{ID: 5, NodeID: &lost, Status: "pending", Attempt: 1, CreatedAt: old},
		{ID: 6, NodeID: &lost, Status: "pending", Attempt: 1},
		{ID: 7, NodeID: &other, Status: "running", Attempt: 1},
	}
	for i := range tasks {
		db.Create(&tasks[i])
	}
	n := MarkNodesLost(db, []uint{lost}, "test")
	if n != 3 {
		t.Fatalf("want 3 requeued (running, dispatched, stale pending), got %d", n)
	}
	want := map[uint]string{1: "interrupted", 2: "interrupted", 3: "completed", 4: "paused", 5: "interrupted", 6: "pending", 7: "running"}
	for id, st := range want {
		var got ScanTask
		db.First(&got, id)
		if got.Status != st {
			t.Fatalf("task %d: want %s, got %s", id, st, got.Status)
		}
		if id == 1 && (got.Attempt != 2 || got.Checkpoint != `["10.0.0.1"]`) {
			t.Fatalf("requeue must keep the attempt and checkpoint so done targets are skipped, got %+v", got)
		}
	}
	var nd ScannerNode
	db.First(&nd, lost)
	if nd.Status != "offline" || nd.ActiveTasks != 0 {
		t.Fatalf("node must be offline, got %+v", nd)
	}
	// Idempotent: a second call does nothing.
	if n := MarkNodesLost(db, []uint{lost}, "test"); n != 0 {
		t.Fatalf("second requeue must be a no-op, got %d", n)
	}
	if QueuedTaskCount(db) != 3 {
		t.Fatalf("queued = 3 interrupted, got %d", QueuedTaskCount(db))
	}
	if b := BusyNodeIDs(db, []uint{lost, other}); b[lost] || !b[other] {
		t.Fatalf("busy map wrong: %v", b)
	}
}

func TestAutoResumeOverride(t *testing.T) {
	db := requeueDB(t)
	db.Save(&SystemSetting{Key: "scan.auto_resume", Value: "false"})
	defer func() { AutoResumeOverride = nil }()
	if autoResumeEnabled(db) {
		t.Fatal("auto resume is off")
	}
	AutoResumeOverride = func(*gorm.DB) bool { return true }
	if !autoResumeEnabled(db) {
		t.Fatal("the auto-scaling policy forces auto resume")
	}
}
