package passive

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type rewriteTransport struct {
	base http.RoundTripper
	host string
}

func (t *rewriteTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	u := *req.URL
	u.Scheme = "http"
	u.Host = strings.TrimPrefix(t.host, "http://")
	nr := req.Clone(req.Context())
	nr.URL = &u
	nr.Host = u.Host
	return t.base.RoundTrip(nr)
}

func testClient(ts *httptest.Server) *http.Client {
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: &rewriteTransport{base: http.DefaultTransport, host: ts.Listener.Addr().String()},
	}
}

func TestFOFACountAndPullPagination(t *testing.T) {
	pages := 0
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("key") == "" {
			t.Errorf("missing official key parameter")
		}
		q, _ := base64.StdEncoding.DecodeString(r.URL.Query().Get("qbase64"))
		if string(q) != `domain="gh0xe9.top"` {
			t.Errorf("qbase64=%q", q)
		}
		pages++
		page := r.URL.Query().Get("page")
		results := [][]string{{"https://gh0xe9.top", "104.21.53.235", "443", "https", "gh0xe9.top", "Home"}}
		if strings.Contains(r.URL.Path, "/next") || page == "2" {
			results = [][]string{{"www.gh0xe9.top", "172.67.219.236", "80", "http", "www.gh0xe9.top", "WWW"}}
		}
		rows := make([]any, 0, len(results))
		// Pad to field count: ip,port,protocol,host,domain,title,...
		for _, src := range results {
			row := make([]any, 15)
			// Our fields are ip,port,protocol,host,domain,title,...
			// But I packed host-like first in src. Map explicitly.
			if len(src) >= 6 {
				row[0] = src[1] // ip
				row[1] = src[2] // port
				row[2] = src[3] // protocol
				row[3] = src[0] // host
				row[4] = src[4] // domain
				row[5] = src[5] // title
				row[9] = src[0] // link
			}
			rows = append(rows, row)
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"error": false, "size": 2, "page": 1, "next": "token-2", "results": rows,
		})
	}))
	defer ts.Close()
	// Point official URLs at the test server by swapping constants? We rewrite host.
	// The path must match. Official path is /api/v1/search/all — test server accepts any path.
	c := &fofaClient{http: testClient(ts), key: "test-key"}
	got, err := c.count(context.Background(), `domain="gh0xe9.top"`)
	if err != nil {
		t.Fatal(err)
	}
	if got.Total != 2 || len(got.Sample) == 0 {
		t.Fatalf("count=%+v", got)
	}
	var recs []Record
	total, n, err := c.pull(context.Background(), `domain="gh0xe9.top"`, 2, func(r []Record) error {
		recs = append(recs, r...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if total != 2 || n != 2 || len(recs) != 2 {
		t.Fatalf("pull total=%d n=%d recs=%d pages=%d", total, n, len(recs), pages)
	}
	if recs[0].IP == recs[1].IP {
		t.Fatalf("expected two distinct IPs, got %+v", recs)
	}
}

func TestHunterCountAndPull(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("api-key") != "hunter-key" {
			t.Errorf("missing official api-key")
		}
		raw := r.URL.Query().Get("search")
		// Accept both padded and raw URL encoding.
		var q []byte
		var err error
		q, err = base64.RawURLEncoding.DecodeString(raw)
		if err != nil {
			q, err = base64.URLEncoding.DecodeString(raw)
		}
		if err != nil {
			t.Errorf("search not base64url: %v", err)
		}
		if string(q) != `domain="gh0xe9.top"` {
			t.Errorf("search=%q", q)
		}
		page := r.URL.Query().Get("page")
		arr := []map[string]any{{
			"ip": "104.21.53.235", "port": 443, "domain": "gh0xe9.top",
			"url": "https://gh0xe9.top", "web_title": "Home", "protocol": "https",
		}}
		if page == "2" {
			arr = []map[string]any{{
				"ip": "172.67.219.236", "port": 80, "domain": "www.gh0xe9.top",
				"url": "http://www.gh0xe9.top", "web_title": "WWW", "protocol": "http",
			}}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 200, "msg": "success",
			"data": map[string]any{"total": 12, "arr": arr, "rest_quota": "90"},
		})
	}))
	defer ts.Close()
	c := &hunterClient{http: testClient(ts), key: "hunter-key"}
	got, err := c.count(context.Background(), `domain="gh0xe9.top"`)
	if err != nil || got.Total != 12 {
		t.Fatalf("count=%+v err=%v", got, err)
	}
	var recs []Record
	_, n, err := c.pull(context.Background(), `domain="gh0xe9.top"`, 2, func(r []Record) error {
		recs = append(recs, r...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 || recs[0].Domain != "gh0xe9.top" {
		t.Fatalf("n=%d recs=%+v", n, recs)
	}
}

func TestQuakeCountAndPull(t *testing.T) {
	var sawToken bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-QuakeToken") != "quake-key" {
			t.Errorf("missing official X-QuakeToken")
		} else {
			sawToken = true
		}
		if r.Method != http.MethodPost {
			t.Errorf("method %s", r.Method)
		}
		body, _ := io.ReadAll(r.Body)
		var req map[string]any
		_ = json.Unmarshal(body, &req)
		if req["query"] != `domain:"gh0xe9.top"` {
			t.Errorf("query=%v", req["query"])
		}
		start, _ := req["start"].(float64)
		ip := "104.21.53.235"
		port := 443
		if start > 0 {
			ip = "172.67.219.236"
			port = 80
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"code": 0, "message": "ok",
			"data": []any{map[string]any{
				"ip": ip, "port": port, "hostname": "gh0xe9.top",
				"service": map[string]any{"name": "http", "http": map[string]any{"host": "gh0xe9.top", "title": "Home"}},
			}},
			"meta": map[string]any{"pagination": map[string]any{"count": 1, "total": 2}},
		})
	}))
	defer ts.Close()
	c := &quakeClient{http: testClient(ts), key: "quake-key"}
	got, err := c.count(context.Background(), `domain:"gh0xe9.top"`)
	if err != nil || got.Total != 2 {
		t.Fatalf("count=%+v err=%v", got, err)
	}
	var recs []Record
	_, n, err := c.pull(context.Background(), `domain:"gh0xe9.top"`, 2, func(r []Record) error {
		recs = append(recs, r...)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !sawToken || n != 2 || recs[0].IP == recs[1].IP {
		t.Fatalf("n=%d recs=%+v token=%v", n, recs, sawToken)
	}
}

func TestVendorErrorSurfaces(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"error":true,"errmsg":"[-402] query syntax error"}`))
	}))
	defer ts.Close()
	c := &fofaClient{http: testClient(ts), key: "k"}
	_, err := c.count(context.Background(), `bad[[[`)
	if err == nil || !strings.Contains(err.Error(), "syntax") {
		t.Fatalf("err=%v", err)
	}
}

func TestDedupAndScanTarget(t *testing.T) {
	a := Record{URL: "https://gh0xe9.top/", IP: "1.1.1.1", Port: 443}
	b := Record{URL: "https://gh0xe9.top/", IP: "2.2.2.2", Port: 443}
	if a.DedupKey() != b.DedupKey() {
		t.Fatalf("same URL should share a key: %s vs %s", a.DedupKey(), b.DedupKey())
	}
	if a.ScanTarget() != "https://gh0xe9.top" {
		t.Fatalf("scan target %q", a.ScanTarget())
	}
	ip := Record{IP: "192.0.2.1", Port: 80}
	if ip.ScanTarget() != "192.0.2.1" {
		t.Fatalf("ip target %q", ip.ScanTarget())
	}
}

func TestNormalizeQueries(t *testing.T) {
	_, err := normalizeQueries([]PlatformQuery{{Platform: "fofa", Query: ""}})
	if err == nil {
		t.Fatal("empty query should fail")
	}
	got, err := normalizeQueries([]PlatformQuery{{Platform: "夸克", Query: `domain:"gh0xe9.top"`}})
	if err != nil || got[0].Platform != PlatformQuake {
		t.Fatalf("夸克 alias: %+v err=%v", got, err)
	}
}
