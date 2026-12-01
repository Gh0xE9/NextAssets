package agent

import "testing"

func TestParseTaskEngines(t *testing.T) {
	cases := []struct {
		engine  string
		engines []string
		want    []string
	}{
		{"nextassets", nil, []string{engineNextAssets}},
		{"fscan", nil, []string{engineFscan}},
		{"nextassets,fscan", nil, []string{engineNextAssets, engineFscan}},
		{"nextassets + fscan", nil, []string{engineNextAssets, engineFscan}},
		{"", []string{"fscan", "nextassets"}, []string{engineFscan, engineNextAssets}},
	}
	for _, tc := range cases {
		got, err := parseTaskEngines(tc.engine, tc.engines)
		if err != nil {
			t.Fatalf("%q %v: %v", tc.engine, tc.engines, err)
		}
		if len(got) != len(tc.want) {
			t.Fatalf("%q %v: got %v want %v", tc.engine, tc.engines, got, tc.want)
		}
		for i := range got {
			if got[i] != tc.want[i] {
				t.Fatalf("%q %v: got %v want %v", tc.engine, tc.engines, got, tc.want)
			}
		}
	}
}

func TestSelectEnginesLegacyFscanOptsTrap(t *testing.T) {
	wantNA, wantFscan, err := selectEngines(&Task{Engine: "nextassets", FscanOpts: map[string]any{"-nopoc": "true"}})
	if err != nil {
		t.Fatal(err)
	}
	if wantNA || !wantFscan {
		t.Fatalf("legacy trap: na=%v fscan=%v", wantNA, wantFscan)
	}
}

func TestSelectEnginesBothKeepsNextAssetsEvenWithOpts(t *testing.T) {
	wantNA, wantFscan, err := selectEngines(&Task{Engine: "nextassets,fscan", FscanOpts: map[string]any{"-nopoc": "true"}})
	if err != nil {
		t.Fatal(err)
	}
	if !wantNA || !wantFscan {
		t.Fatalf("dual: na=%v fscan=%v", wantNA, wantFscan)
	}

	wantNA, wantFscan, err = selectEngines(&Task{Engine: "nextassets", Engines: []string{"nextassets", "fscan"}, FscanOpts: map[string]any{"-wt": "5"}})
	if err != nil {
		t.Fatal(err)
	}
	if !wantNA || !wantFscan {
		t.Fatalf("dual slice: na=%v fscan=%v", wantNA, wantFscan)
	}
}

func TestSelectEnginesDefaultAndUnknown(t *testing.T) {
	wantNA, wantFscan, err := selectEngines(&Task{})
	if err != nil || !wantNA || wantFscan {
		t.Fatalf("default: na=%v fscan=%v err=%v", wantNA, wantFscan, err)
	}
	if _, _, err := selectEngines(&Task{Engine: "nuclei"}); err == nil {
		t.Fatal("expected unknown engine error")
	}
}
