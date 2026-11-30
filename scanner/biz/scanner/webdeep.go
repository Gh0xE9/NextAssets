package scanner

// Passive web checks that run after the "/" probe of a confirmed web service:
//
//   - directory scan: a small built-in list of common, well-known paths,
//     rate-limited, GET only, status/length/title recorded (no bodies kept)
//   - crawler: same-origin links only, bounded depth and page count
//   - CORS: one GET per Origin, only the response headers are inspected
//   - source maps: JS files are checked for a SourceMap header or a
//     sourceMappingURL comment; a found map is only listed (file count and
//     the first source names), never reconstructed
//
// Nothing here sends payloads, guesses credentials or leaves the
// scheme://host:port that the operator put in the task.

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

// WebDeepResult is stored in the asset context under the keys below and
// split into its own table by the platform.
type WebDeepResult struct {
	Dirs       []DirHit       `json:"dirscan,omitempty"`
	Pages      []SpiderPage   `json:"spider,omitempty"`
	CORS       []CORSCheck    `json:"cors,omitempty"`
	SourceMaps []SourceMapHit `json:"sourcemaps,omitempty"`
}

type DirHit struct {
	URL         string `json:"url"`
	StatusCode  int    `json:"status_code"`
	Length      int    `json:"response_length"`
	Title       string `json:"title,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Location    string `json:"location,omitempty"`
}

type SpiderPage struct {
	URL         string `json:"url"`
	StatusCode  int    `json:"status_code"`
	Length      int    `json:"response_length"`
	Title       string `json:"title,omitempty"`
	ContentType string `json:"content_type,omitempty"`
	Depth       int    `json:"depth"`
	From        string `json:"from,omitempty"`
}

type CORSCheck struct {
	URL              string `json:"url"`
	Origin           string `json:"origin"`
	AllowOrigin      string `json:"access_control_allow_origin"`
	AllowMethods     string `json:"access_control_allow_methods"`
	AllowHeaders     string `json:"access_control_allow_headers"`
	AllowCredentials string `json:"access_control_allow_credentials"`
	Misconfigured    bool   `json:"is_vulnerable"`
	Reason           string `json:"vulnerability_reason,omitempty"`
	Severity         string `json:"severity,omitempty"`
}

type SourceMapHit struct {
	URL         string   `json:"url"`
	SourceJSURL string   `json:"source_js_url"`
	Via         string   `json:"via"` // header | comment | suffix
	Length      int      `json:"response_length"`
	SourceCount int      `json:"source_count"`
	Sources     []string `json:"sources,omitempty"`
}

// DirWordlist is intentionally short: common, public, well-known paths.
var DirWordlist = []string{
	"robots.txt", "sitemap.xml", "humans.txt", ".well-known/security.txt",
	"favicon.ico", "crossdomain.xml",
	"admin/", "login", "login.html", "manager/html", "console/",
	"api/", "api/v1/", "swagger-ui.html", "swagger-ui/", "v2/api-docs", "v3/api-docs", "openapi.json", "swagger.json",
	"actuator", "actuator/health", "metrics", "health", "status", "server-status", "server-info",
	"static/", "assets/", "js/", "css/", "images/", "upload/", "uploads/", "files/", "backup/", "docs/", "test/",
	".git/HEAD", ".svn/entries", ".DS_Store", ".env", "config.json", "web.config", "phpinfo.php",
	"index.php", "index.jsp", "WEB-INF/web.xml",
}

const (
	deepUA          = "Mozilla/5.0 (compatible; NextAssets/1.0; +passive-check)"
	deepMaxPages    = 30
	deepMaxDepth    = 2
	deepMaxJS       = 15
	deepMinInterval = 150 * time.Millisecond // <= ~6.6 req/s per web service
	deepBodyLimit   = 512 << 10
)

var (
	srcMapCommentRe = regexp.MustCompile(`(?m)//[#@]\s*sourceMappingURL\s*=\s*(\S+)\s*$`)
	linkSrcRe       = regexp.MustCompile(`(?i)(?:href|src)\s*=\s*["']([^"'#]+)["']`)
)

type limiter struct {
	last time.Time
	min  time.Duration
}

func (l *limiter) wait(ctx context.Context) error {
	d := time.Until(l.last.Add(l.min))
	if d > 0 {
		t := time.NewTimer(d)
		defer t.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-t.C:
		}
	}
	l.last = time.Now()
	return nil
}

type deepFetch struct {
	status int
	length int
	ctype  string
	loc    string
	header http.Header
	body   []byte
}

type deepRunner struct {
	ctx   context.Context
	hc    *http.Client
	base  *url.URL
	vhost string
	lim   limiter
	reqs  int
}

const deepMaxRequests = 160

func (r *deepRunner) get(raw string, hdr map[string]string, keepBody bool) (*deepFetch, error) {
	if r.reqs >= deepMaxRequests {
		return nil, fmt.Errorf("request budget reached")
	}
	if err := r.lim.wait(r.ctx); err != nil {
		return nil, err
	}
	r.reqs++
	req, err := http.NewRequestWithContext(r.ctx, http.MethodGet, raw, nil)
	if err != nil {
		return nil, err
	}
	if r.vhost != "" {
		req.Host = r.vhost
	}
	req.Header.Set("User-Agent", deepUA)
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	resp, err := r.hc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	f := &deepFetch{status: resp.StatusCode, ctype: resp.Header.Get("Content-Type"), loc: resp.Header.Get("Location"), header: resp.Header}
	if keepBody {
		f.body, _ = io.ReadAll(io.LimitReader(resp.Body, deepBodyLimit))
		f.length = len(f.body)
	} else {
		n, _ := io.Copy(io.Discard, io.LimitReader(resp.Body, deepBodyLimit))
		f.length = int(n)
	}
	if resp.ContentLength > 0 && int(resp.ContentLength) > f.length {
		f.length = int(resp.ContentLength)
	}
	return f, nil
}

func (r *deepRunner) sameOrigin(u *url.URL) bool {
	return u.Scheme == r.base.Scheme && strings.EqualFold(u.Host, r.base.Host)
}

func pageTitle(b []byte) string {
	if m := titleRe.FindSubmatch(b); m != nil {
		t := strings.TrimSpace(collapseSpace(string(m[1])))
		if len(t) > 200 {
			t = t[:200]
		}
		return t
	}
	return ""
}

// RunWebDeep runs the passive checks against base ("scheme://host:port").
// jsSeed are script URLs already seen on "/". dirScan/crawl gate the two
// request-heavy checks; CORS and source map detection always run.
func RunWebDeep(ctx context.Context, hc *http.Client, base, vhost string, jsSeed []string, dirScan, crawl bool) *WebDeepResult {
	bu, err := url.Parse(base)
	if err != nil {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	r := &deepRunner{ctx: ctx, hc: hc, base: bu, vhost: vhost, lim: limiter{min: deepMinInterval}}
	res := &WebDeepResult{}

	res.CORS = r.cors()

	js := map[string]bool{}
	var jsList []string
	addJS := func(s string) {
		if len(jsList) >= deepMaxJS || js[s] {
			return
		}
		if u, err := url.Parse(s); err == nil && r.sameOrigin(u) {
			js[s] = true
			jsList = append(jsList, s)
		}
	}
	for _, s := range jsSeed {
		addJS(s)
	}
	if crawl {
		res.Pages = r.crawl(addJS)
	}
	if dirScan {
		res.Dirs = r.dirScan()
	}
	res.SourceMaps = r.sourceMaps(jsList)
	if len(res.Dirs) == 0 && len(res.Pages) == 0 && len(res.CORS) == 0 && len(res.SourceMaps) == 0 {
		return nil
	}
	return res
}

func (r *deepRunner) root() string { return strings.TrimRight(r.base.String(), "/") }

// cors sends two GETs to "/" with a foreign Origin and with "null" and
// classifies the CORS response headers.
func (r *deepRunner) cors() []CORSCheck {
	target := r.root() + "/"
	var out []CORSCheck
	for _, origin := range []string{"https://nextassets-cors-check.invalid", "null"} {
		f, err := r.get(target, map[string]string{"Origin": origin}, false)
		if err != nil {
			continue
		}
		c := CORSCheck{
			URL:              target,
			Origin:           origin,
			AllowOrigin:      f.header.Get("Access-Control-Allow-Origin"),
			AllowMethods:     f.header.Get("Access-Control-Allow-Methods"),
			AllowHeaders:     f.header.Get("Access-Control-Allow-Headers"),
			AllowCredentials: f.header.Get("Access-Control-Allow-Credentials"),
		}
		creds := strings.EqualFold(strings.TrimSpace(c.AllowCredentials), "true")
		switch {
		case c.AllowOrigin == "":
			// no CORS for this origin: nothing to record beyond the check
		case c.AllowOrigin == "null" && origin == "null" && creds:
			c.Misconfigured, c.Severity = true, "中"
			c.Reason = "The server accepts Origin: null with credentials allowed; sandboxed iframes or local file pages can read signed-in users' responses."
		case c.AllowOrigin == origin && creds:
			c.Misconfigured, c.Severity = true, "中"
			c.Reason = "The server reflects any Origin with credentials allowed (Access-Control-Allow-Credentials: true); third-party pages can read signed-in users' responses."
		case c.AllowOrigin == origin:
			c.Misconfigured, c.Severity = true, "低"
			c.Reason = "The server reflects any Origin (credentials not allowed); non-public APIs should use an allowlist."
		case c.AllowOrigin == "*" && creds:
			c.Misconfigured, c.Severity = true, "低"
			c.Reason = "Allow-Origin is * while credentials are allowed, which is inconsistent (browsers reject it); use an explicit allowlist."
		case c.AllowOrigin == "*":
			c.Reason = "Allow-Origin is *, so any site can read anonymous responses; suitable only for public resources."
		}
		out = append(out, c)
	}
	return out
}

func (r *deepRunner) dirScan() []DirHit {
	root := r.root()
	// soft-404 baseline: a random path that should not exist
	base404, _ := r.get(root+"/nextassets-404-check-"+fmt.Sprint(time.Now().UnixNano()%1e9), nil, false)
	var out []DirHit
	for _, p := range DirWordlist {
		if r.ctx.Err() != nil {
			break
		}
		f, err := r.get(root+"/"+p, nil, true)
		if err != nil {
			continue
		}
		if f.status == 404 || f.status >= 500 || f.status == 400 || f.status == 405 {
			continue
		}
		if base404 != nil && f.status == base404.status && base404.status != 404 && absDiff(f.length, base404.length) < 32 {
			continue // catch-all page
		}
		h := DirHit{URL: root + "/" + p, StatusCode: f.status, Length: f.length, ContentType: f.ctype, Location: f.loc}
		if strings.Contains(strings.ToLower(f.ctype), "html") {
			h.Title = pageTitle(f.body)
		}
		out = append(out, h)
	}
	return out
}

func absDiff(a, b int) int {
	if a > b {
		return a - b
	}
	return b - a
}

func (r *deepRunner) crawl(addJS func(string)) []SpiderPage {
	type item struct {
		u     string
		depth int
		from  string
	}
	start := r.root() + "/"
	seen := map[string]bool{start: true}
	queue := []item{{u: start}}
	var out []SpiderPage
	for len(queue) > 0 && len(out) < deepMaxPages && r.ctx.Err() == nil {
		it := queue[0]
		queue = queue[1:]
		f, err := r.get(it.u, nil, true)
		if err != nil {
			continue
		}
		p := SpiderPage{URL: it.u, StatusCode: f.status, Length: f.length, ContentType: f.ctype, Depth: it.depth, From: it.from}
		isHTML := strings.Contains(strings.ToLower(f.ctype), "html")
		if isHTML {
			p.Title = pageTitle(f.body)
		}
		out = append(out, p)
		if f.status >= 300 && f.status < 400 && f.loc != "" {
			if nu, err := url.Parse(it.u); err == nil {
				if lu, err := nu.Parse(f.loc); err == nil && r.sameOrigin(lu) && !seen[lu.String()] && it.depth < deepMaxDepth {
					seen[lu.String()] = true
					queue = append(queue, item{u: lu.String(), depth: it.depth + 1, from: it.u})
				}
			}
			continue
		}
		if !isHTML {
			continue
		}
		pu, _ := url.Parse(it.u)
		for _, m := range linkSrcRe.FindAllSubmatch(f.body, -1) {
			raw := strings.TrimSpace(string(m[1]))
			if raw == "" || strings.HasPrefix(raw, "javascript:") || strings.HasPrefix(raw, "mailto:") || strings.HasPrefix(raw, "data:") {
				continue
			}
			lu, err := pu.Parse(raw)
			if err != nil || !r.sameOrigin(lu) {
				continue
			}
			lu.Fragment = ""
			s := lu.String()
			if strings.HasSuffix(strings.ToLower(lu.Path), ".js") {
				addJS(s)
				continue
			}
			if seen[s] || it.depth >= deepMaxDepth || isStaticAsset(lu.Path) {
				continue
			}
			seen[s] = true
			queue = append(queue, item{u: s, depth: it.depth + 1, from: it.u})
		}
	}
	return out
}

var sourcesArrRe = regexp.MustCompile(`"sources"\s*:\s*\[([^\]]*)\]`)

func partialSources(b []byte) []string {
	m := sourcesArrRe.FindSubmatch(b)
	if m == nil {
		return nil
	}
	var out []string
	_ = json.Unmarshal(append(append([]byte("["), m[1]...), ']'), &out)
	return out
}

// SensitivePaths are wordlist entries whose plain accessibility is a finding.
var SensitivePaths = map[string]string{
	".git/HEAD": "Git repository metadata", ".svn/entries": "SVN metadata", ".DS_Store": "macOS directory index file",
	".env": "Environment file", "WEB-INF/web.xml": "Java web deployment descriptor", "phpinfo.php": "phpinfo page",
	"server-status": "Apache server-status", "actuator": "Spring Boot Actuator endpoint list",
}

func isStaticAsset(p string) bool {
	p = strings.ToLower(p)
	for _, ext := range []string{".css", ".png", ".jpg", ".jpeg", ".gif", ".svg", ".ico", ".woff", ".woff2", ".ttf", ".eot", ".mp4", ".mp3", ".zip", ".gz", ".pdf", ".map"} {
		if strings.HasSuffix(p, ext) {
			return true
		}
	}
	return false
}

func (r *deepRunner) sourceMaps(jsList []string) []SourceMapHit {
	var out []SourceMapHit
	seen := map[string]bool{}
	for _, js := range jsList {
		if r.ctx.Err() != nil {
			break
		}
		f, err := r.get(js, nil, true)
		if err != nil || f.status != 200 {
			continue
		}
		ju, _ := url.Parse(js)
		var cands []struct{ u, via string }
		if h := f.header.Get("SourceMap"); h != "" {
			cands = append(cands, struct{ u, via string }{h, "header"})
		} else if h := f.header.Get("X-SourceMap"); h != "" {
			cands = append(cands, struct{ u, via string }{h, "header"})
		}
		tail := f.body
		if len(tail) > 4096 {
			tail = tail[len(tail)-4096:]
		}
		if m := srcMapCommentRe.FindSubmatch(tail); m != nil && !strings.HasPrefix(string(m[1]), "data:") {
			cands = append(cands, struct{ u, via string }{string(m[1]), "comment"})
		}
		if len(cands) == 0 {
			cands = append(cands, struct{ u, via string }{ju.Path[strings.LastIndex(ju.Path, "/")+1:] + ".map", "suffix"})
		}
		for _, c := range cands {
			mu, err := ju.Parse(c.u)
			if err != nil || !r.sameOrigin(mu) || seen[mu.String()] {
				continue
			}
			seen[mu.String()] = true
			mf, err := r.get(mu.String(), nil, true)
			if err != nil || mf.status != 200 {
				continue
			}
			var sm struct {
				Version int      `json:"version"`
				Sources []string `json:"sources"`
			}
			if json.Unmarshal(mf.body, &sm) != nil {
				// large maps are truncated at deepBodyLimit; "sources" comes first
				sm.Sources = partialSources(mf.body)
			}
			if len(sm.Sources) == 0 {
				continue
			}
			hit := SourceMapHit{URL: mu.String(), SourceJSURL: js, Via: c.via, Length: mf.length, SourceCount: len(sm.Sources)}
			for i, s := range sm.Sources {
				if i == 20 {
					break
				}
				hit.Sources = append(hit.Sources, s)
			}
			out = append(out, hit)
			break
		}
	}
	return out
}
