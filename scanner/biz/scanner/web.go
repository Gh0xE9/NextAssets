package scanner

import (
	"context"
	"crypto/md5"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

type webInfo struct {
	URL        string
	StartURL   string
	FinalURL   string
	StatusCode int
	Title      string
	Server     string
	Headers    map[string]string
	RawHead    string
	BodyPrev   string
	Location   string
	Redirects  []redirectHop
	Components []component
	Fingers    []string
	JSFiles    []string
	Links      []string
	Secrets    []string
	FaviconMD5 string
	Cert       *certInfo
	DirListing bool
	ESOpen     bool
}

type component struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Icon    string `json:"icon"`
}

type certInfo struct {
	Subject            string   `json:"subject"`
	Issuer             string   `json:"issuer"`
	NotBefore          string   `json:"not_before"`
	NotAfter           string   `json:"not_after"`
	DNSNames           []string `json:"dns_names"`
	SignatureAlgorithm string   `json:"signature_algorithm"`
	SelfSigned         bool     `json:"self_signed"`
}

const maxBody = 256 << 10

var (
	titleRe  = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	scriptRe = regexp.MustCompile(`(?i)<script[^>]+src\s*=\s*["']([^"']+)["']`)
	hrefRe   = regexp.MustCompile(`(?i)<a[^>]+href\s*=\s*["']([^"'#]+)["']`)
	verRe    = regexp.MustCompile(`([\d]+(?:\.[\d]+){0,3})`)
)

var secretRules = []struct {
	name string
	re   *regexp.Regexp
}{
	{"AWS Access Key", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"Private Key", regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |DSA )?PRIVATE KEY-----`)},
	{"JWT", regexp.MustCompile(`\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]{10,}\b`)},
	{"Google API Key", regexp.MustCompile(`\bAIza[0-9A-Za-z_-]{35}\b`)},
	{"Slack Token", regexp.MustCompile(`\bxox[abprs]-[0-9A-Za-z-]{10,}\b`)},
	{"GitHub Token", regexp.MustCompile(`\bgh[pousr]_[0-9A-Za-z]{36}\b`)},
}

type fpRule struct {
	name   string
	header string
	hre    *regexp.Regexp
	body   *regexp.Regexp
	title  *regexp.Regexp
	verRe  *regexp.Regexp
}

var fpRules = []fpRule{
	{name: "Nginx", header: "Server", hre: regexp.MustCompile(`(?i)nginx`), verRe: regexp.MustCompile(`(?i)nginx/([\d.]+)`)},
	{name: "OpenResty", header: "Server", hre: regexp.MustCompile(`(?i)openresty`), verRe: regexp.MustCompile(`(?i)openresty/([\d.]+)`)},
	{name: "Apache HTTP Server", header: "Server", hre: regexp.MustCompile(`(?i)^apache`), verRe: regexp.MustCompile(`(?i)apache/([\d.]+)`)},
	{name: "Microsoft IIS", header: "Server", hre: regexp.MustCompile(`(?i)microsoft-iis`), verRe: regexp.MustCompile(`(?i)iis/([\d.]+)`)},
	{name: "Caddy", header: "Server", hre: regexp.MustCompile(`(?i)caddy`)},
	{name: "Python http.server", header: "Server", hre: regexp.MustCompile(`(?i)SimpleHTTP|BaseHTTP`), verRe: regexp.MustCompile(`(?i)Python/([\d.]+)`)},
	{name: "Gunicorn", header: "Server", hre: regexp.MustCompile(`(?i)gunicorn`), verRe: regexp.MustCompile(`(?i)gunicorn/([\d.]+)`)},
	{name: "Uvicorn", header: "Server", hre: regexp.MustCompile(`(?i)uvicorn`)},
	{name: "Jetty", header: "Server", hre: regexp.MustCompile(`(?i)jetty`), verRe: regexp.MustCompile(`(?i)jetty\(([\d.]+)`)},
	{name: "Express", header: "X-Powered-By", hre: regexp.MustCompile(`(?i)express`)},
	{name: "PHP", header: "X-Powered-By", hre: regexp.MustCompile(`(?i)php`), verRe: regexp.MustCompile(`(?i)php/([\d.]+)`)},
	{name: "ASP.NET", header: "X-Powered-By", hre: regexp.MustCompile(`(?i)asp\.net`)},
	{name: "Apache Tomcat", body: regexp.MustCompile(`(?i)Apache Tomcat`), verRe: regexp.MustCompile(`(?i)Apache Tomcat/([\d.]+)`)},
	{name: "Spring Boot", body: regexp.MustCompile(`Whitelabel Error Page`)},
	{name: "Swagger UI", body: regexp.MustCompile(`(?i)swagger-ui`)},
	{name: "Jenkins", header: "X-Jenkins", hre: regexp.MustCompile(`.`)},
	{name: "Grafana", title: regexp.MustCompile(`(?i)^grafana`)},
	{name: "Kibana", body: regexp.MustCompile(`(?i)kbn-name|kibana`)},
	{name: "GitLab", body: regexp.MustCompile(`(?i)gitlab`), title: regexp.MustCompile(`(?i)gitlab`)},
	{name: "Gitea", body: regexp.MustCompile(`(?i)powered by gitea|gitea\.`)},
	{name: "WordPress", body: regexp.MustCompile(`(?i)wp-content|wp-includes`)},
	{name: "phpMyAdmin", title: regexp.MustCompile(`(?i)phpmyadmin`)},
	{name: "Elasticsearch", body: regexp.MustCompile(`"cluster_name"\s*:`)},
	{name: "Prometheus", title: regexp.MustCompile(`(?i)prometheus`)},
	{name: "MinIO", header: "Server", hre: regexp.MustCompile(`(?i)minio`)},
	{name: "Harbor", title: regexp.MustCompile(`(?i)^harbor`)},
	{name: "Nacos", title: regexp.MustCompile(`(?i)nacos`)},
	{name: "RabbitMQ Management", title: regexp.MustCompile(`(?i)rabbitmq management`)},
	{name: "Vue.js", body: regexp.MustCompile(`(?i)<div id="app"|vue(\.min)?\.js`)},
	{name: "React", body: regexp.MustCompile(`(?i)<div id="root"|react(-dom)?(\.production)?(\.min)?\.js`)},
	{name: "jQuery", body: regexp.MustCompile(`(?i)jquery[.-]?([\d.]*)(\.min)?\.js`), verRe: regexp.MustCompile(`(?i)jquery[.-]([\d.]+\d)(?:\.min)?\.js`)},
	{name: "Bootstrap", body: regexp.MustCompile(`(?i)bootstrap(\.min)?\.(css|js)`)},
	{name: "Cloudflare", header: "Server", hre: regexp.MustCompile(`(?i)cloudflare`)},
}

func newHTTPClient(timeout time.Duration) *http.Client {
	tr := &http.Transport{
		TLSClientConfig:       &tls.Config{InsecureSkipVerify: true}, //nolint:gosec // asset discovery must accept self-signed certs
		DialContext:           (&net.Dialer{Timeout: timeout}).DialContext,
		TLSHandshakeTimeout:   timeout,
		ResponseHeaderTimeout: timeout * 2,
		DisableKeepAlives:     true,
		Proxy:                 nil,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout * 3,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func withSNI(client *http.Client, vhost string) *http.Client {
	name := vhost
	if h, _, err := net.SplitHostPort(vhost); err == nil {
		name = h
	}
	tr, ok := client.Transport.(*http.Transport)
	if !ok || name == "" || net.ParseIP(name) != nil {
		return client
	}
	t2 := tr.Clone()
	if t2.TLSClientConfig != nil {
		t2.TLSClientConfig = t2.TLSClientConfig.Clone()
	} else {
		t2.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec
	}
	t2.TLSClientConfig.ServerName = name
	c2 := *client
	c2.Transport = t2
	return &c2
}

func displayURL(scheme, host string, port int, vhost string) string {
	if vhost != "" {
		u := scheme + "://" + vhost
		if !(scheme == "http" && port == 80) && !(scheme == "https" && port == 443) {
			u += ":" + strconv.Itoa(port)
		}
		return u
	}
	return scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port))
}

func clientDialing(base *http.Client, ip string) *http.Client {
	if base == nil || net.ParseIP(ip) == nil {
		return base
	}
	tr, ok := base.Transport.(*http.Transport)
	if !ok {
		return base
	}
	t2 := tr.Clone()
	orig := t2.DialContext
	if orig == nil {
		d := &net.Dialer{}
		orig = d.DialContext
	}
	t2.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		_, port, err := net.SplitHostPort(addr)
		if err != nil {
			return orig(ctx, network, addr)
		}
		return orig(ctx, network, net.JoinHostPort(ip, port))
	}
	c2 := *base
	c2.Transport = t2
	return &c2
}

func probeWeb(ctx context.Context, client *http.Client, scheme, host string, port int, vhost string) *webInfo {
	start := displayURL(scheme, host, port, vhost)
	startReq := scheme + "://" + net.JoinHostPort(host, strconv.Itoa(port)) + "/"
	originHost := vhost
	if originHost == "" {
		originHost = host
	}
	current, err := url.Parse(startReq)
	if err != nil {
		return nil
	}
	reqHost := vhost
	useClient := client
	if vhost != "" && scheme == "https" {
		useClient = withSNI(client, vhost)
	}
	if stay := stayOnDialIP(host, originHost, originHost); stay || net.ParseIP(host) != nil {
		useClient = clientDialing(useClient, host)
	}

	var (
		resp      *http.Response
		body      []byte
		redirects []redirectHop
	)
	for hop := 0; hop <= maxWebRedirects; hop++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, current.String(), nil)
		if err != nil {
			if resp != nil {
				resp.Body.Close()
			}
			return nil
		}
		if reqHost != "" {
			req.Host = reqHost
		}
		req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; NextAssets/1.0)")
		req.Header.Set("Accept", "text/html,application/json;q=0.9,*/*;q=0.8")
		next, err := useClient.Do(req)
		if resp != nil {
			resp.Body.Close()
		}
		if err != nil {
			return nil
		}
		resp = next
		loc := resp.Header.Get("Location")
		if isRedirectStatus(resp.StatusCode) && loc != "" && hop < maxWebRedirects {
			nextURL, rerr := resolveRedirect(resp.Request.URL, loc)
			fromHost := hostsOfURL(current)
			if rerr == nil && nextURL != nil && canFollowRedirect(fromHost, nextURL.Host, originHost) {
				if stayOnDialIP(fromHost, nextURL.Host, originHost) {
					applyStayPort(nextURL, current)
				}
				redirects = append(redirects, redirectHop{Status: resp.StatusCode, From: current.String(), To: nextURL.String()})
				io.Copy(io.Discard, io.LimitReader(resp.Body, 4<<10))
				current = nextURL
				reqHost = normalizeHost(nextURL.Host)
				if nextURL.Scheme == "https" {
					useClient = withSNI(client, reqHost)
				} else {
					useClient = client
				}
				if stayOnDialIP(fromHost, nextURL.Host, originHost) {
					useClient = clientDialing(useClient, host)
				}
				continue
			}
		}
		body, _ = io.ReadAll(io.LimitReader(resp.Body, maxBody))
		break
	}
	if resp == nil {
		return nil
	}
	defer resp.Body.Close()

	final := current.String()
	if resp.Request != nil && resp.Request.URL != nil {
		final = resp.Request.URL.String()
	}
	w := &webInfo{
		URL:        start,
		StartURL:   start,
		FinalURL:   final,
		StatusCode: resp.StatusCode,
		Server:     resp.Header.Get("Server"),
		Location:   resp.Header.Get("Location"),
		Redirects:  redirects,
		Headers:    map[string]string{},
	}
	if len(redirects) > 0 {
		w.URL = final
		w.Location = redirects[len(redirects)-1].To
	}

	var head strings.Builder
	fmt.Fprintf(&head, "%s %s\r\n", resp.Proto, resp.Status)
	keys := make([]string, 0, len(resp.Header))
	for k := range resp.Header {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		v := strings.Join(resp.Header.Values(k), ", ")
		if strings.EqualFold(k, "Set-Cookie") {
			v = maskCookie(v)
		}
		w.Headers[k] = v
		fmt.Fprintf(&head, "%s: %s\r\n", k, v)
	}
	w.RawHead = head.String()

	text := string(body)
	if m := titleRe.FindStringSubmatch(text); m != nil {
		w.Title = strings.TrimSpace(html.UnescapeString(collapseSpace(m[1])))
		if len(w.Title) > 200 {
			w.Title = w.Title[:200]
		}
	}
	preview := text
	if len(preview) > 4096 {
		preview = preview[:4096]
	}
	w.BodyPrev = preview
	w.DirListing = strings.Contains(w.Title, "Index of /") || strings.Contains(w.Title, "Directory listing for")
	w.ESOpen = resp.StatusCode == 200 && strings.Contains(text, `"cluster_name"`) && strings.Contains(text, `"tagline"`)

	w.Components, w.Fingers = fingerprint(resp.Header, text, w.Title, w.FaviconMD5)
	pageBase := w.FinalURL
	if pageBase == "" {
		pageBase = w.URL
	}
	w.JSFiles = extractURLs(scriptRe, text, pageBase, 50)
	w.Links = extractURLs(hrefRe, text, pageBase, 50)
	w.Secrets = findSecrets(text)

	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		w.Cert = toCertInfo(resp.TLS.PeerCertificates[0])
	}
	favHost := reqHost
	if favHost == "" {
		favHost = vhost
	}
	w.FaviconMD5 = faviconHash(ctx, useClient, pageBase, favHost)
	return w
}

func fingerprint(h http.Header, body, title, icon string) ([]component, []string) {
	var comps []component
	seen := map[string]bool{}
	add := func(c component) {
		if c.Name == "" || seen[c.Name] {
			return
		}
		seen[c.Name] = true
		comps = append(comps, c)
	}
	if !FingerprintReplacing() {
		for _, r := range fpRules {
			hit := false
			src := ""
			if r.header != "" {
				if v := h.Get(r.header); v != "" && r.hre.MatchString(v) {
					hit, src = true, v
				}
			}
			if !hit && r.body != nil && r.body.MatchString(body) {
				hit, src = true, body
			}
			if !hit && r.title != nil && r.title.MatchString(title) {
				hit, src = true, title
			}
			if !hit {
				continue
			}
			ver := ""
			if r.verRe != nil {
				if m := r.verRe.FindStringSubmatch(src); len(m) > 1 {
					ver = m[1]
				}
			} else if r.header == "Server" {
				if m := verRe.FindStringSubmatch(src); len(m) > 1 && strings.Contains(src, "/") {
					ver = m[1]
				}
			}
			add(component{Name: r.name, Version: ver})
		}
	}
	for _, c := range customFingerprints() {
		if hit, ok := c.match(h, body, title, icon); ok {
			add(hit)
		}
	}
	names := make([]string, 0, len(comps))
	for _, c := range comps {
		if c.Version != "" {
			names = append(names, c.Name+" "+c.Version)
		} else {
			names = append(names, c.Name)
		}
	}
	return comps, names
}

// customFingerprints snapshots the installed custom rules.
func customFingerprints() []*compiledFP {
	fpMu.RLock()
	defer fpMu.RUnlock()
	out := make([]*compiledFP, len(customFP))
	copy(out, customFP)
	return out
}

func extractURLs(re *regexp.Regexp, body, base string, limit int) []string {
	b, err := url.Parse(base + "/")
	if err != nil {
		return nil
	}
	seen := map[string]bool{}
	var out []string
	for _, m := range re.FindAllStringSubmatch(body, -1) {
		raw := strings.TrimSpace(html.UnescapeString(m[1]))
		if raw == "" || strings.HasPrefix(raw, "javascript:") || strings.HasPrefix(raw, "mailto:") || strings.HasPrefix(raw, "data:") {
			continue
		}
		u, err := b.Parse(raw)
		if err != nil {
			continue
		}
		s := u.String()
		if seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
		if len(out) >= limit {
			break
		}
	}
	return out
}

func findSecrets(body string) []string {
	var out []string
	for _, r := range secretRules {
		for _, m := range r.re.FindAllString(body, 5) {
			out = append(out, fmt.Sprintf("%s: %s", r.name, MaskSecret(m)))
		}
	}
	return out
}

func MaskSecret(s string) string {
	if len(s) <= 8 {
		return strings.Repeat("*", len(s))
	}
	return s[:4] + strings.Repeat("*", 6) + s[len(s)-2:]
}

func maskCookie(v string) string {
	parts := strings.Split(v, ", ")
	for i, p := range parts {
		if name, _, ok := strings.Cut(p, "="); ok {
			rest := ""
			if j := strings.Index(p, ";"); j >= 0 {
				rest = p[j:]
			}
			parts[i] = name + "=***" + rest
		}
	}
	return strings.Join(parts, ", ")
}

func toCertInfo(c *x509.Certificate) *certInfo {
	return &certInfo{
		Subject:            c.Subject.String(),
		Issuer:             c.Issuer.String(),
		NotBefore:          c.NotBefore.UTC().Format("2006-01-02 15:04:05"),
		NotAfter:           c.NotAfter.UTC().Format("2006-01-02 15:04:05"),
		DNSNames:           c.DNSNames,
		SignatureAlgorithm: c.SignatureAlgorithm.String(),
		SelfSigned:         c.Subject.String() == c.Issuer.String(),
	}
}

func (c *certInfo) JSON() string {
	if c == nil {
		return ""
	}
	b, _ := json.Marshal(c)
	return string(b)
}

func faviconHash(ctx context.Context, client *http.Client, base, vhost string) string {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/favicon.ico", nil)
	if err != nil {
		return ""
	}
	if vhost != "" {
		req.Host = vhost
	}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return ""
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 512<<10))
	if len(b) == 0 {
		return ""
	}
	sum := md5.Sum(b)
	return hex.EncodeToString(sum[:])
}

func collapseSpace(s string) string {
	return strings.Join(strings.Fields(s), " ")
}
