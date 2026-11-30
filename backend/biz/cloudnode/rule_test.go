package cloudnode

import "testing"

func TestFormatParseHostRule(t *testing.T) {
	if g := FormatHostRule(2, 2); g != "2C2G" {
		t.Fatalf("got %q", g)
	}
	if g := FormatHostRule(2, 0.5); g != "2C0.5G" {
		t.Fatalf("got %q", g)
	}
	if g := FormatHostRule(4, 8); g != "4C8G" {
		t.Fatalf("got %q", g)
	}
	for _, in := range []string{"2C2G", "2c2g", "2g2c", "2G2C", " 2C 2G "} {
		c, m, ok := ParseHostRule(in)
		if !ok || c != 2 || m != 2 {
			t.Fatalf("%q: %d %v %v", in, c, m, ok)
		}
		if !SameHostRule(in, 2, 2) {
			t.Fatalf("%q should match 2C2G", in)
		}
	}
	if _, _, ok := ParseHostRule("t3.medium"); ok {
		t.Fatal("raw instance type must not parse as a host rule")
	}
	if MemoryGiBFromMiB(2048) != 2 || MemoryGiBFromMiB(512) != 0.5 {
		t.Fatalf("mib conversion failed")
	}
}

func TestGroupOffersPicksPreferredType(t *testing.T) {
	rules := GroupOffers([]typeOffer{
		{Type: "m5.large", Family: "m5", CPU: 2, Memory: 8, Score: PreferInstanceType("aws", "", "m5.large")},
		{Type: "t3.medium", Family: "t3", CPU: 2, Memory: 4, Score: PreferInstanceType("aws", "", "t3.medium")},
		{Type: "t3.small", Family: "t3", CPU: 2, Memory: 2, Score: PreferInstanceType("aws", "", "t3.small")},
		{Type: "c5.large", Family: "c5", CPU: 2, Memory: 4, Score: PreferInstanceType("aws", "", "c5.large")},
	}, "")
	by := map[string]HostRule{}
	for _, r := range rules {
		by[r.Rule] = r
	}
	if by["2C2G"].InstanceType != "t3.small" {
		t.Fatalf("2C2G: %+v", by["2C2G"])
	}
	if by["2C4G"].InstanceType != "t3.medium" {
		t.Fatalf("2C4G should prefer t3.medium, got %+v", by["2C4G"])
	}
}
