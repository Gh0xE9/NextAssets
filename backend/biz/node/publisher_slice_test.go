package node

import (
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/targets"
)

func TestTargetsShardUsedByDispatch(t *testing.T) {
	shards, err := targets.Shard([]string{"10.9.0.0/23", "gh0xe9.top"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(shards) < 2 {
		t.Fatalf("want at least 2 shards, got %+v", shards)
	}
	total := 0
	for _, s := range shards {
		total += len(s)
	}
	// /23 -> two /24s + domain = 3 pieces
	if total != 3 {
		t.Fatalf("pieces=%d shards=%+v", total, shards)
	}
}

func TestNormalizeURLAndCIDRForScan(t *testing.T) {
	vals, inv, err := targets.NormalizeForScan([]string{"https://gh0xe9.top", "10.8.0.0/24", "bad!!!"})
	if err != nil {
		t.Fatal(err)
	}
	if len(inv) != 1 {
		t.Fatalf("invalid=%v", inv)
	}
	if len(vals) != 2 || vals[0] != "https://gh0xe9.top" || vals[1] != "10.8.0.0/24" {
		t.Fatalf("vals=%v", vals)
	}
}
