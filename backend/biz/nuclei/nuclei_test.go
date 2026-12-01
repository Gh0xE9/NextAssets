package nuclei

import (
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const tplA = `id: demo-xss
info:
  name: Demo XSS
  author: gh0xe9
  severity: high
  tags: xss,demo
  description: Reflected XSS demo template.
paths:
  - "{{BaseURL}}/?x={{payload}}"`

const tplB = `id: demo-info
info:
  name: Demo Info
  severity: low
`

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := Ensure(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestParseDocuments(t *testing.T) {
	text := tplA + "\n---\n" + tplB + "\n---\nid:\n  bad\n---\nid: no-sev\ninfo:\n  name: X\n  severity: banana"
	tpls, errs := ParseDocuments(text)
	if len(tpls) != 3 {
		t.Fatalf("tpls=%d errs=%v", len(tpls), errs)
	}
	if tpls[0].TemplateID != "demo-xss" || tpls[0].Severity != "high" || tpls[0].Tags != "xss,demo" {
		t.Fatalf("tplA parsed wrong: %+v", tpls[0])
	}
	if tpls[2].Severity != "" {
		t.Fatalf("empty severity must be allowed: %+v", tpls[2])
	}
	found := false
	for _, e := range errs {
		if strings.Contains(e, "banana") {
			found = true
		}
	}
	if !found {
		t.Fatalf("unknown severity must be reported: %v", errs)
	}
}

func TestImportDedupAndBundle(t *testing.T) {
	db := testDB(t)
	created, _, err := Import(db, tplA+"\n---\n"+tplB)
	if err != nil || created != 2 {
		t.Fatalf("created=%d err=%v", created, err)
	}
	// Re-importing the same content adds nothing.
	created2, warns, _ := Import(db, tplA)
	if created2 != 0 || len(warns) != 1 {
		t.Fatalf("re-import created=%d warns=%v", created2, warns)
	}
	bundle, _, err := Bundle(db)
	if err != nil || len(bundle) != 2 {
		t.Fatalf("bundle=%d err=%v", len(bundle), err)
	}
	if !strings.Contains(bundle[0].Raw, "demo-xss") {
		t.Fatalf("raw lost: %+v", bundle[0])
	}
	if err := SetEnabled(db, 1, false); err != nil {
		t.Fatal(err)
	}
	bundle, _, _ = Bundle(db)
	if len(bundle) != 1 || bundle[0].TemplateID != "demo-info" {
		t.Fatalf("disabled template must not ship: %+v", bundle)
	}
}

func TestBundleCap(t *testing.T) {
	db := testDB(t)
	// Each doc stays under the per-template cap (256 KB) but four together
	// exceed the bundle cap (768 KB).
	big := strings.Repeat("a", 255<<10)
	for i := 0; i < 4; i++ {
		doc := strings.Replace(tplA, "id: demo-xss", "id: big-"+string(rune('a'+i)), 1)
		doc += "\n# " + big
		if _, _, err := Import(db, doc); err != nil {
			t.Fatal(err)
		}
	}
	bundle, warns, _ := Bundle(db)
	total := 0
	for _, w := range bundle {
		total += len(w.Raw)
	}
	if total > MaxBundleBytes {
		t.Fatalf("bundle exceeds the cap: %d", total)
	}
	if len(warns) == 0 {
		t.Fatal("the skipped template must be reported")
	}
}

func TestStatusCounts(t *testing.T) {
	db := testDB(t)
	if _, _, err := Import(db, tplA+"\n---\n"+tplB); err != nil {
		t.Fatal(err)
	}
	_ = SetEnabled(db, 1, false)
	var total, enabled int64
	db.Model(&Template{}).Count(&total)
	db.Model(&Template{}).Where("enabled = ?", true).Count(&enabled)
	if total != 2 || enabled != 1 {
		t.Fatalf("total=%d enabled=%d", total, enabled)
	}
}
