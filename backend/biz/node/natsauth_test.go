package node

import (
	"strings"
	"testing"
)

func TestNodeNATSHelpers(t *testing.T) {
	if id, ok := parseNodeUser("node-12"); !ok || id != 12 {
		t.Fatalf("parseNodeUser(node-12) = %d,%v", id, ok)
	}
	for _, bad := range []string{"", "platform", "node-", "node-0", "node-1x", "node--1"} {
		if _, ok := parseNodeUser(bad); ok {
			t.Fatalf("parseNodeUser(%q) accepted", bad)
		}
	}
	if n, ok := subjectNode("scan.results.3.77"); !ok || n != 3 {
		t.Fatalf("subjectNode = %d,%v", n, ok)
	}
	if _, ok := subjectNode("scan.results.77"); ok {
		t.Fatal("legacy subject parsed as per-node")
	}
	id := uint(5)
	if s := CancelSubject(&id, 9); s != "scan.cancel.5.9" {
		t.Fatalf("CancelSubject = %s", s)
	}
	p := NodePermissions(5)
	for _, s := range append(p.Pub.Allow, p.Sub.Allow...) {
		if strings.Contains(s, "DURABLE.CREATE") || s == ">" || strings.HasPrefix(s, "_INBOX.") {
			t.Fatalf("over-broad permission %q", s)
		}
		if strings.Contains(s, "*") || (strings.Contains(s, ">") && !strings.HasSuffix(s, ".>")) {
			t.Fatalf("unexpected wildcard in %q", s)
		}
		if !strings.Contains(s, "5") && s != "$JS.API.STREAM.NAMES" {
			t.Fatalf("permission %q is not scoped to node 5", s)
		}
	}
}
