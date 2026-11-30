package asdiff

import "testing"

func TestCompareSnapshots(t *testing.T) {
	from := []Snapshot{
		{AssetID: 1, IP: "10.0.0.1", Port: 80, Service: "http", Title: "Welcome", Key: "10.0.0.1:80"},
		{AssetID: 2, IP: "10.0.0.1", Port: 22, Service: "ssh", Key: "10.0.0.1:22"},
		{AssetID: 3, IP: "10.0.0.2", Port: 443, Service: "https", Title: "old", Key: "10.0.0.2:443"},
	}
	to := []Snapshot{
		{AssetID: 1, IP: "10.0.0.1", Port: 80, Service: "http", Title: "Login", Key: "10.0.0.1:80"},
		{AssetID: 3, IP: "10.0.0.2", Port: 443, Service: "https", Title: "old", Key: "10.0.0.2:443"},
		{AssetID: 4, IP: "10.0.0.3", Port: 3306, Service: "mysql", Key: "10.0.0.3:3306"},
	}
	r := CompareSnapshots(from, to)
	if r.Summary.Added != 1 || r.Added[0].Key != "10.0.0.3:3306" {
		t.Fatalf("added: %+v", r.Added)
	}
	if r.Summary.Removed != 1 || r.Removed[0].Key != "10.0.0.1:22" {
		t.Fatalf("removed: %+v", r.Removed)
	}
	if r.Summary.Changed != 1 || r.Changed[0].Key != "10.0.0.1:80" || r.Changed[0].Fields[0] != "title" {
		t.Fatalf("changed: %+v", r.Changed)
	}
	if r.Summary.Unchanged != 1 {
		t.Fatalf("unchanged=%d", r.Unchanged)
	}
}

func TestCompareEmpty(t *testing.T) {
	r := CompareSnapshots(nil, nil)
	if r.Summary.Added != 0 || r.Summary.Removed != 0 || r.Summary.Changed != 0 {
		t.Fatalf("%+v", r.Summary)
	}
	r = CompareSnapshots(nil, []Snapshot{{Key: "1.1.1.1:80", IP: "1.1.1.1", Port: 80}})
	if r.Summary.Added != 1 || r.Summary.Removed != 0 {
		t.Fatalf("%+v", r.Summary)
	}
}
