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
		{"nuclei", nil, []string{engineNuclei}},
		{"nextassets,fscan,nuclei", nil, []string{engineNextAssets, engineFscan, engineNuclei}},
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
	wantNA, wantFscan, wantNuclei, err := selectEngines(&Task{Engine: "nextassets", FscanOpts: map[string]any{"-nopoc": "true"}})
	if err != nil {
		t.Fatal(err)
	}
	if wantNA || !wantFscan || wantNuclei {
		t.Fatalf("legacy trap: na=%v fscan=%v nuclei=%v", wantNA, wantFscan, wantNuclei)
	}
}

func TestSelectEnginesBothKeepsNextAssetsEvenWithOpts(t *testing.T) {
	wantNA, wantFscan, _, err := selectEngines(&Task{Engine: "nextassets,fscan", FscanOpts: map[string]any{"-nopoc": "true"}})
	if err != nil {
		t.Fatal(err)
	}
	if !wantNA || !wantFscan {
		t.Fatalf("dual: na=%v fscan=%v", wantNA, wantFscan)
	}

	wantNA, wantFscan, _, err = selectEngines(&Task{Engine: "nextassets", Engines: []string{"nextassets", "fscan"}, FscanOpts: map[string]any{"-wt": "5"}})
	if err != nil {
		t.Fatal(err)
	}
	if !wantNA || !wantFscan {
		t.Fatalf("dual slice: na=%v fscan=%v", wantNA, wantFscan)
	}
}

func TestSelectEnginesDefaultUnknownAndNuclei(t *testing.T) {
	wantNA, wantFscan, wantNuclei, err := selectEngines(&Task{})
	if err != nil || !wantNA || wantFscan || wantNuclei {
		t.Fatalf("default: na=%v fscan=%v nuclei=%v err=%v", wantNA, wantFscan, wantNuclei, err)
	}
	wantNA, wantFscan, wantNuclei, err = selectEngines(&Task{Engine: "nuclei"})
	if err != nil || !wantNuclei || wantNA || wantFscan {
		t.Fatalf("nuclei only: na=%v fscan=%v nuclei=%v err=%v", wantNA, wantFscan, wantNuclei, err)
	}
	if _, _, _, err := selectEngines(&Task{Engine: "zap"}); err == nil {
		t.Fatal("expected unknown engine error")
	}
}
