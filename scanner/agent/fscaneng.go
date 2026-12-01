package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/utils"

	fscan "github.com/shadow1ng/fscan/pkg/fscan"
)

func (a *Agent) runFscanEngine(ctx context.Context, t *Task, cancelCh chan struct{},
	targets []struct {
		ip     string
		domain string
	}, total int, cfg engineRunConfig) (string, error) {

	fcfg, err := buildFscanConfig(t)
	if err != nil {
		return "", fmt.Errorf("fscan initialization failed: %w", err)
	}

	var assetsFound, vulnsFound int
	done := 0
	statusTick := func() {
		done++
		a.publishProgress(t, done, total, cfg)
	}

	log.Printf("[agent] task %d using the fscan engine, targets: %d", t.TaskID, total)
	a.publishEnvelope(t.TaskID, "log", map[string]any{
		"message": fmt.Sprintf("engine=fscan, targets=%d, ports=%s, threads=%d", total, t.Ports, t.Threads),
	})

	for _, tgt := range targets {
		if err := ctx.Err(); err != nil {
			if isCancelled(cancelCh) {
				return "", fmt.Errorf("cancelled")
			}
			return "", fmt.Errorf("task timed out: %w", err)
		}

		target := fscan.Target{Host: tgt.ip}

		portInts, err := parsePortList(t.Ports)
		if err != nil {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("Failed to parse ports (%s): %v; using fscan default ports", t.Ports, err),
			})
		}
		target.Ports = portInts

		scanner := fscan.NewScanner(*fcfg)

		perTargetTimeout := fscanTargetTimeout(len(portInts), t.FscanOpts)
		type scanOutcome struct {
			err  error
			done bool
		}
		agg := newPortAggregator()
		var pendingVulns []fscan.Result
		var pendingMu sync.Mutex
		outcomeCh := make(chan scanOutcome, 1)
		go func() {
			scanErr := scanner.ScanEach(ctx, func(r fscan.Result) error {
				line := fmt.Sprintf("[%s] %s %s", r.Type, r.Target, r.Status)
				a.publishEnvelope(t.TaskID, "log", map[string]any{"message": line})

				switch {
				case r.IsVuln():
					pendingMu.Lock()
					pendingVulns = append(pendingVulns, r)
					pendingMu.Unlock()
				case r.IsHost() || r.IsPort() || r.IsService():

					agg.add(r)
				}
				return nil
			}, target)
			outcomeCh <- scanOutcome{err: scanErr, done: true}
		}()

		var scanFail error
		skipped := false
		select {
		case oc := <-outcomeCh:
			scanFail = oc.err
		case <-time.After(perTargetTimeout):
			skipped = true
		case <-cancelCh:
			return "", fmt.Errorf("cancelled")
		}

		for _, r := range agg.results() {
			if asset := mapFscanToAsset(r, tgt.domain, t.Tags); asset != nil {
				assetsFound++
				sinkEmit(a, t.TaskID, "asset", asset)
			}
		}
		pendingMu.Lock()
		buffered := append([]fscan.Result(nil), pendingVulns...)
		pendingMu.Unlock()
		for _, r := range buffered {
			vuln := mapFscanToVuln(r, agg)
			if vuln != nil {
				vulnsFound++
				sinkEmit(a, t.TaskID, "vuln", vuln)
			}
		}

		if ctx.Err() == nil && cfg.emitCheckpoint {
			a.publishEnvelope(t.TaskID, "checkpoint", map[string]any{"key": targetKey(tgt.ip, tgt.domain)})
		}
		if skipped {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("fscan target %s timed out (%s); skipped", tgt.ip, perTargetTimeout),
			})
		} else if scanFail != nil {
			if ctx.Err() != nil && isCancelled(cancelCh) {
				return "", fmt.Errorf("cancelled")
			}
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("fscan scan of %s failed: %v", tgt.ip, scanFail),
			})
		}
		statusTick()
	}

	summary := fmt.Sprintf("engine=fscan: scanned %d targets, found %d assets, %d vulns", total, assetsFound, vulnsFound)
	if cfg.emitDone {
		a.publishEnvelope(t.TaskID, "done", map[string]any{"summary": summary})
	}
	return summary, nil
}

func toBool(v any) (bool, bool) {
	switch b := v.(type) {
	case bool:
		return b, true
	case string:
		switch strings.ToLower(b) {
		case "true", "1", "yes", "on":
			return true, true
		case "false", "0", "no", "off":
			return false, true
		}
	}
	return false, false
}

func sinkEmit(a *Agent, taskID int64, envType string, data any) {
	a.publishEnvelope(taskID, envType, data)
}

func buildFscanConfig(t *Task) (*fscan.Config, error) {
	cfg := &fscan.Config{
		Threads:      t.Threads,
		DisableBrute: !t.Brute,

		Timeout:    5 * time.Second,
		WebTimeout: 8 * time.Second,
	}
	if cfg.Threads <= 0 {
		cfg.Threads = 100
	}
	cfg.TaskID = strconv.FormatInt(t.TaskID, 10)

	cfg.DisablePOCScan = true
	if t.POC {
		cfg.DisablePOCScan = false
	}

	for k, v := range t.FscanOpts {
		switch k {
		case "timeout_sec", "timeout", "-time":
			if d, ok := toFloat(v); ok && d > 0 {
				cfg.Timeout = time.Duration(d) * time.Second
			}
		case "web_timeout_sec", "web_timeout", "-wt":
			if d, ok := toFloat(v); ok && d > 0 {
				cfg.WebTimeout = time.Duration(d) * time.Second
			}
		case "plugins", "-m":
			for _, p := range toStringList(v) {
				if p != "" && p != "all" {
					cfg.Plugins = append(cfg.Plugins, p)
				}
			}
		case "enable_poc", "-poc":
			if b, ok := toBool(v); ok && b {
				cfg.DisablePOCScan = false
			}
		case "disable_poc", "-nopoc":
			if b, ok := flagBool(v); ok {
				cfg.DisablePOCScan = b
			}
		case "disable_brute", "-nobr":
			if b, ok := flagBool(v); ok && b {
				cfg.DisableBrute = true
			}
		case "disable_ping", "-np":
			if b, ok := flagBool(v); ok {
				cfg.DisablePing = b
			}
		case "poc_path":
			if s, ok := v.(string); ok {
				cfg.POCPath = s
			}
		case "poc_name", "-pocname":
			if s, ok := v.(string); ok && s != "" {
				cfg.POCName = s
				cfg.DisablePOCScan = false
			}
		case "proxy", "-proxy":
			if s, ok := v.(string); ok {
				cfg.HTTPProxy = s
			}
		case "socks5", "-socks5":
			if s, ok := v.(string); ok {
				cfg.Socks5Proxy = s
			}
		case "usernames", "-user":
			cfg.Usernames = append(cfg.Usernames, toStringList(v)...)
		case "passwords", "-pwd":
			cfg.Passwords = append(cfg.Passwords, toStringList(v)...)
		case "module_threads", "-mt":
			if d, ok := toFloat(v); ok && d > 0 {
				cfg.ModuleThreads = int(d)
			}
		case "threads", "-t":
			if d, ok := toFloat(v); ok && d > 0 {
				cfg.Threads = int(d)
			}
		case "disable_tcp_probe", "-ntp":
			if b, ok := flagBool(v); ok {
				cfg.DisableTCPProbe = b
			}
		case "disable_subnet_probe", "-nsp":
			if b, ok := flagBool(v); ok {
				cfg.DisableSubnetProbe = b
			}
		case "poc_full", "-full":
			if b, ok := flagBool(v); ok && b {
				cfg.POCFull = true
				cfg.DisablePOCScan = false
			}
		case "poc_num", "-num":
			if d, ok := toFloat(v); ok && d > 0 {
				cfg.POCConcurrency = int(d)
			}
		case "max_redirect", "-max-redirect":
			if d, ok := toFloat(v); ok && d >= 0 {
				cfg.MaxRedirects = int(d)
			}
		case "cookie", "-cookie":
			// Cookie is applied by web plugins via global config when supported.
		case "ua", "-ua":
			// User-Agent escape hatch; reserved for plugin config.
		case "domain", "-domain":
			if s, ok := v.(string); ok {
				cfg.Domain = s
			}
		case "retry", "-retry":
			if d, ok := toFloat(v); ok && d >= 0 {
				cfg.MaxRetries = int(d)
			}
		case "rate", "-rate":
			if d, ok := toFloat(v); ok && d >= 0 {
				cfg.PacketRateLimit = int64(d)
			}
		case "extra":
			// Obscure CLI leftovers are intentionally ignored by the embedded API.
		case "target_timeout":

		default:
			log.Printf("[agent] ignoring unknown fscan_opts key: %s", k)
		}
	}
	return cfg, nil
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case string:
		if f, err := strconv.ParseFloat(n, 64); err == nil {
			return f, true
		}
	}
	return 0, false
}

func parsePortList(ports string) ([]int, error) {
	if ports == "" {
		return nil, nil
	}
	var out []int
	for _, part := range splitAndTrim(ports, ",") {
		if strings.Contains(part, "-") {
			bounds := splitAndTrim(part, "-")
			if len(bounds) != 2 {
				return nil, fmt.Errorf("invalid port range: %s", part)
			}
			lo, err1 := strconv.Atoi(bounds[0])
			hi, err2 := strconv.Atoi(bounds[1])
			if err1 != nil || err2 != nil || lo < 1 || hi > 65535 || lo > hi {
				return nil, fmt.Errorf("invalid port range: %s", part)
			}
			for p := lo; p <= hi; p++ {
				out = append(out, p)
			}
		} else {
			p, err := strconv.Atoi(part)
			if err != nil || p < 1 || p > 65535 {
				return nil, fmt.Errorf("invalid port: %s", part)
			}
			out = append(out, p)
		}
	}
	return out, nil
}

func splitAndTrim(s, sep string) []string {
	var out []string
	for _, part := range strings.Split(s, sep) {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func mapFscanToAsset(r fscan.Result, domain string, tags []string) *model.Asset {
	host, _, err := net.SplitHostPort(r.Target)
	if err != nil {
		host = r.Target
	}

	port, _ := r.Port()
	service, _ := r.Service()
	banner, _ := r.Banner()
	protocol, _ := r.Protocol()
	url, _ := r.URL()
	product, _ := r.DetailString("product")
	version, _ := r.DetailString("version")

	contextData := map[string]any{
		"engine":        "fscan",
		"type":          r.Type,
		"status":        r.Status,
		"port":          port,
		"service":       service,
		"banner":        banner,
		"protocol":      protocol,
		"url":           url,
		"product":       product,
		"version":       version,
		"is_web":        r.IsWeb(),
		"raw":           r.Details,
		"discovered_at": r.Time.Format(time.RFC3339),
	}
	contextJSON, err := json.Marshal(contextData)
	if err != nil {
		return nil
	}

	geo, _ := utils.GetGeoInfo(host)
	geoMap := map[string]string{}
	if geo != nil {
		geoMap["country"] = geo.Country
		geoMap["province"] = geo.Province
	}

	return &model.Asset{
		Domain:      domain,
		IP:          host,
		Tags:        joinTags(tags),
		Hash:        utils.GenerateHash(fmt.Sprintf("%s:%d", host, port)),
		Context:     string(contextJSON),
		Status:      1,
		Country:     geoMap["country"],
		Province:    geoMap["province"],
		CountryEn:   geoEn(geo),
		CountryIcon: geoIcon(geo),
		CountryCode: geoCode(geo),
	}
}

func mapFscanToVuln(r fscan.Result, agg *portAggregator) *model.Vuln {
	var name, desc, service, evidence string
	port, _ := r.Port()
	target := r.Target
	switch {
	case r.IsCredential():
		cred, ok := r.AsCredential()
		if !ok {
			return nil
		}
		service = cred.Service
		if cred.Target != "" {
			target = cred.Target
		}
		name = fmt.Sprintf("%s 弱口令", cred.Service)
		desc = fmt.Sprintf("Weak credentials found on %s: username %s, password %s", cred.Target, cred.Username, maskPassword(cred.Password))
	default:
		vul, ok := r.AsVulnerability()
		if !ok {
			return nil
		}
		service = vul.Service
		if vul.Target != "" {
			target = vul.Target
		}
		name = vul.Vulnerability
		desc = fmt.Sprintf("Target %s (%s) matched vulnerability: %s", vul.Target, vul.Service, vul.Vulnerability)
	}
	if port == 0 {
		if _, p, err := net.SplitHostPort(target); err == nil {
			port, _ = strconv.Atoi(p)
		}
	}
	banner, _ := r.Banner()
	product, _ := r.DetailString("product")
	evidence = strings.TrimSpace(strings.Join([]string{banner, product, r.Status}, " "))
	fp := ""
	if agg != nil {
		fp = agg.fingerprint(target, port, service)
	}
	if !acceptFscanFinding(name, service, target, port, evidence+" "+desc, fp) {
		return nil
	}
	risk := fscanRisk(name, r.IsCredential())
	return &model.Vuln{
		Name:        name,
		Description: desc,
		Request:     "",
		Response:    evidence,
		Status:      1,
		Risk:        risk,
	}
}

func joinTags(tags []string) string {
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t != "" {
			out = append(out, t)
		}
	}
	return strings.Join(out, ",")
}

func geoEn(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.CountryEn
}
func geoIcon(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.CountryIcon
}
func geoCode(g *utils.GeoInfo) string {
	if g == nil {
		return ""
	}
	return g.CountryCode
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if strings.Contains(s, sub) {
			return true
		}
	}
	return false
}

func fscanRisk(name string, credential bool) string {
	l := strings.ToLower(name)
	switch {
	case containsAny(l, "ms17-010", "rce", "remote code", "命令执行", "代码执行", "反序列化", "getshell"):
		return "危急"
	case credential, containsAny(l, "unauthorized", "未授权", "弱口令", "weak password", "exploit", "cve-", "注入", "injection"):
		return "高"
	case containsAny(l, "信息泄露", "disclosure", "目录遍历", "traversal", "列目录", "directory listing"):
		return "中"
	}
	return "中"
}

func maskPassword(p string) string {
	switch n := len([]rune(p)); {
	case n == 0:
		return "(empty)"
	case n <= 2:
		return strings.Repeat("*", n)
	default:
		r := []rune(p)
		return string(r[0]) + strings.Repeat("*", n-2) + string(r[n-1])
	}
}

func flagBool(v any) (bool, bool) {
	if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
		return true, true
	}
	return toBool(v)
}

func toStringList(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, item := range x {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
	case []string:
		out = append(out, x...)
	case string:
		out = splitAndTrim(x, ",")
	}
	return out
}

func fscanTargetTimeout(ports int, opts map[string]any) time.Duration {
	if v, ok := opts["target_timeout"]; ok {
		if d, ok := toFloat(v); ok && d >= 10 {
			return time.Duration(d) * time.Second
		}
	}
	if ports == 0 {
		ports = 200
	}
	d := 45*time.Second + time.Duration(ports)*30*time.Millisecond
	if d < 60*time.Second {
		d = 60 * time.Second
	}
	if d > 600*time.Second {
		d = 600 * time.Second
	}
	return d
}

type portAggregator struct {
	mu    sync.Mutex
	best  map[string]fscan.Result
	score map[string]int
	order []string
}

func newPortAggregator() *portAggregator {
	return &portAggregator{best: map[string]fscan.Result{}, score: map[string]int{}}
}

func resultScore(r fscan.Result) int {
	s := 0
	if r.IsService() {
		s += 2
	}
	if r.IsWeb() {
		s += 8
	}
	if p, _ := r.DetailString("product"); p != "" {
		s += 4
	}
	if b, _ := r.Banner(); b != "" {
		s += 2
	}
	if svc, _ := r.Service(); svc == "" || strings.EqualFold(svc, "unknown") {
		s -= 3
	}
	return s
}

func (p *portAggregator) add(r fscan.Result) {
	port, _ := r.Port()
	host, _, err := net.SplitHostPort(r.Target)
	if err != nil {
		host = r.Target
	}
	key := fmt.Sprintf("%s:%d", host, port)
	sc := resultScore(r)
	p.mu.Lock()
	defer p.mu.Unlock()
	old, ok := p.score[key]
	if !ok {
		p.order = append(p.order, key)
	}
	if !ok || sc > old {
		p.best[key] = r
		p.score[key] = sc
	}
}

func (p *portAggregator) results() []fscan.Result {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]fscan.Result, 0, len(p.order))
	for _, k := range p.order {
		out = append(out, p.best[k])
	}
	return out
}

func (p *portAggregator) fingerprint(target string, port int, claimed string) string {
	if p == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(target)
	if err != nil {
		host = target
	}
	key := fmt.Sprintf("%s:%d", host, port)
	p.mu.Lock()
	r, ok := p.best[key]
	p.mu.Unlock()
	if !ok {
		return strings.TrimSpace(claimed)
	}
	svc, _ := r.Service()
	banner, _ := r.Banner()
	product, _ := r.DetailString("product")
	return strings.TrimSpace(strings.Join([]string{svc, banner, product}, " "))
}
