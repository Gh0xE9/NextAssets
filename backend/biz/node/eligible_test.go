package node

import (
	"testing"
	"time"
)

func TestDisabledNodeIsSkippedByPickAndQueue(t *testing.T) {
	db := requeueDB(t)
	disabled := ScannerNode{Name: "disabled", Token: "d", Status: "online"}
	ok := ScannerNode{Name: "ok", Token: "o", Status: "online"}
	offline := ScannerNode{Name: "off", Token: "x", Status: "offline"}
	if err := db.Create(&disabled).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&ok).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&offline).Error; err != nil {
		t.Fatal(err)
	}

	pub := NewPublisher(db, nil)
	// In-flight work stays; pending work is requeued.
	pending := ScanTask{Name: "queued", NodeID: &disabled.ID, Status: "pending"}
	running := ScanTask{Name: "running", NodeID: &disabled.ID, Status: "running"}
	db.Create(&pending)
	db.Create(&running)

	n, requeued, err := DisableNode(db, disabled.ID)
	if err != nil {
		t.Fatal(err)
	}
	if n.DisabledAt == nil {
		t.Fatal("expected disabled_at to be set")
	}
	if requeued != 1 {
		t.Fatalf("pending task should be unassigned, requeued=%d", requeued)
	}
	var p, r ScanTask
	db.First(&p, pending.ID)
	db.First(&r, running.ID)
	if p.NodeID != nil {
		t.Fatalf("pending should be unassigned, node_id=%v", p.NodeID)
	}
	if r.NodeID == nil || *r.NodeID != disabled.ID {
		t.Fatal("running task must finish on the disabled node")
	}

	picked, err := pub.pickNode(nil)
	if err != nil {
		t.Fatal(err)
	}
	if picked.ID != ok.ID {
		t.Fatalf("auto-pick should skip the disabled node, got %s", picked.Name)
	}
	if _, err := pub.pickNode(&disabled.ID); err == nil {
		t.Fatal("explicit pick of a disabled node must fail")
	}
	count, err := CountEligible(db)
	if err != nil || count != 1 {
		t.Fatalf("eligible=%d err=%v", count, err)
	}

	if _, err := EnableNode(db, disabled.ID); err != nil {
		t.Fatal(err)
	}
	count, _ = CountEligible(db)
	if count != 2 {
		t.Fatalf("after enable, eligible=%d", count)
	}
	// A node that just came back should be assignable once eligible.
	picked, err = pub.pickNode(&disabled.ID)
	if err != nil || picked.ID != disabled.ID {
		t.Fatalf("enabled node should be assignable: %v %+v", err, picked)
	}
	_ = time.Now()
}

func TestApplyBundledScanOptionsEnablesPOC(t *testing.T) {
	req := &TaskRequest{Engine: "nextassets,fscan", POC: true}
	applyBundledScanOptions(req)
	if req.FscanOpts["enable_poc"] != "true" {
		t.Fatalf("poc flag should set enable_poc, opts=%v", req.FscanOpts)
	}
	if _, ok := req.FscanOpts["-nopoc"]; ok {
		t.Fatal("-nopoc should be cleared when POC is on")
	}
	req2 := &TaskRequest{Engine: "fscan", POC: false}
	applyBundledScanOptions(req2)
	if req2.FscanOpts["-nopoc"] != "true" {
		t.Fatalf("default must keep bundled POC off, opts=%v", req2.FscanOpts)
	}
}
