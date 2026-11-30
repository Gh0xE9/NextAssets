package node

import "testing"

func TestTaskCtlHelpers(t *testing.T) {
	cases := []struct {
		v, min string
		want   bool
	}{{"1.2.0", "1.2.0", true}, {"1.10.0", "1.2.0", true}, {"1.1.9", "1.2.0", false}, {"2", "1.2.0", true}, {"", "1.2.0", false}}
	for _, c := range cases {
		if got := versionAtLeast(c.v, c.min); got != c.want {
			t.Fatalf("versionAtLeast(%q,%q)=%v", c.v, c.min, got)
		}
	}
	if k := checkpointKeys(`["127.0.0.1","a.example@1.2.3.4"]`); len(k) != 2 || k[1] != "a.example@1.2.3.4" {
		t.Fatalf("checkpointKeys = %v", k)
	}
	if !inList("paused", resumableStatus) || inList("cancelled", resumableStatus) || inList("completed", pausableStatus) {
		t.Fatal("status lists wrong")
	}
}
