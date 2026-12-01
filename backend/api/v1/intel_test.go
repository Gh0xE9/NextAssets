package v1

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/intel"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

type intelVendor struct {
	status string // Qichacha Status returned by the stub
	hits   int
}

func (v *intelVendor) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		v.hits++
		if v.status == "200" && r.URL.Path == "/WebSiteV4/GetCompanyWebSite" {
			_, _ = io.WriteString(w, `{"Status":"200","Message":"查询成功","Result":[{"CompanyName":"示例网络科技有限公司","HomeSite":"www.example.com","YuMing":"example.com;example.net","BeiAn":"浙ICP备00000000号","Title":"示例","SDate":"2024-02-02","Status":"1"}]}`)
			return
		}
		if v.status == "200" {
			_, _ = io.WriteString(w, `{"Status":"200","Message":"查询成功","Result":{"KeyNo":"r","Name":"示例网络科技有限公司","Children":[{"KeyNo":"c1","Name":"子公司","FundedRatio":"100%"}]}}`)
			return
		}
		msg := "查询无记录"
		if v.status != "201" {
			msg = "没有访问权限"
		}
		_, _ = io.WriteString(w, `{"Status":"`+v.status+`","Message":"`+msg+`","Result":null}`)
	})
}

// intelRouter mounts the real handler behind a stub that signs the request in
// as the given user (the real Auth middleware is covered by the JWT tests).
// status is the Qichacha Status the vendor stub answers with.
func intelRouter(t *testing.T, db *gorm.DB, user *auth.User, status string) (*gin.Engine, *intelVendor) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	vendor := &intelVendor{status: status}
	srv := httptest.NewServer(vendor.handler())
	t.Cleanup(srv.Close)
	h := NewIntelHandler(db)
	h.svc.HTTP = srv.Client()
	h.svc.SetBaseURLs(srv.URL, srv.URL)
	r := gin.New()
	grp := r.Group("/api/v1/intel", func(c *gin.Context) {
		if user != nil {
			auth.SetContext(c, user, &auth.Claims{Username: user.Username, UserID: user.ID, Role: user.Role})
		}
		c.Next()
	})
	h.RegisterRoutes(grp)
	return r, vendor
}

func doJSON(t *testing.T, r *gin.Engine, method, path, body string) (int, map[string]any) {
	t.Helper()
	var rd *strings.Reader
	if body == "" {
		rd = strings.NewReader("")
	} else {
		rd = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rd)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	out := map[string]any{}
	_ = json.Unmarshal(w.Body.Bytes(), &out)
	return w.Code, out
}

func intelTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&node.SystemSetting{}, &model.Asset{}); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestIntelRoutesEndToEnd(t *testing.T) {
	db := intelTestDB(t)
	admin := &auth.User{ID: 1, Username: "admin", Role: auth.RoleAdmin, Enabled: true}

	// Without credentials the lookups explain where to configure them.
	r, _ := intelRouter(t, db, admin, "200")
	code, out := doJSON(t, r, http.MethodGet, "/api/v1/intel/status", "")
	if code != 200 || out["configured"] != false || out["provider"] != "qichacha" {
		t.Fatalf("status: %d %v", code, out)
	}
	code, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/icp", `{"keyword":"示例网络科技有限公司"}`)
	if code != 400 || out["code"] != "not_configured" {
		t.Fatalf("unconfigured icp: %d %v", code, out)
	}

	// Configure bogus Qichacha credentials and an asset that matches a filed domain.
	if err := node.SaveSettings(db, map[string]string{
		intel.SettingProvider: intel.ProviderQCC, intel.SettingQCCKey: "k1234", intel.SettingQCCSecretKey: "s1234",
	}); err != nil {
		t.Fatal(err)
	}
	db.Create(&model.Asset{Domain: "example.net", IP: "203.0.113.7", Hash: "h1", Status: 1})
	r, vendor := intelRouter(t, db, admin, "200")

	code, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/icp", `{"keyword":"示例网络科技有限公司"}`)
	if code != 200 {
		t.Fatalf("icp: %d %v", code, out)
	}
	if out["company"] != "示例网络科技有限公司" || out["by"] != "company" || out["cached"] != false {
		t.Fatalf("icp header wrong: %v", out)
	}
	recs := out["records"].([]any)
	if len(recs) != 1 || recs[0].(map[string]any)["license_no"] != "浙ICP备00000000号" {
		t.Fatalf("icp records wrong: %v", recs)
	}
	if m := out["asset_matches"].([]any); len(m) != 1 || m[0].(map[string]any)["domain"] != "example.net" {
		t.Fatalf("asset matches wrong: %v", out["asset_matches"])
	}
	if vendor.hits != 1 {
		t.Fatalf("vendor hits = %d", vendor.hits)
	}

	// Same keyword again: served from cache, vendor not called.
	_, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/icp", `{"keyword":"示例网络科技有限公司"}`)
	if out["cached"] != true || vendor.hits != 1 {
		t.Fatalf("cache miss: cached=%v hits=%d", out["cached"], vendor.hits)
	}

	// A domain keyword is unsupported on Qichacha and never reaches the vendor.
	code, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/icp", `{"keyword":"https://www.example.com/a"}`)
	if code != 400 || out["code"] != "unsupported" || vendor.hits != 1 {
		t.Fatalf("domain on qichacha: %d %v hits=%d", code, out, vendor.hits)
	}

	// Equity tree.
	code, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/equity", `{"company":"示例网络科技有限公司","level":2}`)
	if code != 200 || out["node_count"] != float64(2) || out["depth"] != float64(1) || out["direction"] != "down" {
		t.Fatalf("equity: %d %v", code, out)
	}
	edges := out["edges"].([]any)
	if len(edges) != 1 || edges[0].(map[string]any)["percent"] != "100%" {
		t.Fatalf("equity edges wrong: %v", edges)
	}

	// Validation.
	code, _ = doJSON(t, r, http.MethodPost, "/api/v1/intel/icp", `{"keyword":"   "}`)
	if code != 400 {
		t.Fatalf("empty keyword: %d", code)
	}
	code, _ = doJSON(t, r, http.MethodPost, "/api/v1/intel/equity", `not json`)
	if code != 400 {
		t.Fatalf("bad json: %d", code)
	}

	// History, newest first: equity ok, unsupported domain attempt, cached, icp ok.
	code, out = doJSON(t, r, http.MethodGet, "/api/v1/intel/history?limit=10", "")
	if code != 200 || out["total"] != float64(4) {
		t.Fatalf("history: %d %v", code, out)
	}
	items := out["items"].([]any)
	first := items[0].(map[string]any)
	second := items[1].(map[string]any)
	third := items[2].(map[string]any)
	if first["kind"] != "equity" || first["username"] != "admin" || second["status"] != "error" || third["status"] != "cached" {
		t.Fatalf("history order wrong: %v", items)
	}

	// Credential test with a vendor that accepts (no record).
	r, _ = intelRouter(t, db, admin, "201")
	code, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/test", `{"provider":"qichacha"}`)
	if code != 200 || out["ok"] != true {
		t.Fatalf("test ok: %d %v", code, out)
	}
	// Credential test with a vendor that rejects the key.
	r, _ = intelRouter(t, db, admin, "101")
	code, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/test", `{"provider":"qichacha"}`)
	if code != 200 || out["ok"] != false || !strings.Contains(out["message"].(string), "rejected") {
		t.Fatalf("test rejected: %d %v", code, out)
	}
	// A lookup against the rejecting vendor is a 502 with the vendor message.
	code, out = doJSON(t, r, http.MethodPost, "/api/v1/intel/icp", `{"keyword":"某公司","refresh":true}`)
	if code != 502 || out["code"] != "vendor_error" {
		t.Fatalf("vendor error: %d %v", code, out)
	}

	// Admin-only endpoints.
	code, _ = doJSON(t, r, http.MethodDelete, "/api/v1/intel/history", "")
	if code != 200 {
		t.Fatalf("clear history: %d", code)
	}
	_, out = doJSON(t, r, http.MethodGet, "/api/v1/intel/history", "")
	if out["total"] != float64(0) {
		t.Fatalf("history not cleared: %v", out)
	}
}

func TestIntelNonAdminCannotTestOrClear(t *testing.T) {
	db := intelTestDB(t)
	_ = node.SaveSettings(db, map[string]string{intel.SettingQCCKey: "k1234", intel.SettingQCCSecretKey: "s1234"})
	for _, role := range []string{auth.RoleReadOnly, auth.RoleProject} {
		u := &auth.User{ID: 2, Username: role, Role: role, Enabled: true}
		r, vendor := intelRouter(t, db, u, "200")
		if code, _ := doJSON(t, r, http.MethodPost, "/api/v1/intel/test", `{}`); code != 403 {
			t.Fatalf("%s test: want 403 got %d", role, code)
		}
		if code, _ := doJSON(t, r, http.MethodDelete, "/api/v1/intel/history", ""); code != 403 {
			t.Fatalf("%s clear: want 403 got %d", role, code)
		}
		if vendor.hits != 0 {
			t.Fatalf("%s: forbidden calls must not reach the vendor", role)
		}
	}
}

func TestIntelSettingsValidation(t *testing.T) {
	if msg := validateSetting("intel.provider", "nope"); msg == "" {
		t.Fatal("invalid provider must be rejected")
	}
	if msg := validateSetting("intel.provider", "tianyancha"); msg != "" {
		t.Fatalf("tianyancha must be accepted: %s", msg)
	}
	if msg := validateSetting("intel.qcc_key", "bad key with spaces"); msg == "" {
		t.Fatal("malformed key must be rejected")
	}
	if msg := validateSetting("intel.qcc_key", "abc_123-xyz"); msg != "" {
		t.Fatalf("well-formed key rejected: %s", msg)
	}
	if msg := validateSetting("intel.qcc_secret_key", ""); msg != "" {
		t.Fatalf("empty secret must be allowed (means not set): %s", msg)
	}
	if !node.SecretKeys["intel.qcc_secret_key"] {
		t.Fatal("intel secrets must be masked in GET /settings")
	}
	if masked := publicSettings(testDBForSettings(t)); masked["intel.provider"] != "qichacha" {
		t.Fatalf("provider default missing: %v", masked)
	}
}

func testDBForSettings(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&node.SystemSetting{}); err != nil {
		t.Fatal(err)
	}
	return db
}
