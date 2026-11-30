package scanner

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRunWebDeep(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if o := r.Header.Get("Origin"); o != "" {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Access-Control-Allow-Credentials", "true")
		}
		switch r.URL.Path {
		case "/":
			fmt.Fprint(w, `<html><title>Home</title><a href="/a">a</a><a href="http://other.invalid/">x</a><script src="/app.js"></script></html>`)
		case "/a":
			fmt.Fprint(w, `<html><title>A</title></html>`)
		case "/robots.txt":
			fmt.Fprint(w, "User-agent: *")
		case "/app.js":
			fmt.Fprint(w, "x()\n//# sourceMappingURL=app.js.map\n")
		case "/app.js.map":
			fmt.Fprint(w, `{"version":3,"sources":["src/a.ts","src/b.ts"],"mappings":""}`)
		default:
			http.NotFound(w, r)
		}
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	start := time.Now()
	res := RunWebDeep(context.Background(), newHTTPClient(2*time.Second), srv.URL, "", []string{srv.URL + "/app.js"}, true, true)
	if res == nil {
		t.Fatal("nil result")
	}
	if len(res.Pages) != 2 {
		t.Fatalf("pages = %d, want 2 (same-origin only): %+v", len(res.Pages), res.Pages)
	}
	if len(res.Dirs) != 1 || res.Dirs[0].StatusCode != 200 {
		t.Fatalf("dirs = %+v", res.Dirs)
	}
	if len(res.CORS) != 2 || !res.CORS[0].Misconfigured || res.CORS[0].Severity != "中" {
		t.Fatalf("cors = %+v", res.CORS)
	}
	if len(res.SourceMaps) != 1 || res.SourceMaps[0].SourceCount != 2 || res.SourceMaps[0].Via != "comment" {
		t.Fatalf("sourcemaps = %+v", res.SourceMaps)
	}
	// rate limit: every request waits >= deepMinInterval
	n := 2 + 1 + len(DirWordlist) + 2 + 2 // cors + baseline + words + crawl + js/map
	if min := time.Duration(n-1) * deepMinInterval; time.Since(start) < min*8/10 {
		t.Fatalf("finished in %s, rate limit not applied (expected >= %s)", time.Since(start), min)
	}
}
