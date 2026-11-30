package node

import "testing"

func TestParsePortSpec(t *testing.T) {
	p := ParsePortSpec("22, 80,8000-8002,70000,9-3,abc")
	for _, want := range []int{22, 80, 8000, 8001, 8002} {
		if !p[want] {
			t.Fatalf("missing %d", want)
		}
	}
	if len(p) != 5 {
		t.Fatalf("unexpected ports: %v", p)
	}
}

func TestTargetSetCovers(t *testing.T) {
	ts := newTargetSet([]string{"127.0.0.11", "10.1.0.0/24", "Demo.Local", "::1"})
	cases := map[[2]string]bool{
		{"127.0.0.11", ""}: true,
		{"127.0.0.12", ""}: false,
		{"10.1.0.77", ""}:  true,
		{"10.1.1.1", ""}:   false,
		{"", "demo.local"}: true,
		{"0:0::1", ""}:     true,
		{"not-an-ip", "x"}: false,
	}
	for in, want := range cases {
		if got := ts.covers(in[0], in[1]); got != want {
			t.Fatalf("covers(%v) = %v, want %v", in, got, want)
		}
	}
}

func TestSummarizeChanges(t *testing.T) {
	s := summarizeChanges("zh", []AssetChange{{ChangeType: "new_port"}, {ChangeType: "new_port"}, {ChangeType: "offline"}})
	if s == "" {
		t.Fatal("empty summary")
	}
}
