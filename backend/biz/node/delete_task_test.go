package node

import (
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
)

func TestDeleteTaskRemovesTaskScopedRowsOnly(t *testing.T) {
	db := requeueDB(t)
	if err := db.AutoMigrate(&model.Asset{}); err != nil {
		t.Fatal(err)
	}
	asset := model.Asset{IP: "10.0.0.8", Hash: "keep-asset"}
	if err := db.Create(&asset).Error; err != nil {
		t.Fatal(err)
	}
	db.Create(&ScanTask{ID: 1, Status: "completed", Name: "done"})
	db.Create(&ScanTask{ID: 2, Status: "failed", Name: "keep"})
	db.Create(&ScanTaskLog{TaskID: 1, Line: `{"message":"log-1"}`})
	db.Create(&ScanTaskLog{TaskID: 2, Line: `{"message":"log-2"}`})
	db.Create(&AssetTask{AssetID: asset.ID, TaskID: 1})
	db.Create(&AssetTask{AssetID: asset.ID, TaskID: 2})
	db.Create(&VulnTask{VulnID: 9, TaskID: 1})
	db.Create(&VulnTask{VulnID: 9, TaskID: 2})

	p := NewPublisher(db, nil)
	if err := p.DeleteTask(1); err != nil {
		t.Fatal(err)
	}
	var leftover ScanTask
	if err := db.First(&leftover, 1).Error; err == nil {
		t.Fatalf("task 1 should be deleted")
	}
	var keep ScanTask
	if err := db.First(&keep, 2).Error; err != nil || keep.Name != "keep" {
		t.Fatalf("other task must remain, got %+v err=%v", keep, err)
	}
	var logs int64
	db.Model(&ScanTaskLog{}).Where("task_id = ?", 1).Count(&logs)
	if logs != 0 {
		t.Fatalf("task logs should be gone, got %d", logs)
	}
	db.Model(&ScanTaskLog{}).Where("task_id = ?", 2).Count(&logs)
	if logs != 1 {
		t.Fatalf("other task logs should remain, got %d", logs)
	}
	var links int64
	db.Model(&AssetTask{}).Where("task_id = ?", 1).Count(&links)
	if links != 0 {
		t.Fatalf("asset_tasks for deleted task should be gone, got %d", links)
	}
	db.Model(&VulnTask{}).Where("task_id = ?", 1).Count(&links)
	if links != 0 {
		t.Fatalf("vuln_tasks for deleted task should be gone, got %d", links)
	}
	var remainingAssets int64
	if err := db.Model(&model.Asset{}).Where("id = ?", asset.ID).Count(&remainingAssets).Error; err != nil {
		t.Fatal(err)
	}
	if remainingAssets != 1 {
		t.Fatalf("asset inventory must be kept, got %d", remainingAssets)
	}
	db.Model(&AssetTask{}).Where("task_id = ?", 2).Count(&links)
	if links != 1 {
		t.Fatalf("other asset_tasks should remain, got %d", links)
	}

	if err := p.DeleteTask(99); err == nil || err.Error() != "Task not found" {
		t.Fatalf("missing task: %v", err)
	}

	// Active (dispatched) tasks can be deleted even when NATS is not connected.
	db.Create(&ScanTask{ID: 3, Status: "dispatched", Name: "issued"})
	if err := p.DeleteTask(3); err != nil {
		t.Fatalf("dispatched task should still be deletable: %v", err)
	}
	if err := db.First(&ScanTask{}, 3).Error; err == nil {
		t.Fatal("dispatched task should be deleted")
	}
}
