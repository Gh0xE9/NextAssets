// Package scanner is the built-in "nextassets" engine: TCP connect port
// discovery, service identification with read-only probes, HTTP/TLS
// metadata (title, headers, fingerprints, certificate, favicon hash),
// optional page screenshots and GeoIP enrichment.
//
// It only ever touches the hosts and ports the operator put in the task.
// It does not brute-force credentials, send exploit payloads or follow
// redirects to other hosts.
package scanner

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/utils"
)

// ScreenshotEnabled turns on headless-browser screenshots of web services.
var ScreenshotEnabled bool

// Sink receives results as they are found.
type Sink interface {
	Asset(a model.Asset) error
	Vuln(v model.Vuln) error
	Log(msg string) error
}

// Options tunes one host scan.
type Options struct {
	Ports       []int
	Threads     int           // concurrent connection attempts per host
	DialTimeout time.Duration // per connection attempt
	Tags        string
	Domain      string // optional vhost / domain the IP was resolved from
	Screenshot  bool
	DirScan     bool // passive built-in wordlist, rate limited
	Crawl       bool // same-origin crawler, bounded
}

func (o *Options) normalise() {
	if o.Threads <= 0 {
		o.Threads = 200
	}
	if o.Threads > 2000 {
		o.Threads = 2000
	}
	if o.DialTimeout <= 0 {
		o.DialTimeout = 1500 * time.Millisecond
	}
}

// HostResult summarises a host scan.
type HostResult struct {
	OpenPorts int
	Assets    int
	Vulns     int
}

// ScanHost scans one IP and reports every open port as an asset.
func ScanHost(ctx context.Context, sink Sink, ip string, opt Options) (HostResult, error) {
	opt.normalise()
	var res HostResult
	if net.ParseIP(ip) == nil {
		return res, fmt.Errorf("invalid IP: %s", ip)
	}
	if len(opt.Ports) == 0 {
		return res, fmt.Errorf("no ports specified")
	}

	open := discoverPorts(ctx, ip, opt.Ports, opt.Threads, opt.DialTimeout)
	if err := ctx.Err(); err != nil {
		return res, err
	}
	res.OpenPorts = len(open)
	_ = sink.Log(fmt.Sprintf("%s: %d/%d ports open %s", ip, len(open), len(opt.Ports), portsSummary(open)))
	if len(open) == 0 {
		return res, nil
	}

	geo, _ := utils.GetGeoInfo(ip)
	asn, _ := utils.GetASN(ip)
	// Identify services with bounded parallelism.
	type item struct {
		port int
		a    *model.Asset
		v    []model.Vuln
	}
	results := make([]item, len(open))
	sem := make(chan struct{}, 16)
	var wg sync.WaitGroup
	for i, p := range open {
		wg.Add(1)
		sem <- struct{}{}
		go func(i, p int) {
			defer wg.Done()
			defer func() { <-sem }()
			if ctx.Err() != nil {
				return
			}
			a, vs := describePort(ctx, ip, p, opt, geo, asn)
			results[i] = item{port: p, a: a, v: vs}
		}(i, p)
	}
	wg.Wait()

	for _, it := range results {
		if it.a == nil {
			continue
		}
		if err := sink.Asset(*it.a); err == nil {
			res.Assets++
		}
		for _, v := range it.v {
			if err := sink.Vuln(v); err == nil {
				res.Vulns++
			}
		}
	}
	return res, ctx.Err()
}

// discoverPorts does a TCP connect scan.
func discoverPorts(ctx context.Context, ip string, ports []int, threads int, timeout time.Duration) []int {
	var (
		mu   sync.Mutex
		open []int
		wg   sync.WaitGroup
		next atomic.Int64
	)
	workers := threads
	if workers > len(ports) {
		workers = len(ports)
	}
	d := net.Dialer{Timeout: timeout}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i := int(next.Add(1)) - 1
				if i >= len(ports) || ctx.Err() != nil {
					return
				}
				c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(ip, strconv.Itoa(ports[i])))
				if err != nil {
					continue
				}
				_ = c.Close()
				mu.Lock()
				open = append(open, ports[i])
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	sort.Ints(open)
	return open
}

func portsSummary(ports []int) string {
	if len(ports) == 0 {
		return ""
	}
	s := make([]string, 0, len(ports))
	for i, p := range ports {
		if i == 30 {
			s = append(s, "...")
			break
		}
		s = append(s, strconv.Itoa(p))
	}
	return "[" + strings.Join(s, ",") + "]"
}

// describePort builds the asset record for one open port.
func describePort(ctx context.Context, ip string, port int, opt Options, geo *utils.GeoInfo, asn string) (*model.Asset, []model.Vuln) {
	timeout := opt.DialTimeout * 2
	if timeout < 2*time.Second {
		timeout = 2 * time.Second
	}
	si := identify(ctx, ip, port, timeout)
	now := time.Now()

	ctxMap := map[string]any{
		"engine":        "nextassets",
		"port":          port,
		"ports":         []string{strconv.Itoa(port)},
		"service":       si.Service,
		"protocol":      []string{si.Protocol},
		"banner":        si.Banner,
		"product":       si.Product,
		"version":       si.Version,
		"tls":           si.TLS,
		"is_web":        false,
		"asn":           asn,
		"discovered_at": now.UTC().Format(time.RFC3339),
	}
	if si.Banner != "" {
		ctxMap["response"] = si.Banner
	}
	var comps []component
	if si.Product != "" {
		comps = append(comps, component{Name: si.Product, Version: si.Version})
	}

	var vulns []model.Vuln
	target := net.JoinHostPort(ip, strconv.Itoa(port))

	if si.Service == "http" || si.Service == "https" {
		scheme := si.Service
		hc := newHTTPClient(timeout)
		if w := probeWeb(ctx, hc, scheme, ip, port, opt.Domain); w != nil {
			ctxMap["is_web"] = true
			ctxMap["url"] = w.URL
			ctxMap["title"] = w.Title
			ctxMap["status_code"] = w.StatusCode
			ctxMap["server"] = w.Server
			ctxMap["headers"] = w.Headers
			ctxMap["location"] = w.Location
			ctxMap["info"] = w.RawHead + "\r\n" + w.BodyPrev
			ctxMap["response"] = w.RawHead
			ctxMap["jsinfo"] = w.JSFiles
			ctxMap["urlinfo"] = w.Links
			ctxMap["secret"] = w.Secrets
			ctxMap["icon_hash"] = w.FaviconMD5
			if w.Cert != nil {
				ctxMap["cert"] = w.Cert.JSON()
			}
			comps = append(comps, w.Components...)
			if len(w.Fingers) > 0 {
				ctxMap["finger"] = strings.Join(w.Fingers, ", ")
			}
			if opt.Screenshot {
				if shot, err := Screenshot(ctx, w.URL); err == nil && shot != "" {
					ctxMap["screenshot"] = shot
				}
			}
			if deep := RunWebDeep(ctx, newHTTPClient(timeout), scheme+"://"+target, opt.Domain, w.JSFiles, opt.DirScan, opt.Crawl); deep != nil {
				if len(deep.Dirs) > 0 {
					ctxMap["dirscan"] = deep.Dirs
				}
				if len(deep.Pages) > 0 {
					ctxMap["spider"] = deep.Pages
				}
				if len(deep.CORS) > 0 {
					ctxMap["cors"] = deep.CORS
				}
				if len(deep.SourceMaps) > 0 {
					ctxMap["sourcemaps"] = deep.SourceMaps
				}
				vulns = append(vulns, deepVulns(deep)...)
			}
			if w.DirListing {
				vulns = append(vulns, model.Vuln{
					Name:        "Directory listing exposed",
					Description: fmt.Sprintf("The web service on %s has directory browsing enabled (page title: %s). Disable autoindex / directory browsing.", w.URL, w.Title),
					Status:      1,
					Risk:        "低",
				})
			}
			if w.ESOpen {
				vulns = append(vulns, model.Vuln{
					Name:        "Elasticsearch unauthenticated access",
					Description: fmt.Sprintf("The Elasticsearch API on %s returns cluster information without authentication. Enable X-Pack security and restrict sources.", w.URL),
					Status:      1,
					Risk:        "高",
				})
			}
			if len(w.Secrets) > 0 {
				vulns = append(vulns, model.Vuln{
					Name:        "Possible credentials exposed in page content",
					Description: fmt.Sprintf("The home page of %s contains %d possible credentials (masked): %s", w.URL, len(w.Secrets), strings.Join(w.Secrets, "; ")),
					Status:      1,
					Risk:        "中",
				})
			}
		}
	}
	if si.Unauth && si.Service == "redis" {
		vulns = append(vulns, model.Vuln{
			Name:        "Redis unauthenticated access",
			Description: fmt.Sprintf("The Redis service on %s has no password (PING returns PONG without authentication). Configure requirepass / ACL and listen on internal addresses only.", target),
			Status:      1,
			Risk:        "高",
		})
	}
	if len(comps) > 0 {
		names := make([]string, 0, len(comps))
		for _, c := range comps {
			names = append(names, c.Name)
		}
		ctxMap["component"] = names
		ctxMap["components"] = comps
		if _, ok := ctxMap["finger"]; !ok {
			ctxMap["finger"] = strings.Join(names, ", ")
		}
	}
	for i := range vulns {
		vulns[i].Request = target
	}

	ctxJSON, _ := json.Marshal(ctxMap)
	a := &model.Asset{
		Domain:     opt.Domain,
		IP:         ip,
		Tags:       opt.Tags,
		Hash:       utils.GenerateHash(fmt.Sprintf("%s:%d", ip, port)),
		Context:    string(ctxJSON),
		Status:     1,
		CreateTime: now,
		UpdateTime: now,
	}
	if geo != nil {
		a.Country = geo.Country
		a.Province = geo.Province
		a.CountryEn = geo.CountryEn
		a.CountryIcon = geo.CountryIcon
		a.CountryCode = geo.CountryCode
	}
	if v4 := net.ParseIP(ip).To4(); v4 != nil {
		a.IPInt = uint64(v4[0])<<24 | uint64(v4[1])<<16 | uint64(v4[2])<<8 | uint64(v4[3])
	}
	return a, vulns
}

// ScanSingleWithSink keeps the original agent entry point: scan one target
// with the given port spec and return how many assets were reported.
func ScanSingleWithSink(sink Sink, ip, domain, ports, tags string) (int, error) {
	pl, err := ParsePorts(ports)
	if err != nil {
		return 0, err
	}
	r, err := ScanHost(context.Background(), sink, ip, Options{Ports: pl, Tags: tags, Domain: domain, Screenshot: ScreenshotEnabled})
	return r.Assets, err
}

func deepVulns(d *WebDeepResult) []model.Vuln {
	var out []model.Vuln
	for _, c := range d.CORS {
		if c.Misconfigured && c.Severity != "" {
			out = append(out, model.Vuln{
				Name:        "CORS misconfiguration",
				Description: fmt.Sprintf("%s returned Access-Control-Allow-Origin: %[3]s, Allow-Credentials: %[4]s for Origin %[2]q. %[5]s", c.URL, c.Origin, c.AllowOrigin, c.AllowCredentials, c.Reason),
				Status:      1,
				Risk:        c.Severity,
			})
			break
		}
	}
	if len(d.SourceMaps) > 0 {
		urls := make([]string, 0, len(d.SourceMaps))
		for _, m := range d.SourceMaps {
			urls = append(urls, m.URL)
		}
		out = append(out, model.Vuln{
			Name:        "JavaScript source maps publicly accessible",
			Description: fmt.Sprintf("Found %d accessible source maps: %s. Do not publish .map files in production, or restrict access to them.", len(urls), strings.Join(urls, ", ")),
			Status:      1,
			Risk:        "低",
		})
	}
	for _, h := range d.Dirs {
		if h.StatusCode != 200 {
			continue
		}
		for p, label := range SensitivePaths {
			if strings.HasSuffix(h.URL, "/"+p) {
				out = append(out, model.Vuln{
					Name:        "Sensitive path accessible: " + label,
					Description: fmt.Sprintf("%s returned 200 (length %d). Block external access to this path.", h.URL, h.Length),
					Status:      1,
					Risk:        "中",
				})
			}
		}
	}
	return out
}
