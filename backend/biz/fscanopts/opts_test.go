package fscanopts

import "testing"

func TestCatalogCoversAgentKeys(t *testing.T) {
	keys := map[string]bool{}
	for _, f := range Catalog() {
		keys[f.Key] = true
	}
	for _, need := range []string{"-m", "-nobr", "-nopoc", "-np", "-wt", "-proxy", "-pocname", "-time", "-socks5", "-user", "-pwd", "extra"} {
		if !keys[need] {
			t.Fatalf("missing field %s", need)
		}
	}
}

func TestNormalizeDropsAllMode(t *testing.T) {
	got := Normalize(map[string]string{"-m": "all", "-nobr": "true", "extra": "-debug"})
	if _, ok := got["-m"]; ok {
		t.Fatalf("all mode should be omitted: %#v", got)
	}
	if got["-nobr"] != "true" || got["extra"] != "-debug" {
		t.Fatalf("%#v", got)
	}
}
