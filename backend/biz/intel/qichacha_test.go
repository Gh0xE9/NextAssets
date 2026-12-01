package intel

import (
	"context"
	"crypto/md5"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestQCCSignatureMatchesVendorRule(t *testing.T) {
	c := newQCC(nil, "appkey123", "secret456")
	now := time.Unix(1700000000, 0)
	ts, token := c.sign(now)
	if ts != "1700000000" {
		t.Fatalf("timespan = %q", ts)
	}
	sum := md5.Sum([]byte("appkey123" + "1700000000" + "secret456"))
	want := strings.ToUpper(hex.EncodeToString(sum[:]))
	if token != want {
		t.Fatalf("token = %q want %q", token, want)
	}
	if token != strings.ToUpper(token) || len(token) != 32 {
		t.Fatalf("token must be 32 upper-case hex chars")
	}
}

func TestQCCICPByCompany(t *testing.T) {
	var gotPath, gotKey, gotSearch, gotToken, gotSpan string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotKey = r.URL.Query().Get("key")
		gotSearch = r.URL.Query().Get("searchKey")
		gotToken = r.Header.Get("Token")
		gotSpan = r.Header.Get("Timespan")
		_, _ = io.WriteString(w, `{"Status":"200","Message":"查询成功","OrderNumber":"N1","Result":[
			{"KeyNo":"","CompanyName":"腾讯科技（深圳）有限公司","HomeSite":"www.qq.com","SDate":"2024-01-01","Status":"1","TypeName":"","YuMing":"qq.com;Tenpay.com","BeiAn":"粤B2-20090059","Title":"腾讯网"}]}`)
	}))
	defer srv.Close()

	c := newQCC(srv.Client(), "appkey123", "secret456")
	c.base = srv.URL
	recs, owner, err := c.ICPByCompany(context.Background(), "腾讯科技（深圳）有限公司")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != qccICPPath {
		t.Fatalf("path = %q want %q", gotPath, qccICPPath)
	}
	if gotKey != "appkey123" || gotSearch != "腾讯科技（深圳）有限公司" {
		t.Fatalf("unexpected query: key=%q searchKey=%q", gotKey, gotSearch)
	}
	if len(gotToken) != 32 || gotSpan == "" {
		t.Fatalf("auth headers missing: token=%q timespan=%q", gotToken, gotSpan)
	}
	if owner != "腾讯科技（深圳）有限公司" || len(recs) != 1 {
		t.Fatalf("owner=%q recs=%d", owner, len(recs))
	}
	r := recs[0]
	if r.LicenseNo != "粤B2-20090059" || r.Domain != "qq.com;tenpay.com" || r.SiteName != "腾讯网" || r.SiteURL != "www.qq.com" || r.PublishDate != "2024-01-01" {
		t.Fatalf("normalized record wrong: %+v", r)
	}
}

func TestQCCNoRecordAndAuthFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("searchKey") == "missing" {
			_, _ = io.WriteString(w, `{"Status":"201","Message":"查询无记录","Result":null}`)
			return
		}
		_, _ = io.WriteString(w, `{"Status":"101","Message":"没有访问权限，请确认Token已更新或接口已授权","Result":null}`)
	}))
	defer srv.Close()
	c := newQCC(srv.Client(), "k", "s")
	c.base = srv.URL

	recs, _, err := c.ICPByCompany(context.Background(), "missing")
	if err != nil || len(recs) != 0 {
		t.Fatalf("no record must not be an error: %v %v", recs, err)
	}
	_, _, err = c.ICPByCompany(context.Background(), "any")
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "101" {
		t.Fatalf("want ProviderError code 101, got %v", err)
	}
	if strings.Contains(err.Error(), "k+s") {
		t.Fatalf("error leaks credentials: %v", err)
	}
}

func TestQCCNotConfiguredAndDomainUnsupported(t *testing.T) {
	c := newQCC(nil, "", "s")
	if _, _, err := c.ICPByCompany(context.Background(), "x"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
	c = newQCC(nil, "k", "s")
	if _, _, err := c.ICPByDomain(context.Background(), "example.com"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("want ErrUnsupported, got %v", err)
	}
}

func TestQCCEquityTree(t *testing.T) {
	var gotLevel string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotLevel = r.URL.Query().Get("level")
		if r.URL.Path != qccEquityPath {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"Status":"200","Message":"查询成功","Result":{"KeyNo":"root","Name":"甲公司","Count":"2","Children":[
			{"KeyNo":"c1","Name":"乙公司","Category":"企业","FundedRatio":"60","InParentActualRadio":"60%","Count":"1","Grade":"1","ShouldCapi":"1000","ShortStatus":"存续",
			 "Children":[{"KeyNo":"c2","Name":"丙公司","FundedRatio":"51%","Count":"0","Grade":"2","ShouldCapi":"500","ShortStatus":"在业"}]},
			{"KeyNo":"c3","Name":"丁公司","FundedRatio":"100%","Count":"0","ShortStatus":"注销"}]}}`)
	}))
	defer srv.Close()
	c := newQCC(srv.Client(), "k", "s")
	c.base = srv.URL

	res, err := c.Equity(context.Background(), "甲公司", 9)
	if err != nil {
		t.Fatal(err)
	}
	if gotLevel != "4" {
		t.Fatalf("level must clamp to 4, got %q", gotLevel)
	}
	if res.NodeCount != 4 || res.Depth != 2 || len(res.Edges) != 3 {
		t.Fatalf("nodes=%d depth=%d edges=%d", res.NodeCount, res.Depth, len(res.Edges))
	}
	if res.Root == nil || res.Root.Name != "甲公司" || len(res.Root.Children) != 2 {
		t.Fatalf("root wrong: %+v", res.Root)
	}
	c1 := res.Root.Children[0]
	if c1.Percent != "60%" || c1.Actual != "60%" || c1.Capital != "1000" || c1.Status != "存续" {
		t.Fatalf("child mapping wrong: %+v", c1)
	}
	if len(res.Root.Children[0].Children) != 1 || res.Root.Children[0].Children[0].Name != "丙公司" {
		t.Fatalf("grandchild missing: %+v", res.Root.Children[0].Children)
	}
	if res.Edges[0].From != "qcc:root" || res.Edges[0].To != "qcc:c1" || res.Edges[0].Percent != "60%" {
		t.Fatalf("edge[0] wrong: %+v", res.Edges[0])
	}
	if res.Direction != "down" {
		t.Fatalf("Qichacha penetration is the outbound tree")
	}
}

func TestQCCInvalidJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `<html>blocked</html>`)
	}))
	defer srv.Close()
	c := newQCC(srv.Client(), "k", "s")
	c.base = srv.URL
	if _, _, err := c.ICPByCompany(context.Background(), "x"); err == nil || !strings.Contains(err.Error(), "invalid JSON") {
		t.Fatalf("want invalid JSON error, got %v", err)
	}
}
