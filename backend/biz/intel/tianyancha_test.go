package intel

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTYCAuthHeaderAndICPMapping(t *testing.T) {
	var gotAuth, gotPath, gotKeyword string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotPath = r.URL.Path
		gotKeyword = r.URL.Query().Get("keyword")
		_, _ = io.WriteString(w, `{"error_code":0,"reason":"ok","result":{"total":1,"items":[
			{"icpNumber":"京ICP证030173号-1","webSiteName":"百度","domain":"baidu.com","mainLicence":"北京百度网讯科技有限公司","caseType":"企业","publishDate":"2023-05-06"}]}}`)
	}))
	defer srv.Close()
	c := newTYC(srv.Client(), "token-abc")
	c.base = srv.URL

	recs, owner, err := c.ICPByCompany(context.Background(), "北京百度网讯科技有限公司")
	if err != nil {
		t.Fatal(err)
	}
	if gotAuth != "token token-abc" {
		t.Fatalf("Authorization = %q", gotAuth)
	}
	if gotPath != tycICPCompanyPath || gotKeyword != "北京百度网讯科技有限公司" {
		t.Fatalf("path=%q keyword=%q", gotPath, gotKeyword)
	}
	if owner != "北京百度网讯科技有限公司" || len(recs) != 1 {
		t.Fatalf("owner=%q recs=%d", owner, len(recs))
	}
	r := recs[0]
	if r.LicenseNo != "京ICP证030173号-1" || r.Domain != "baidu.com" || r.SiteName != "百度" || r.Nature != "企业" || r.PublishDate != "2023-05-06" {
		t.Fatalf("normalized record wrong: %+v", r)
	}
}

func TestTYCDomainLookup(t *testing.T) {
	var gotPath, gotDomain string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotDomain = r.URL.Query().Get("domain")
		_, _ = io.WriteString(w, `{"error_code":0,"reason":"ok","result":{"total":1,"items":[{"icpNumber":"浙ICP备123号","webSiteName":"示例","domain":"example.com","mainLicence":"示例网络科技有限公司"}]}}`)
	}))
	defer srv.Close()
	c := newTYC(srv.Client(), "t")
	c.base = srv.URL
	recs, _, err := c.ICPByDomain(context.Background(), "www.Example.com")
	if err != nil {
		t.Fatal(err)
	}
	if gotPath != tycICPDomainPath || gotDomain != "www.Example.com" {
		t.Fatalf("path=%q domain=%q", gotPath, gotDomain)
	}
	if len(recs) != 1 || recs[0].LicenseNo != "浙ICP备123号" {
		t.Fatalf("recs=%+v", recs)
	}
}

func TestTYCErrorCode(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"error_code":300001,"reason":"请提交正确的请求参数","result":null}`)
	}))
	defer srv.Close()
	c := newTYC(srv.Client(), "t")
	c.base = srv.URL
	_, _, err := c.ICPByCompany(context.Background(), "x")
	var pe *ProviderError
	if !errors.As(err, &pe) || pe.Code != "300001" || !strings.Contains(err.Error(), "请求参数") {
		t.Fatalf("want ProviderError code 300001, got %v", err)
	}
}

func TestTYCDomainLookupUnsupportedPath(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, `{"error_code":300000,"reason":"请求的接口不存在","result":null}`)
	}))
	defer srv.Close()
	c := newTYC(srv.Client(), "t")
	c.base = srv.URL
	if _, _, err := c.ICPByDomain(context.Background(), "example.com"); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("unknown path must surface as ErrUnsupported, got %v", err)
	}
}

func TestTYCNotConfigured(t *testing.T) {
	c := newTYC(nil, "")
	if _, _, err := c.ICPByCompany(context.Background(), "x"); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
	if _, err := c.Equity(context.Background(), "x", 4); !errors.Is(err, ErrNotConfigured) {
		t.Fatalf("want ErrNotConfigured, got %v", err)
	}
}

func TestTYCEquityChains(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != tycEquityPath {
			t.Errorf("path = %q", r.URL.Path)
		}
		_, _ = io.WriteString(w, `{"error_code":0,"reason":"ok","result":{"total":2,"items":[
			{"name":"乙有限公司","alias":"乙","percent":"60%","cid":"c1","regStatus":"存续","regCapital":"1000万人民币","legalPersonName":"张三",
			 "chainList":[[{"type":"company","value":"乙有限公司"},{"type":"percent","value":"60%"},{"type":"company","value":"甲有限公司"}]]},
			{"name":"丙合伙企业","percent":"40%","cid":"c2","regStatus":"在业","chainList":[]}]}}`)
	}))
	defer srv.Close()
	c := newTYC(srv.Client(), "t")
	c.base = srv.URL
	res, err := c.Equity(context.Background(), "甲有限公司", 4)
	if err != nil {
		t.Fatal(err)
	}
	if res.Direction != "up" || res.Root == nil || res.Root.Name != "甲有限公司" {
		t.Fatalf("root/direction wrong: %+v", res.Root)
	}
	if len(res.Root.Children) != 2 {
		t.Fatalf("want 2 holders, got %d", len(res.Root.Children))
	}
	first := res.Root.Children[0]
	if first.Name != "乙有限公司" || first.Percent != "60%" || first.Capital != "1000万人民币" || first.Status != "存续" {
		t.Fatalf("chain mapping wrong: %+v", first)
	}
	if len(first.Children) != 1 || first.Children[0].Name != "甲有限公司" || first.Children[0].Percent != "" {
		t.Fatalf("chain tail wrong: %+v", first.Children)
	}
	// An item without chains is still shown as a direct holder.
	second := res.Root.Children[1]
	if second.Name != "丙合伙企业" || second.Percent != "40%" {
		t.Fatalf("chain-less item wrong: %+v", second)
	}
	if res.NodeCount != 4 || len(res.Edges) != 3 {
		t.Fatalf("nodes=%d edges=%d", res.NodeCount, len(res.Edges))
	}
	for _, e := range res.Edges {
		if e.From == "" || e.To == "" {
			t.Fatalf("edge with empty endpoint: %+v", e)
		}
	}
}
