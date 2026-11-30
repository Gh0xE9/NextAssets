package node

import "testing"

func TestArchiveByInstanceIDsLeavesLocalAndRunning(t *testing.T) {
	db := requeueDB(t)
	local := ScannerNode{Name: "local", Token: "l", Status: "online"}
	live := ScannerNode{Name: "cloud-live", Token: "c1", Status: "offline", CloudAccountID: 1, InstanceID: "ins-live"}
	dead := ScannerNode{Name: "cloud-dead", Token: "c2", Status: "offline", CloudAccountID: 1, InstanceID: "ins-dead"}
	if err := db.Create(&local).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&live).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&dead).Error; err != nil {
		t.Fatal(err)
	}
	n := ArchiveByInstanceIDs(db, []string{"ins-dead", "ins-dead", " ", ""})
	if n != 1 {
		t.Fatalf("archived %d, want 1", n)
	}
	var nodes []ScannerNode
	db.Order("id").Find(&nodes)
	if nodes[0].ArchivedAt != nil || nodes[0].Status != "online" {
		t.Fatalf("local node was touched: %+v", nodes[0])
	}
	if nodes[1].ArchivedAt != nil || nodes[1].InstanceID != "ins-live" {
		t.Fatalf("live cloud node was archived: %+v", nodes[1])
	}
	if nodes[2].ArchivedAt == nil || nodes[2].Status != "terminated" {
		t.Fatalf("dead node not archived: %+v", nodes[2])
	}
	if ArchiveByInstanceIDs(db, []string{"ins-dead"}) != 0 {
		t.Fatal("second archive should be a no-op")
	}
}

func TestReconcileAccountInstances(t *testing.T) {
	db := requeueDB(t)
	db.Create(&ScannerNode{Name: "local", Token: "l", Status: "online"})
	db.Create(&ScannerNode{Name: "acct1-live", Token: "a", Status: "offline", CloudAccountID: 1, InstanceID: "ins-a"})
	db.Create(&ScannerNode{Name: "acct1-gone", Token: "b", Status: "offline", CloudAccountID: 1, InstanceID: "ins-b"})
	db.Create(&ScannerNode{Name: "acct2", Token: "c", Status: "offline", CloudAccountID: 2, InstanceID: "ins-c"})
	n := ReconcileAccountInstances(db, 1, []string{"ins-a"})
	if n != 1 {
		t.Fatalf("reconciled %d, want 1", n)
	}
	var gone, live, other, local ScannerNode
	db.Where("name = ?", "acct1-gone").First(&gone)
	db.Where("name = ?", "acct1-live").First(&live)
	db.Where("name = ?", "acct2").First(&other)
	db.Where("name = ?", "local").First(&local)
	if gone.ArchivedAt == nil {
		t.Fatal("missing instance should be archived")
	}
	if live.ArchivedAt != nil || other.ArchivedAt != nil || local.ArchivedAt != nil {
		t.Fatalf("only the missing instance on this account should be archived")
	}
	// Successful empty list archives every cloud node on that account.
	n = ReconcileAccountInstances(db, 2, nil)
	if n != 1 {
		t.Fatalf("empty live set should archive acct2, got %d", n)
	}
}

func TestInstanceStateGone(t *testing.T) {
	if !InstanceStateGone("TERMINATED") || !InstanceStateGone("shutting-down") {
		t.Fatal("expected terminal states")
	}
	if InstanceStateGone("running") || InstanceStateGone("PENDING") {
		t.Fatal("running/pending are not gone")
	}
}
