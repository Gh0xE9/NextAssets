package intel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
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
	if err := db.AutoMigrate(&node.SystemSetting{}, &model.Asset{}); err != nil {
		t.Fatal(err)
	}
	if err := Ensure(db); err != nil {
		t.Fatal(err)
	}
	return db
}

func TestNormalizeDomain(t *testing.T) {
	cases := map[string]string{
		"Example.COM":           "example.com",
		" https://a.b.com/x?y ": "a.b.com",
		"*.wild.example.com":    "wild.example.com",
		"host.example.com:8443": "host.example.com",
		"1.2.3.4":               "",
		"腾讯科技（深圳）有限公司":          "",
		"localhost":             "",
		"-bad-.com":             "",
	}
	for in, want := range cases {
		if got := NormalizeDomain(in); got != want {
			t.Errorf("NormalizeDomain(%q) = %q want %q", in, got, want)
		}
	}
}

func TestFormatPercent(t *testing.T) {
	if formatPercent("60") != "60%" || formatPercent("60%") != "60%" || formatPercent(" 12.5 ") != "12.5%" || formatPercent("") != "" {
		t.Fatalf("percent formatting wrong")
	}
}

// newVendor stands in for both vendors and counts billed calls.
func newVendor(t *testing.T, icpBody, equityBody string) (*httptest.Server, *int32) {
	t.Helper()
	var calls int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&calls, 1)
		switch {
		case r.URL.Path == qccICPPath || r.URL.Path == tycICPCompanyPath:
			_, _ = io.WriteString(w, icpBody)
		default:
			_, _ = io.WriteString(w, equityBody)
		}
	}))
	t.Cleanup(srv.Close)
	return srv, &calls
}

const qccICPBody = `{"Status":"200","Message":"查询成功","Result":[
 {"CompanyName":"示例网络科技有限公司","HomeSite":"www.example.com","YuMing":"example.com;Example.net","BeiAn":"浙ICP备00000000号","Title":"示例","SDate":"2024-02-02","Status":"1"},
 {"CompanyName":"示例网络科技有限公司","HomeSite":"www.example.org","YuMing":"www.example.org","BeiAn":"浙ICP备00000000号-2","Title":"示例二","SDate":"2024-02-02","Status":"1"}]}`

const qccEquityBody = `{"Status":"200","Message":"查询成功","Result":{"KeyNo":"r","Name":"示例网络科技有限公司","Children":[{"KeyNo":"c1","Name":"子公司","FundedRatio":"100%"}]}}`

func TestServiceICPCachesAndMatchesAssets(t *testing.T) {
	db := testDB(t)
	srv, calls := newVendor(t, qccICPBody, qccEquityBody)
	if err := node.SaveSettings(db, map[string]string{
		SettingProvider: ProviderQCC, SettingQCCKey: "appkey123", SettingQCCSecretKey: "secret456",
	}); err != nil {
		t.Fatal(err)
	}
	// An asset center row for one of the filed domains.
	db.Create(&model.Asset{Domain: "Example.net", IP: "203.0.113.7", Hash: "h1", Status: 1})

	svc := NewService(db)
	svc.HTTP = srv.Client()
	svc.SetBaseURLs(srv.URL, srv.URL)

	res, err := svc.ICP(context.Background(), "示例网络科技有限公司", false, Actor{ID: 1, Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if res.Provider != ProviderQCC || res.By != "company" || res.Company != "示例网络科技有限公司" || len(res.Records) != 2 {
		t.Fatalf("result wrong: %+v", res)
	}
	if res.Cached {
		t.Fatalf("first call must not be cached")
	}
	if len(res.AssetMatches) != 1 || res.AssetMatches[0].AssetID == 0 || res.AssetMatches[0].Domain != "example.net" {
		t.Fatalf("asset matches wrong: %+v", res.AssetMatches)
	}
	if atomic.LoadInt32(calls) != 1 {
		t.Fatalf("vendor calls = %d want 1", *calls)
	}

	// Second identical lookup is served from the cache: no billed call.
	res2, err := svc.ICP(context.Background(), "示例网络科技有限公司", false, Actor{ID: 1, Username: "admin"})
	if err != nil {
		t.Fatal(err)
	}
	if !res2.Cached || len(res2.Records) != 2 || len(res2.AssetMatches) != 1 {
		t.Fatalf("cached result wrong: cached=%v recs=%d matches=%+v", res2.Cached, len(res2.Records), res2.AssetMatches)
	}
	if atomic.LoadInt32(calls) != 1 {
		t.Fatalf("cache must prevent a second vendor call, got %d", *calls)
	}

	// refresh=true bypasses the cache.
	if _, err := svc.ICP(context.Background(), "示例网络科技有限公司", true, Actor{ID: 1, Username: "admin"}); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(calls) != 2 {
		t.Fatalf("refresh must call the vendor, got %d", *calls)
	}

	// History records ok + cached + ok.
	rows, total, err := svc.History(10, 0)
	if err != nil || total != 3 {
		t.Fatalf("history total=%d err=%v", total, err)
	}
	if rows[0].Kind != "icp" || rows[1].Status != "cached" || rows[0].Username != "admin" {
		t.Fatalf("history rows wrong: %+v", rows)
	}
}

func TestServiceDomainKeywordWithCompanyOnlyProvider(t *testing.T) {
	db := testDB(t)
	srv, calls := newVendor(t, qccICPBody, qccEquityBody)
	_ = node.SaveSettings(db, map[string]string{SettingProvider: ProviderQCC, SettingQCCKey: "k1234", SettingQCCSecretKey: "s1234"})
	svc := NewService(db)
	svc.HTTP = srv.Client()
	svc.SetBaseURLs(srv.URL, srv.URL)

	_, err := svc.ICP(context.Background(), "https://example.com/path", false, Actor{})
	if !errors.Is(err, ErrUnsupported) {
		t.Fatalf("want ErrUnsupported for a domain on Qichacha, got %v", err)
	}
	if atomic.LoadInt32(calls) != 0 {
		t.Fatalf("unsupported lookup must not call the vendor")
	}
}

func TestServiceEquityCachePerLevel(t *testing.T) {
	db := testDB(t)
	srv, calls := newVendor(t, qccICPBody, qccEquityBody)
	_ = node.SaveSettings(db, map[string]string{SettingProvider: ProviderQCC, SettingQCCKey: "k1234", SettingQCCSecretKey: "s1234"})
	svc := NewService(db)
	svc.HTTP = srv.Client()
	svc.SetBaseURLs(srv.URL, srv.URL)

	res, err := svc.Equity(context.Background(), "示例网络科技有限公司", 2, false, Actor{ID: 2, Username: "ops"})
	if err != nil {
		t.Fatal(err)
	}
	if res.NodeCount != 2 || res.Depth != 1 || len(res.Edges) != 1 || res.Edges[0].Percent != "100%" {
		t.Fatalf("equity result wrong: %+v", res)
	}
	if _, err := svc.Equity(context.Background(), "示例网络科技有限公司", 2, false, Actor{ID: 2, Username: "ops"}); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(calls) != 1 {
		t.Fatalf("same level must hit the cache, calls=%d", *calls)
	}
	if _, err := svc.Equity(context.Background(), "示例网络科技有限公司", 3, false, Actor{ID: 2, Username: "ops"}); err != nil {
		t.Fatal(err)
	}
	if atomic.LoadInt32(calls) != 2 {
		t.Fatalf("a different level is a different paid query, calls=%d", *calls)
	}
}

func TestServiceNotConfiguredAndStatus(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	if _, err := svc.ICP(context.Background(), "any", false, Actor{}); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
	st := svc.Status()
	if st.Configured || st.Provider != ProviderQCC {
		t.Fatalf("default status wrong: %+v", st)
	}
	_ = node.SaveSettings(db, map[string]string{SettingProvider: "tianyancha", SettingTYCToken: "tok12345"})
	st = svc.Status()
	if !st.Configured || st.Provider != ProviderTYC || st.Providers[ProviderQCC] || !st.Providers[ProviderTYC] {
		t.Fatalf("tianyancha status wrong: %+v", st)
	}
}

func TestServiceVendorFailureIsLogged(t *testing.T) {
	db := testDB(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"Status":"101","Message":"没有访问权限","Result":null}`)
	}))
	defer srv.Close()
	_ = node.SaveSettings(db, map[string]string{SettingProvider: ProviderQCC, SettingQCCKey: "k1234", SettingQCCSecretKey: "s1234"})
	svc := NewService(db)
	svc.HTTP = srv.Client()
	svc.SetBaseURLs(srv.URL, srv.URL)

	_, err := svc.ICP(context.Background(), "某公司", false, Actor{ID: 3, Username: "a"})
	var pe *ProviderError
	if !errors.As(err, &pe) {
		t.Fatalf("want ProviderError, got %v", err)
	}
	rows, total, _ := svc.History(10, 0)
	if total != 1 || rows[0].Status != "error" || rows[0].Error == "" {
		t.Fatalf("failure must be logged: total=%d rows=%+v", total, rows)
	}
	// A failed lookup is not cached.
	if svc.cachedICP("icp|company|某公司", ProviderQCC) != nil {
		t.Fatalf("failed lookups must not be cached")
	}

	tr, err := svc.Test(context.Background(), ProviderQCC)
	if err != nil || tr.OK || tr.Message == "" {
		t.Fatalf("test must report the auth failure: %+v %v", tr, err)
	}
}

func TestServiceTestOK(t *testing.T) {
	db := testDB(t)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"Status":"201","Message":"查询无记录","Result":null}`)
	}))
	defer srv.Close()
	_ = node.SaveSettings(db, map[string]string{SettingProvider: ProviderQCC, SettingQCCKey: "k1234", SettingQCCSecretKey: "s1234"})
	svc := NewService(db)
	svc.HTTP = srv.Client()
	svc.SetBaseURLs(srv.URL, srv.URL)
	tr, err := svc.Test(context.Background(), "")
	if err != nil || !tr.OK || tr.Provider != ProviderQCC {
		t.Fatalf("test should pass: %+v %v", tr, err)
	}
}

func TestClearHistory(t *testing.T) {
	db := testDB(t)
	svc := NewService(db)
	svc.log(ProviderQCC, "icp", "x", "ok", 1, "", Actor{ID: 1}, 5)
	svc.log(ProviderQCC, "equity", "y", "ok", 2, "", Actor{ID: 1}, 6)
	if err := svc.ClearHistory(); err != nil {
		t.Fatal(err)
	}
	_, total, _ := svc.History(10, 0)
	if total != 0 {
		t.Fatalf("history not cleared: %d", total)
	}
}
