package targets

import (
	"strings"
	"testing"
)

func TestParseLinesMixed(t *testing.T) {
	text := `
https://gh0xe9.top/path
gh0xe9.top
www.gh0xe9.top
104.21.53.235
172.67.219.236/32
10.0.0.0/24
2001:db8::1
2001:db8::/126
http://172.21.0.7
not_a_target!!!
https://gh0xe9.top/path
`
	got := ParseLines(text)
	var kinds []string
	var invalid int
	for _, g := range got {
		if g.Error != "" {
			invalid++
			continue
		}
		kinds = append(kinds, string(g.Kind)+":"+g.Value)
	}
	if invalid != 1 {
		t.Fatalf("invalid=%d want 1; all=%+v", invalid, got)
	}
	want := []string{
		"url:https://gh0xe9.top/path",
		"domain:gh0xe9.top",
		"domain:www.gh0xe9.top",
		"ip:104.21.53.235",
		"cidr:172.67.219.236/32",
		"cidr:10.0.0.0/24",
		"ip:2001:db8::1",
		"cidr:2001:db8::/126",
		"url:http://172.21.0.7",
	}
	if strings.Join(kinds, ";") != strings.Join(want, ";") {
		t.Fatalf("got %v\nwant %v", kinds, want)
	}
	sum := Summarize(got)
	if sum.URLs != 2 || sum.IPs != 2 || sum.CIDRs != 3 || sum.Domains != 2 || sum.Invalid != 1 {
		t.Fatalf("summary %+v", sum)
	}
}

func TestSplitCIDRv4(t *testing.T) {
	parts, err := SplitCIDR("10.1.0.0/16", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 256 {
		t.Fatalf("len=%d want 256 (first=%s last=%s)", len(parts), parts[0], parts[len(parts)-1])
	}
	if parts[0] != "10.1.0.0/24" || parts[255] != "10.1.255.0/24" {
		t.Fatalf("range %s .. %s", parts[0], parts[255])
	}
	small, err := SplitCIDR("10.1.2.0/24", 1)
	if err != nil || len(small) != 1 || small[0] != "10.1.2.0/24" {
		t.Fatalf("small=%v err=%v", small, err)
	}
	ip, err := SplitCIDR("192.0.2.8/32", 4)
	if err != nil || len(ip) != 1 || ip[0] != "192.0.2.8/32" {
		t.Fatalf("ip=%v err=%v", ip, err)
	}
}

func TestSplitCIDRv6(t *testing.T) {
	parts, err := SplitCIDR("2001:db8::/120", 1)
	if err != nil || len(parts) != 1 || parts[0] != "2001:db8::/120" {
		t.Fatalf("parts=%v err=%v", parts, err)
	}
	parts, err = SplitCIDR("2001:db8::/118", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 4 {
		t.Fatalf("len=%d want 4: %v", len(parts), parts)
	}
}

func TestSplitCIDRTooBroad(t *testing.T) {
	if _, err := SplitCIDR("10.0.0.0/8", 1); err == nil {
		t.Fatal("expected error for /8")
	}
	if _, err := SplitCIDR("2001:db8::/32", 1); err == nil {
		t.Fatal("expected error for IPv6 /32")
	}
}

func TestShardBalancesCIDRs(t *testing.T) {
	shards, err := Shard([]string{"10.2.0.0/23", "gh0xe9.top", "192.0.2.1"}, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(shards) != 2 {
		t.Fatalf("shards=%d %+v", len(shards), shards)
	}
	// /23 becomes two /24s plus two singles, so 4 pieces over 2 nodes.
	total := 0
	for _, s := range shards {
		total += len(s)
	}
	if total != 4 {
		t.Fatalf("pieces=%d want 4: %+v", total, shards)
	}
}

func TestNormalizeForScanKeepsURLAndDomain(t *testing.T) {
	vals, inv, err := NormalizeForScan([]string{"https://gh0xe9.top", "gh0xe9.top", "172.21.0.7"})
	if err != nil || len(inv) != 0 {
		t.Fatalf("err=%v invalid=%v", err, inv)
	}
	if len(vals) != 3 {
		t.Fatalf("vals=%v", vals)
	}
}
