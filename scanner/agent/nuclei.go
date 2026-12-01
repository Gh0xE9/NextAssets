package agent

import (
	"bufio"
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/biz/scanner"
	"github.com/Gh0xE9/NextAssets/scanner/config"
)

// nucleiTpl mirrors the nuclei_templates payload entries.
type nucleiTpl struct {
	ID         uint   `json:"id"`
	TemplateID string `json:"template_id"`
	Name       string `json:"name,omitempty"`
	Severity   string `json:"severity,omitempty"`
	Raw        string `json:"raw"`
}

// nucleiHit is one JSON line of nuclei -json output.
type nucleiHit struct {
	TemplateID string `json:"template-id"`
	Info       struct {
		Name        string   `json:"name"`
		Severity    string   `json:"severity"`
		Description string   `json:"description"`
		Tags        []string `json:"tags"`
	} `json:"info"`
	MatchedAt string   `json:"matched-at"`
	Host      string   `json:"host"`
	Type      string   `json:"type"`
	Extracted []string `json:"extracted-results"`
	Curl      string   `json:"curl-command"`
}

var nucleiRisk = map[string]string{
	"critical": "危急",
	"high":     "高",
	"medium":   "中",
	"low":      "低",
	"info":     "信息",
}

func nucleiBinary() string {
	if p := strings.TrimSpace(os.Getenv("NUCLEI_PATH")); p != "" {
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	if p, err := exec.LookPath("nuclei"); err == nil {
		return p
	}
	return ""
}

// runNucleiEngine executes the enabled Nuclei templates against the web
// services of the task targets and turns hits into vulnerability findings.
func (a *Agent) runNucleiEngine(ctx context.Context, t *Task, cancelCh chan struct{},
	targets []struct {
		ip     string
		domain string
	}, total int, cfg engineRunConfig) (string, error) {

	if len(t.NucleiTemplates) == 0 {
		a.publishEnvelope(t.TaskID, "log", map[string]any{"message": "engine=nuclei: no enabled templates in the library; skipped"})
		summary := "engine=nuclei: skipped (no enabled templates)"
		if cfg.emitDone {
			a.publishEnvelope(t.TaskID, "done", map[string]any{"summary": summary})
		}
		return summary, nil
	}
	bin := nucleiBinary()
	if bin == "" {
		return "", fmt.Errorf("the nuclei binary is not installed in the scanner image")
	}

	a.publishEnvelope(t.TaskID, "log", map[string]any{
		"message": fmt.Sprintf("engine=nuclei, templates=%d, targets=%d", len(t.NucleiTemplates), total),
	})
	a.publishProgress(t, 0, total, cfg)

	dir, err := os.MkdirTemp("", "na-nuclei-*")
	if err != nil {
		return "", fmt.Errorf("failed to create the template dir: %w", err)
	}
	defer os.RemoveAll(dir)
	tplDir := filepath.Join(dir, "templates")
	if err := os.MkdirAll(tplDir, 0o755); err != nil {
		return "", fmt.Errorf("failed to prepare the template dir: %w", err)
	}
	for i, tpl := range t.NucleiTemplates {
		name := safeFileName(tpl.TemplateID, i)
		if err := os.WriteFile(filepath.Join(tplDir, name+".yaml"), []byte(tpl.Raw), 0o644); err != nil {
			return "", fmt.Errorf("failed to write template %s: %w", tpl.TemplateID, err)
		}
	}

	urls, opens := probeWebURLs(ctx, t, targets)
	if len(urls) == 0 {
		summary := "engine=nuclei: no web service found on the targets"
		a.publishEnvelope(t.TaskID, "log", map[string]any{"message": summary})
		if cfg.emitDone {
			a.publishEnvelope(t.TaskID, "done", map[string]any{"summary": summary})
		}
		return summary, nil
	}
	// Emit one asset per open web endpoint so the hits link to assets.
	tags := strings.Join(t.Tags, ",")
	for _, op := range opens {
		ctxMap := map[string]any{
			"engine":  "nuclei",
			"port":    op.port,
			"ports":   []string{strconv.Itoa(op.port)},
			"service": op.scheme,
			"url":     op.url,
			"is_web":  true,
		}
		if op.domain != "" {
			ctxMap["domain"] = op.domain
		}
		ctxJSON, _ := json.Marshal(ctxMap)
		a.publishEnvelope(t.TaskID, "asset", model.Asset{
			Domain:  op.domain,
			IP:      op.ip,
			Tags:    tags,
			Hash:    fmt.Sprintf("%x", md5.Sum([]byte(fmt.Sprintf("%s:%d", op.ip, op.port)))),
			Context: string(ctxJSON),
			Status:  1,
		})
	}
	urlFile := filepath.Join(dir, "urls.txt")
	if err := os.WriteFile(urlFile, []byte(strings.Join(urls, "\n")), 0o644); err != nil {
		return "", fmt.Errorf("failed to write the target list: %w", err)
	}
	a.publishEnvelope(t.TaskID, "log", map[string]any{
		"message": fmt.Sprintf("engine=nuclei: %d web targets to test", len(urls)),
	})

	args := []string{
		"-silent", "-j", "-jsonl", "-no-color", "-duc",
		"-l", urlFile, "-t", tplDir,
		"-timeout", "8", "-retries", "1",
		"-rate-limit", "150", "-c", "25",
		"-bs", "25",
	}
	cmdCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	cmd := exec.CommandContext(cmdCtx, bin, args...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", fmt.Errorf("failed to open the nuclei output pipe: %w", err)
	}
	var errBuf strings.Builder
	cmd.Stderr = &errBuf
	if err := cmd.Start(); err != nil {
		return "", fmt.Errorf("failed to start nuclei: %w", err)
	}

	var found, scanned atomic.Int64
	tick := time.NewTicker(2 * time.Second)
	defer tick.Stop()
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(stdout)
		sc.Buffer(make([]byte, 1024*1024), 4*1024*1024)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var hit nucleiHit
			if json.Unmarshal([]byte(line), &hit) != nil {
				continue
			}
			scanned.Add(1)
			v := hitToVuln(hit)
			if v == nil {
				continue
			}
			if err := a.emitVuln(t, *v); err == nil {
				found.Add(1)
				a.publishEnvelope(t.TaskID, "log", map[string]any{
					"message": fmt.Sprintf("[nuclei] [%s] %s -> %s", v.Risk, v.Name, hit.MatchedAt),
				})
			}
		}
	}()
waitLoop:
	for {
		select {
		case <-done:
			_ = cmd.Wait()
			break waitLoop
		case <-tick.C:
			a.publishProgress(t, int(scanned.Load()), len(urls), cfg)
		case <-cancelCh:
			cancel()
			_ = cmd.Wait()
			return "", fmt.Errorf("cancelled")
		}
	}
	if err := ctx.Err(); err != nil {
		if isCancelled(cancelCh) {
			return "", fmt.Errorf("cancelled")
		}
		return "", fmt.Errorf("task timed out: %w", err)
	}
	if errBuf.Len() > 0 {
		a.publishEnvelope(t.TaskID, "log", map[string]any{
			"message": fmt.Sprintf("nuclei stderr: %s", strings.TrimSpace(errBuf.String())),
		})
	}
	summary := fmt.Sprintf("engine=nuclei: %d templates, %d web targets, %d findings", len(t.NucleiTemplates), len(urls), found.Load())
	if cfg.emitDone {
		a.publishEnvelope(t.TaskID, "done", map[string]any{"summary": summary})
	}
	return summary, nil
}

func (a *Agent) emitVuln(t *Task, v model.Vuln) error {
	a.publishEnvelope(t.TaskID, "vuln", v)
	return nil
}

// hitToVuln maps a nuclei JSON hit to the platform vulnerability model.
func hitToVuln(hit nucleiHit) *model.Vuln {
	name := strings.TrimSpace(hit.Info.Name)
	if name == "" {
		name = strings.TrimSpace(hit.TemplateID)
	}
	if name == "" || hit.MatchedAt == "" {
		return nil
	}
	risk := nucleiRisk[strings.ToLower(hit.Info.Severity)]
	if risk == "" {
		risk = "中"
	}
	parts := []string{
		fmt.Sprintf("Nuclei template %s (%s) matched %s.", hit.TemplateID, hit.Info.Severity, hit.MatchedAt),
	}
	if hit.Info.Description != "" {
		parts = append(parts, strings.TrimSpace(hit.Info.Description))
	}
	if len(hit.Extracted) > 0 {
		parts = append(parts, "Extracted: "+strings.Join(hit.Extracted, ", "))
	}
	if len(hit.Info.Tags) > 0 {
		parts = append(parts, "Tags: "+strings.Join(hit.Info.Tags, ","))
	}
	evidence := hit.Curl
	if evidence == "" {
		evidence = hit.MatchedAt
	}
	return &model.Vuln{
		Name:        name,
		Description: strings.Join(parts, " "),
		Request:     hit.MatchedAt,
		Response:    evidence,
		Status:      1,
		Risk:        risk,
	}
}

// webOpen is one open web endpoint found by the probe.
type webOpen struct {
	host   string // domain when known, else IP
	ip     string
	domain string
	port   int
	scheme string
	url    string
}

// probeWebURLs TCP-probes the web ports of every target and returns the URLs
// nuclei should test plus every open endpoint (for asset emission). Domain
// targets keep their hostname so virtual hosts work.
func probeWebURLs(ctx context.Context, t *Task, targets []struct {
	ip     string
	domain string
}) ([]string, []webOpen) {
	ports := []int{}
	if spec := strings.TrimSpace(t.Ports); spec != "" {
		if parsed, err := scanner.ParsePorts(spec); err == nil {
			ports = parsed
		}
	}
	if len(ports) == 0 {
		if parsed, err := scanner.ParsePorts(config.WebPorts); err == nil {
			ports = parsed
		}
	}
	threads := t.Threads
	if threads <= 0 {
		threads = 200
	}
	if threads > 1000 {
		threads = 1000
	}
	type openPort struct {
		host   string // domain when known, else IP
		ip     string
		port   int
		domain bool
	}
	var (
		mu    sync.Mutex
		opens []openPort
	)
	var wg sync.WaitGroup
	jobs := make(chan struct {
		ip     string
		domain string
	})
	workers := threads
	if workers > len(targets)*len(ports) {
		workers = len(targets) * len(ports)
	}
	if workers < 1 {
		workers = 1
	}
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			d := net.Dialer{Timeout: 1200 * time.Millisecond}
			for tgt := range jobs {
				for _, p := range ports {
					if ctx.Err() != nil {
						return
					}
					c, err := d.DialContext(ctx, "tcp", net.JoinHostPort(tgt.ip, strconv.Itoa(p)))
					if err != nil {
						continue
					}
					_ = c.Close()
					host := tgt.ip
					isDomain := false
					if tgt.domain != "" {
						host = tgt.domain
						isDomain = true
					}
					mu.Lock()
					opens = append(opens, openPort{host: host, ip: tgt.ip, port: p, domain: isDomain})
					mu.Unlock()
				}
			}
		}()
	}
feed:
	for _, tgt := range targets {
		select {
		case jobs <- tgt:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	seen := map[string]bool{}
	var domainURLs, ipURLs []string
	out := make([]webOpen, 0, len(opens))
	for _, op := range opens {
		scheme := "http"
		if op.port == 443 || op.port == 8443 {
			scheme = "https"
		}
		u := scheme + "://" + op.host
		if !(scheme == "http" && op.port == 80) && !(scheme == "https" && op.port == 443) {
			u += ":" + strconv.Itoa(op.port)
		}
		u += "/"
		if seen[u] {
			continue
		}
		seen[u] = true
		ip := op.ip
		if ip == "" {
			ip = op.host
		}
		w := webOpen{host: op.host, ip: ip, port: op.port, scheme: scheme, url: u}
		if op.domain {
			w.domain = op.host
			domainURLs = append(domainURLs, u)
		} else {
			ipURLs = append(ipURLs, u)
		}
		out = append(out, w)
	}
	return append(domainURLs, ipURLs...), out
}

func safeFileName(id string, idx int) string {
	var b strings.Builder
	for _, r := range strings.ToLower(id) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return fmt.Sprintf("template_%d", idx)
	}
	return fmt.Sprintf("%s_%d", b.String(), idx)
}
