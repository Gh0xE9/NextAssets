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

// runFscanEngine 以Go库方式调用本地 fscan (shadow1ng/fscan v2.2.2 SDK) 执行任务。
// 发现按类型分流：
//   - HOST/PORT/SERVICE -> type=asset 信封（映射平台 assets 模型）
//   - VULN（含弱口令）   -> type=vuln 信封（映射平台 vuln 模型）
//   - 同时发 type=log
//
// 进度：每个目标完成后发 type=status；取消：ctx 取消即中止。
func (a *Agent) runFscanEngine(ctx context.Context, t *Task, cancelCh chan struct{},
	targets []struct {
		ip     string
		domain string
	}, total int) error {

	fcfg, err := buildFscanConfig(t)
	if err != nil {
		return fmt.Errorf("fscan initialization failed: %w", err)
	}

	var assetsFound, vulnsFound int
	done := 0
	statusTick := func() {
		done++
		a.publishStatus(t, done, total)
	}

	log.Printf("[agent] task %d using the fscan engine, targets: %d", t.TaskID, total)
	a.publishEnvelope(t.TaskID, "log", map[string]any{
		"message": fmt.Sprintf("engine=fscan, targets=%d, ports=%s, threads=%d", total, t.Ports, t.Threads),
	})

	for _, tgt := range targets {
		if err := ctx.Err(); err != nil {
			if isCancelled(cancelCh) {
				return fmt.Errorf("cancelled")
			}
			return fmt.Errorf("task timed out: %w", err)
		}

		target := fscan.Target{Host: tgt.ip}
		// ports 字符串转 []int（复用config包解析后转int列表）
		portInts, err := parsePortList(t.Ports)
		if err != nil {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("Failed to parse ports (%s): %v; using fscan default ports", t.Ports, err),
			})
		}
		target.Ports = portInts

		scanner := fscan.NewScanner(*fcfg)
		// 每目标硬性看门狗:fscan SDK 的 brute/POC 阶段不响应 ctx 取消,
		// 单目标可能长时间阻塞;超时按端口数自适应,到点后放弃该目标继续下一个。
		perTargetTimeout := fscanTargetTimeout(len(portInts), t.FscanOpts)
		type scanOutcome struct {
			err  error
			done bool
		}
		agg := newPortAggregator()
		outcomeCh := make(chan scanOutcome, 1)
		go func() {
			scanErr := scanner.ScanEach(ctx, func(r fscan.Result) error {
				line := fmt.Sprintf("[%s] %s %s", r.Type, r.Target, r.Status)
				a.publishEnvelope(t.TaskID, "log", map[string]any{"message": line})

				switch {
				case r.IsVuln():
					vuln := mapFscanToVuln(r)
					if vuln != nil {
						vulnsFound++
						sinkEmit(a, t.TaskID, "vuln", vuln)
					}
				case r.IsHost() || r.IsPort() || r.IsService():
					// 同一 ip:port 会收到多个插件的 SERVICE 结果:按识别可信度合并,
					// 不再让最后一个返回的插件覆盖(此前 nginx:80 会被记成 SMTP)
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
			return fmt.Errorf("cancelled")
		}

		for _, r := range agg.results() {
			if asset := mapFscanToAsset(r, tgt.domain, t.Tags); asset != nil {
				assetsFound++
				sinkEmit(a, t.TaskID, "asset", asset)
			}
		}
		// 完成(含单目标超时跳过)即记录断点
		if ctx.Err() == nil {
			a.publishEnvelope(t.TaskID, "checkpoint", map[string]any{"key": targetKey(tgt.ip, tgt.domain)})
		}
		if skipped {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("fscan target %s timed out (%s); skipped", tgt.ip, perTargetTimeout),
			})
		} else if scanFail != nil {
			if ctx.Err() != nil && isCancelled(cancelCh) {
				return fmt.Errorf("cancelled")
			}
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("fscan scan of %s failed: %v", tgt.ip, scanFail),
			})
		}
		statusTick()
	}

	a.publishEnvelope(t.TaskID, "done", map[string]any{
		"summary": fmt.Sprintf("engine=fscan: scanned %d targets, found %d assets, %d vulns", total, assetsFound, vulnsFound),
	})
	return nil
}

// toBool 解析 fscan_opts 中的布尔值(支持 bool / 字符串)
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

// sinkEmit 通过JetStream发布单条信封。
func sinkEmit(a *Agent, taskID int64, envType string, data any) {
	a.publishEnvelope(taskID, envType, data)
}

// buildFscanConfig 将任务参数映射为 fscan SDK Config。
func buildFscanConfig(t *Task) (*fscan.Config, error) {
	cfg := &fscan.Config{
		Threads:      t.Threads,
		DisableBrute: !t.Brute,
		// 零值超时会导致 fscan 对无响应主机永久阻塞(整任务卡死),
		// 必须给默认超时;任务 fscan_opts 可覆盖。
		Timeout:    5 * time.Second,
		WebTimeout: 8 * time.Second,
	}
	if cfg.Threads <= 0 {
		cfg.Threads = 100
	}
	cfg.TaskID = strconv.FormatInt(t.TaskID, 10)
	// 默认关闭 POC/Web 深度扫描:大网段下 fscan SDK 的 POC 阶段不响应 ctx 取消,
	// 单目标可能永久阻塞。需要时通过 fscan_opts {"enable_poc":"true"} 显式开启。
	cfg.DisablePOCScan = true

	// fscan_opts:同时接受前端的 CLI 风格键(-m/-nobr/-nopoc/-np/-wt/-proxy/-pocname)
	// 和规范键(plugins/enable_poc/...);值可能是字符串(平台 map[string]string)或原生类型。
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
		case "target_timeout":
			// 由 fscanTargetTimeout 读取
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

// parsePortList 解析 "80,443,1-1000" 为端口列表。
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

// mapFscanToAsset 将fscan的HOST/PORT/SERVICE结果映射为平台资产模型。
// banner/service/协议等详情放入 context 字段（后端text列）。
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

	// 若本机mmdb可用则补充Geo信息；不可用为空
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

// mapFscanToVuln 将fscan的VULN/弱口令结果映射为平台漏洞模型。
func mapFscanToVuln(r fscan.Result) *model.Vuln {
	var name, desc string
	switch {
	case r.IsCredential():
		cred, ok := r.AsCredential()
		if !ok {
			return nil
		}
		name = fmt.Sprintf("%s weak credentials", cred.Service)
		// 口令只保留首尾字符,完整值不出扫描节点
		desc = fmt.Sprintf("Weak credentials found on %s: username %s, password %s", cred.Target, cred.Username, maskPassword(cred.Password))
	default:
		vul, ok := r.AsVulnerability()
		if !ok {
			return nil
		}
		name = vul.Vulnerability
		desc = fmt.Sprintf("Target %s (%s) matched vulnerability: %s", vul.Target, vul.Service, vul.Vulnerability)
	}
	risk := fscanRisk(name, r.IsCredential())
	return &model.Vuln{
		Name:        name,
		Description: desc,
		Request:     "",
		Response:    "",
		Status:      1, // 验证中（fscan发现即为命中）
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

// fscanRisk 按漏洞名(中英文)映射风险等级。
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

// flagBool: CLI 风格开关键出现即为 true(值为空串),也接受显式布尔。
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

// fscanTargetTimeout 按端口数自适应单目标超时(60s~600s),fscan_opts.target_timeout 可覆盖。
func fscanTargetTimeout(ports int, opts map[string]any) time.Duration {
	if v, ok := opts["target_timeout"]; ok {
		if d, ok := toFloat(v); ok && d >= 10 {
			return time.Duration(d) * time.Second
		}
	}
	if ports == 0 {
		ports = 200 // fscan 默认端口集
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

// portAggregator 合并同一 ip:port 的多条 HOST/PORT/SERVICE 结果,保留识别最可信的一条。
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
