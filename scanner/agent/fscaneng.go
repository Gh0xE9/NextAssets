package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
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
		return fmt.Errorf("fscan 初始化失败: %w", err)
	}

	var assetsFound, vulnsFound int
	done := 0
	statusTick := func() {
		done++
		a.publishStatus(t, done, total)
	}

	log.Printf("[agent] 任务 %d 使用 fscan 引擎，目标数: %d", t.TaskID, total)
	a.publishEnvelope(t.TaskID, "log", map[string]any{
		"message": fmt.Sprintf("engine=fscan, targets=%d, ports=%s, threads=%d", total, t.Ports, t.Threads),
	})

	for _, tgt := range targets {
		if err := ctx.Err(); err != nil {
			if isCancelled(cancelCh) {
				return fmt.Errorf("cancelled")
			}
			return fmt.Errorf("任务超时: %w", err)
		}

		target := fscan.Target{Host: tgt.ip}
		// ports 字符串转 []int（复用config包解析后转int列表）
		portInts, err := parsePortList(t.Ports)
		if err != nil {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("端口解析失败(%s): %v，使用fscan默认端口", t.Ports, err),
			})
		}
		target.Ports = portInts

		scanner := fscan.NewScanner(*fcfg)
		// 每目标硬性看门狗:fscan SDK 的 brute/POC 阶段不响应 ctx 取消,
		// 单目标可能永久阻塞;超时则放弃该目标继续下一个。
		const perTargetTimeout = 180 * time.Second
		type scanOutcome struct {
			err  error
			done bool
		}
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
					asset := mapFscanToAsset(r, tgt.domain, t.Tags)
					if asset != nil {
						assetsFound++
						sinkEmit(a, t.TaskID, "asset", asset)
					}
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

		if skipped {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("fscan 目标 %s 超时(%s),已跳过", tgt.ip, perTargetTimeout),
			})
		} else if scanFail != nil {
			if ctx.Err() != nil && isCancelled(cancelCh) {
				return fmt.Errorf("cancelled")
			}
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("fscan 扫描目标 %s 失败: %v", tgt.ip, scanFail),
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

	// fscan_opts 透传（仅映射SDK已有字段，未知键记录日志）
	for k, v := range t.FscanOpts {
		switch k {
		case "timeout_sec", "timeout":
			if d, ok := toFloat(v); ok {
				cfg.Timeout = time.Duration(d) * time.Second
			}
		case "web_timeout_sec", "web_timeout":
			if d, ok := toFloat(v); ok {
				cfg.WebTimeout = time.Duration(d) * time.Second
			}
		case "plugins":
			if arr, ok := v.([]any); ok {
				for _, item := range arr {
					if s, ok := item.(string); ok {
						cfg.Plugins = append(cfg.Plugins, s)
					}
				}
			}
		case "enable_poc":
			if b, ok := toBool(v); ok && b {
				cfg.DisablePOCScan = false
			}
		case "disable_ping":
			if b, ok := v.(bool); ok {
				cfg.DisablePing = b
			}
		case "disable_poc":
			if b, ok := v.(bool); ok {
				cfg.DisablePOCScan = b
			}
		case "poc_path":
			if s, ok := v.(string); ok {
				cfg.POCPath = s
			}
		case "poc_name":
			if s, ok := v.(string); ok {
				cfg.POCName = s
			}
		case "proxy":
			if s, ok := v.(string); ok {
				cfg.HTTPProxy = s
			}
		case "socks5":
			if s, ok := v.(string); ok {
				cfg.Socks5Proxy = s
			}
		case "usernames":
			if arr, ok := v.([]any); ok {
				for _, item := range arr {
					if s, ok := item.(string); ok {
						cfg.Usernames = append(cfg.Usernames, s)
					}
				}
			}
		case "passwords":
			if arr, ok := v.([]any); ok {
				for _, item := range arr {
					if s, ok := item.(string); ok {
						cfg.Passwords = append(cfg.Passwords, s)
					}
				}
			}
		default:
			log.Printf("[agent] 忽略未知fscan_opts键: %s", k)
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
				return nil, fmt.Errorf("无效端口范围: %s", part)
			}
			lo, err1 := strconv.Atoi(bounds[0])
			hi, err2 := strconv.Atoi(bounds[1])
			if err1 != nil || err2 != nil || lo < 1 || hi > 65535 || lo > hi {
				return nil, fmt.Errorf("无效端口范围: %s", part)
			}
			for p := lo; p <= hi; p++ {
				out = append(out, p)
			}
		} else {
			p, err := strconv.Atoi(part)
			if err != nil || p < 1 || p > 65535 {
				return nil, fmt.Errorf("无效端口: %s", part)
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
		name = fmt.Sprintf("%s 弱口令", cred.Service)
		desc = fmt.Sprintf("目标 %s 发现弱口令: %s/%s", cred.Target, cred.Username, cred.Password)
	default:
		vul, ok := r.AsVulnerability()
		if !ok {
			return nil
		}
		name = vul.Vulnerability
		desc = fmt.Sprintf("目标 %s (%s) 命中漏洞: %s", vul.Target, vul.Service, vul.Vulnerability)
	}
	risk := "中"
	lname := strings.ToLower(name)
	if containsAny(lname, "ms17-010", "rce", "unauthorized", "exploit", "cve-") {
		risk = "高"
	}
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
