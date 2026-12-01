package fingerprint

import (
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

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

func TestValidate(t *testing.T) {
	cases := []struct {
		r    Rule
		bad  bool
		note string
	}{
		{Rule{Name: "Nginx", Header: "Server", HeaderRe: "(?i)nginx"}, false, "header rule"},
		{Rule{Name: "Nginx", HeaderRe: "x"}, true, "header_re without header name"},
		{Rule{Name: "Nginx", Header: "Server"}, true, "header without header_re"},
		{Rule{Name: "OnlyName"}, true, "no pattern"},
		{Rule{Name: "Bad", BodyRe: "(unclosed"}, true, "invalid regex"},
		{Rule{Name: "Icon", IconHash: "abc123"}, false, "icon rule"},
		{Rule{Name: strings.Repeat("x", 101), BodyRe: "a"}, true, "name too long"},
	}
	for _, tc := range cases {
		err := tc.r.Validate()
		if tc.bad && err == nil {
			t.Fatalf("%s: expected an error", tc.note)
		}
		if !tc.bad && err != nil {
			t.Fatalf("%s: unexpected error %v", tc.note, err)
		}
	}
}

func TestMatchAllFieldsRequired(t *testing.T) {
	r := Rule{Name: "Nginx", Header: "Server", HeaderRe: "(?i)nginx", BodyRe: "welcome"}
	if ok, _ := Match(r, Header{"Server": "nginx/1.2"}, "nope", "", ""); ok {
		t.Fatal("body must also match")
	}
	if ok, _ := Match(r, Header{"Server": "apache"}, "welcome", "", ""); ok {
		t.Fatal("header must also match")
	}
	ok, ver := Match(r, Header{"Server": "nginx/1.25.3"}, "welcome page", "", "")
	if !ok {
		t.Fatal("both matching must hit")
	}
	_ = ver
}

func TestMatchVersionExtraction(t *testing.T) {
	r := Rule{Name: "PHP", Header: "X-Powered-By", HeaderRe: `(?i)php`, VersionRe: `PHP/([\d.]+)`}
	ok, ver := Match(r, Header{"X-Powered-By": "PHP/8.2.1"}, "", "", "")
	if !ok || ver != "8.2.1" {
		t.Fatalf("version extraction: ok=%v ver=%q", ok, ver)
	}
}

func TestMatchIconHash(t *testing.T) {
	r := Rule{Name: "Corp", IconHash: "aaa,bbb"}
	if ok, _ := Match(r, Header{}, "", "", "ccc"); ok {
		t.Fatal("icon must be in the list")
	}
	if ok, _ := Match(r, Header{}, "", "", "bbb"); !ok {
		t.Fatal("icon in the list must hit")
	}
}

func TestImportAndWire(t *testing.T) {
	db := testDB(t)
	yamlText := `
- name: MyCDN
  category: CDN
  header: Server
  header_re: "(?i)mycdn"
  version_re: "mycdn/([\\d.]+)"
- name: Broken
  body_re: "(unclosed"
- name: MyCDN
  category: CDN
  header: Server
  header_re: "(?i)mycdn"
  version_re: "mycdx/([\\d.]+)"
`
	created, errs, err := Import(db, yamlText)
	if err != nil {
		t.Fatal(err)
	}
	if created != 1 {
		t.Fatalf("created=%d want 1", created)
	}
	if len(errs) != 2 {
		t.Fatalf("errs=%v want 2 (invalid regex + duplicate)", errs)
	}
	rows, _ := List(db, "MyCDN", "", nil)
	if len(rows) != 1 || rows[0].Category != "CDN" {
		t.Fatalf("rows=%+v", rows)
	}
	wire := WireRules(db)
	if len(wire) != 1 || wire[0].HeaderRe != "(?i)mycdn" {
		t.Fatalf("wire=%+v", wire)
	}
	if err := SetEnabled(db, rows[0].ID, false); err != nil {
		t.Fatal(err)
	}
	if wire := WireRules(db); len(wire) != 0 {
		t.Fatalf("disabled rule must not ship: %+v", wire)
	}
}

func TestTestAll(t *testing.T) {
	db := testDB(t)
	if _, _, err := Import(db, "- name: T1\n  title_re: \"(?i)dashboard\""); err != nil {
		t.Fatal(err)
	}
	hits, err := TestAll(db, TestRequest{Title: "Admin Dashboard", Body: "", Headers: map[string]string{}})
	if err != nil {
		t.Fatal(err)
	}
	if len(hits) != 1 || hits[0]["name"] != "T1" {
		t.Fatalf("hits=%v", hits)
	}
}

func TestImportJSON(t *testing.T) {
	db := testDB(t)
	js := `[{"name":"J1","body_re":"ok"},{"name":"J2","title_re":"x"},{"name":"","body_re":"y"}]`
	created, errs, err := Import(db, js)
	if err != nil {
		t.Fatal(err)
	}
	if created != 2 || len(errs) != 1 {
		t.Fatalf("created=%d errs=%v", created, errs)
	}
}
