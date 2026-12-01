package node

import (
	"encoding/json"
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
)

func TestMergeAssetContextKeepsSecretsAndUnionsEngines(t *testing.T) {
	old := `{"engine":"nextassets","secret":["AKIA..."],"urlinfo":["/api/v1/users"],"jsinfo":["/app.js"],"title":"Demo","banner":"nginx"}`
	neu := `{"engine":"fscan","service":"http","banner":"Apache","type":"port"}`
	got := mergeAssetContext(old, neu)
	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatal(err)
	}
	if m["engine"] != "nextassets,fscan" {
		t.Fatalf("engine=%v", m["engine"])
	}
	secrets, _ := m["secret"].([]any)
	if len(secrets) != 1 || secrets[0] != "AKIA..." {
		t.Fatalf("secret=%v", m["secret"])
	}
	urls, _ := m["urlinfo"].([]any)
	if len(urls) != 1 {
		t.Fatalf("urlinfo=%v", m["urlinfo"])
	}
	if m["title"] != "Demo" {
		t.Fatalf("title overwritten: %v", m["title"])
	}
	if m["banner"] != "nginx" {
		t.Fatalf("banner should keep existing: %v", m["banner"])
	}
	if m["type"] != "port" || m["service"] != "http" {
		t.Fatalf("fscan keys missing: %v", m)
	}
}

func TestMergeAssetContextUnionsArrays(t *testing.T) {
	got := mergeAssetContext(`{"urlinfo":["/a"],"jsinfo":["/x.js"]}`, `{"urlinfo":["/a","/b"],"jsinfo":[]}`)
	var m map[string]any
	if err := json.Unmarshal([]byte(got), &m); err != nil {
		t.Fatal(err)
	}
	urls, _ := m["urlinfo"].([]any)
	if len(urls) != 2 {
		t.Fatalf("urlinfo=%v", urls)
	}
	js, _ := m["jsinfo"].([]any)
	if len(js) != 1 {
		t.Fatalf("jsinfo wiped: %v", js)
	}
}

func TestMergeIncomingAssetPreservesNoteAndGeo(t *testing.T) {
	existing := &model.Asset{ID: 9, Domain: "demo.local", IP: "172.21.0.7", Note: "keep me", Country: "China", Context: `{"engine":"nextassets","secret":["x"]}`, Status: 1}
	incoming := &model.Asset{Hash: "abc", IP: "172.21.0.7", Context: `{"engine":"fscan","service":"http"}`, Status: 1}
	mergeIncomingAsset(existing, incoming)
	if incoming.ID != 9 || incoming.Note != "keep me" || incoming.Country != "China" || incoming.Domain != "demo.local" {
		t.Fatalf("durable fields: %+v", incoming)
	}
	if incoming.Context == existing.Context || incoming.Context == `{"engine":"fscan","service":"http"}` {
		t.Fatalf("context not merged: %s", incoming.Context)
	}
}
