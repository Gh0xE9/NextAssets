package scanner

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestIsWWWApexSibling(t *testing.T) {
	if !isWWWApexSibling("gh0xe9.top", "www.gh0xe9.top") {
		t.Fatal("apex and www should be siblings")
	}
	if !isWWWApexSibling("WWW.Gh0xe9.top.", "gh0xe9.top") {
		t.Fatal("normalization should strip case and trailing dots")
	}
	if isWWWApexSibling("gh0xe9.top", "evil.example") {
		t.Fatal("unrelated hosts must not be siblings")
	}
	if isWWWApexSibling("www.foo.example.com", "foo.example.com") != true {
		t.Fatal("www.foo.example.com / foo.example.com")
	}
}

func TestCanFollowRedirect(t *testing.T) {
	origin := "gh0xe9.top"
	if !canFollowRedirect("gh0xe9.top", "gh0xe9.top", origin) {
		t.Fatal("same host")
	}
	if !canFollowRedirect("gh0xe9.top:443", "www.gh0xe9.top", origin) {
		t.Fatal("www promotion of the scanned host")
	}
	if !canFollowRedirect("www.gh0xe9.top", "gh0xe9.top", origin) {
		t.Fatal("apex promotion")
	}
	if canFollowRedirect("gh0xe9.top", "evil.example", origin) {
		t.Fatal("must not follow an off-site open redirect")
	}
	if canFollowRedirect("gh0xe9.top", "cdn.example.net", origin) {
		t.Fatal("unrelated in-path host is out of scope")
	}
}

func TestProbeWebFollows308WWW(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Host == "www.example.com" || strings.HasPrefix(r.Host, "www.example.com:") {
			w.Header().Set("Content-Type", "text/html")
			_, _ = w.Write([]byte(`<html><title>Example WWW</title><body>ok</body></html>`))
			return
		}
		w.Header().Set("Location", "http://www.example.com/")
		w.WriteHeader(http.StatusPermanentRedirect)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	host, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)

	info := probeWeb(context.Background(), newHTTPClient(3*time.Second), "http", host, port, "example.com")
	if info == nil {
		t.Fatal("expected web info")
	}
	if info.Title != "Example WWW" {
		t.Fatalf("title after 308 follow: %q status=%d redirects=%v", info.Title, info.StatusCode, info.Redirects)
	}
	if len(info.Redirects) == 0 {
		t.Fatal("redirect chain should be recorded")
	}
	if !strings.Contains(info.FinalURL, "www.example.com") {
		t.Fatalf("final URL should be the www host, got %q", info.FinalURL)
	}
	hosts := uniqueOtherHosts("example.com", info.Redirects, mustURL(info.FinalURL))
	if len(hosts) != 1 || hosts[0] != "www.example.com" {
		t.Fatalf("expected www.example.com as an extra asset host, got %v", hosts)
	}
}

func TestProbeWebIgnoresOffsiteRedirect(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Location", "https://evil.example/phish")
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusFound)
		_, _ = w.Write([]byte(`<html><title></title></html>`))
	}))
	defer srv.Close()
	host, portStr, _ := net.SplitHostPort(srv.Listener.Addr().String())
	port, _ := strconv.Atoi(portStr)
	info := probeWeb(context.Background(), newHTTPClient(3*time.Second), "http", host, port, "example.com")
	if info == nil {
		t.Fatal("expected web info")
	}
	if len(info.Redirects) != 0 {
		t.Fatalf("off-site redirect must not be followed: %+v", info.Redirects)
	}
	if info.StatusCode != http.StatusFound {
		t.Fatalf("should keep the 302, got %d", info.StatusCode)
	}
}

func mustURL(s string) *url.URL {
	u, _ := url.Parse(s)
	return u
}
