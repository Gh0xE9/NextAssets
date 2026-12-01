package scanengine

import (
	"reflect"
	"testing"
)

func TestParseSingleAndCombined(t *testing.T) {
	cases := []struct {
		engine  string
		engines []string
		want    []string
	}{
		{"", nil, nil},
		{"nextassets", nil, []string{NextAssets}},
		{"fscan", nil, []string{Fscan}},
		{"nextassets,fscan", nil, []string{NextAssets, Fscan}},
		{"fscan,nextassets", nil, []string{Fscan, NextAssets}},
		{"nextassets, fscan, nextassets", nil, []string{NextAssets, Fscan}},
		{"nextassets+fscan", nil, []string{NextAssets, Fscan}},
		{"", []string{"nextassets", "fscan"}, []string{NextAssets, Fscan}},
		{"fscan", []string{"nextassets", "fscan"}, []string{NextAssets, Fscan}},
	}
	for _, tc := range cases {
		got, err := Parse(tc.engine, tc.engines)
		if err != nil {
			t.Fatalf("Parse(%q, %v): %v", tc.engine, tc.engines, err)
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Fatalf("Parse(%q, %v)=%v want %v", tc.engine, tc.engines, got, tc.want)
		}
	}
}

func TestParseUnknown(t *testing.T) {
	if _, err := Parse("zap", nil); err == nil {
		t.Fatal("expected error for unknown engine")
	}
	if got, err := Parse("nuclei", nil); err != nil || got[0] != Nuclei {
		t.Fatalf("nuclei must parse: %v %v", got, err)
	}
}

func TestNormalizeDefault(t *testing.T) {
	joined, list, err := Normalize("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if joined != NextAssets || !reflect.DeepEqual(list, []string{NextAssets}) {
		t.Fatalf("got %q %v", joined, list)
	}
}
