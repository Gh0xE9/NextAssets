package agent

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/biz/model"
	"github.com/Gh0xE9/NextAssets/scanner/biz/scanner"
	"github.com/Gh0xE9/NextAssets/scanner/config"
	"github.com/Gh0xE9/NextAssets/scanner/utils"
)

func (a *Agent) executeTask(t *Task, cancelCh chan struct{}) error {

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if t.TimeoutSec > 0 {
		var cancelTimeout context.CancelFunc
		ctx, cancelTimeout = context.WithTimeout(ctx, time.Duration(t.TimeoutSec)*time.Second)
		defer cancelTimeout()
		go func() {
			select {
			case <-cancelCh:
				cancelTimeout()
			case <-ctx.Done():
			}
		}()
	} else {
		go func() {
			<-cancelCh
			cancel()
		}()
	}

	targets, err := expandTargets(t.Targets)
	if err != nil {
		return err
	}

	if len(t.Skip) > 0 {
		skip := make(map[string]bool, len(t.Skip))
		for _, k := range t.Skip {
			skip[k] = true
		}
		kept := targets[:0]
		for _, tg := range targets {
			if skip[targetKey(tg.ip, tg.domain)] {
				t.skipped++
				continue
			}
			kept = append(kept, tg)
		}
		targets = kept
		if t.skipped > 0 {
			a.publishEnvelope(t.TaskID, "log", map[string]any{"message": fmt.Sprintf("Resuming from checkpoint: skipping %d completed targets, %d remaining", t.skipped, len(targets))})
		}
	}
	total := len(targets)
	if total == 0 && t.skipped > 0 {
		a.publishEnvelope(t.TaskID, "done", map[string]any{
			"summary": fmt.Sprintf("All %d targets were already completed (checkpoint resume)", t.skipped),
		})
		return nil
	}
	if total == 0 {
		a.publishEnvelope(t.TaskID, "done", map[string]any{
			"summary": "scanned 0 targets, found 0 assets (no valid targets)",
		})
		return nil
	}

	tags := strings.Join(t.Tags, ",")

	// Install the fingerprint rules carried by the task. A non-empty payload
	// replaces the engine's built-in rule set for this task; otherwise the
	// built-ins stay active.
	if len(t.FPRules) > 0 {
		rules := make([]scanner.FPRule, 0, len(t.FPRules))
		for _, r := range t.FPRules {
			rules = append(rules, scanner.FPRule{
				ID: r.ID, Name: r.Name, Category: r.Category, Header: r.Header,
				HeaderRe: r.HeaderRe, BodyRe: r.BodyRe, TitleRe: r.TitleRe,
				IconHash: r.IconHash, VersionRe: r.VersionRe,
			})
		}
		scanner.SetFingerprintRules(rules, true)
		a.publishEnvelope(t.TaskID, "log", map[string]any{
			"message": fmt.Sprintf("fingerprint rules: %d loaded from the platform library (replacing the built-in set)", len(rules)),
		})
	} else if scanner.CustomRuleCount() > 0 {
		scanner.SetFingerprintRules(nil, false)
	}

	wantNA, wantFscan, wantNuclei, err := selectEngines(t)
	if err != nil {
		return err
	}

	stages := 0
	if t.SubdomainBrute {
		stages++
	}
	if wantNA {
		stages++
	}
	if wantFscan {
		stages++
	}
	if wantNuclei {
		stages++
	}
	if stages == 0 {
		return fmt.Errorf("no engine selected")
	}
	multi := stages > 1
	if multi {
		a.publishEnvelope(t.TaskID, "log", map[string]any{
			"message": fmt.Sprintf("plan: %d stage(s)%s; results merge onto the same assets",
				stages, map[bool]string{true: " starting with subdomain brute force", false: ""}[t.SubdomainBrute]),
		})
	}
	span := 100 / stages

	summaries := make([]string, 0, stages)
	stageBase := 0

	if t.SubdomainBrute {
		cfg := engineRunConfig{emitDone: false, emitCheckpoint: false, progressBase: stageBase, progressSpan: span}
		extra, found, err := a.runSubdomainStage(ctx, t, targets, cfg)
		stageBase += span
		if err != nil {
			if isCancelled(cancelCh) || ctx.Err() != nil {
				return err
			}
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("subdomain brute force stopped with an error: %v", err),
			})
		}
		if found > 0 {
			targets = append(targets, extra...)
			total = len(targets)
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("subdomain brute force found %d hosts; they join the scan targets", found),
			})
		}
	}

	if wantNA {
		cfg := engineRunConfig{emitDone: !multi, emitCheckpoint: true, progressBase: stageBase, progressSpan: span}
		if !multi {
			cfg = defaultEngineRunConfig()
		}
		summary, err := a.runNextAssetsEngine(ctx, t, cancelCh, targets, total, tags, cfg)
		if summary != "" {
			summaries = append(summaries, summary)
		}
		stageBase += span
		if err != nil {
			if isCancelled(cancelCh) || ctx.Err() != nil {
				return err
			}
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("nextassets engine finished with error: %v", err),
			})
			if !wantFscan && !wantNuclei {
				return err
			}
		}
	}
	if wantFscan {
		cfg := engineRunConfig{emitDone: !multi, emitCheckpoint: true, progressBase: stageBase, progressSpan: span}
		if !multi {
			cfg = defaultEngineRunConfig()
		}
		summary, err := a.runFscanEngine(ctx, t, cancelCh, targets, total, cfg)
		if summary != "" {
			summaries = append(summaries, summary)
		}
		stageBase += span
		if err != nil {
			if isCancelled(cancelCh) || ctx.Err() != nil {
				return err
			}
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("fscan engine finished with error: %v", err),
			})
			if !wantNuclei {
				return err
			}
		}
	}
	if wantNuclei {
		cfg := engineRunConfig{emitDone: !multi, emitCheckpoint: true, progressBase: stageBase, progressSpan: span}
		summary, err := a.runNucleiEngine(ctx, t, cancelCh, targets, total, cfg)
		if summary != "" {
			summaries = append(summaries, summary)
		}
		stageBase += span
		if err != nil {
			if isCancelled(cancelCh) || ctx.Err() != nil {
				return err
			}
			return err
		}
	}
	if multi {
		a.publishEnvelope(t.TaskID, "done", map[string]any{
			"summary": strings.Join(summaries, "; "),
		})
	}
	return nil
}

// runSubdomainStage brute-forces subdomains for every domain target and emits
// one asset per resolved host. Returns the new targets the engines should scan.
func (a *Agent) runSubdomainStage(ctx context.Context, t *Task,
	targets []struct {
		ip     string
		domain string
	}, cfg engineRunConfig) ([]struct {
	ip     string
	domain string
}, int, error) {

	var domains []string
	seen := map[string]bool{}
	for _, tg := range targets {
		if tg.domain != "" && !seen[tg.domain] {
			seen[tg.domain] = true
			domains = append(domains, tg.domain)
		}
	}
	if len(domains) == 0 {
		a.publishEnvelope(t.TaskID, "log", map[string]any{
			"message": "subdomain brute force skipped: no domain targets in this task",
		})
		a.publishProgress(t, 1, 1, cfg)
		return nil, 0, nil
	}
	threads := t.SubdomainThreads
	if threads <= 0 {
		threads = 100
	}
	tags := strings.Join(t.Tags, ",")
	extra := make([]struct {
		ip     string
		domain string
	}, 0, 64)
	found := 0
	for idx, d := range domains {
		if ctx.Err() != nil {
			break
		}
		a.publishEnvelope(t.TaskID, "log", map[string]any{
			"message": fmt.Sprintf("[subdomain] brute forcing %s (threads=%d, max=%d)", d, threads, t.SubdomainMax),
		})
		res, err := scanner.EnumerateSubdomains(ctx, d, t.SubdomainWords, threads, t.SubdomainMax, func(sr scanner.SubdomainResult) {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("[subdomain] %s -> %s", sr.Subdomain, sr.IP),
			})
			hash := fmt.Sprintf("%x", md5.Sum([]byte(sr.IP+"|"+sr.Subdomain)))
			ctxJSON, _ := json.Marshal(map[string]any{
				"engine": "nextassets",
				"kind":   "subdomain",
				"parent": d,
				"ip":     sr.IP,
			})
			asset := model.Asset{
				Domain:  sr.Subdomain,
				IP:      sr.IP,
				Tags:    tags,
				Hash:    hash,
				Context: string(ctxJSON),
				Status:  1,
			}
			a.publishEnvelope(t.TaskID, "asset", asset)
		})
		if err != nil && ctx.Err() == nil {
			a.publishEnvelope(t.TaskID, "log", map[string]any{
				"message": fmt.Sprintf("[subdomain] %s enumeration stopped: %v", d, err),
			})
		}
		found += len(res)
		for _, sr := range res {
			extra = append(extra, struct {
				ip     string
				domain string
			}{ip: sr.IP, domain: sr.Subdomain})
		}
		a.publishProgress(t, idx+1, len(domains), cfg)
	}
	return extra, found, nil
}

func (a *Agent) publishEnvelope(taskID int64, envType string, data any) {
	payload, err := buildEnvelope(a.signKey, envType, taskID, a.nodeID, time.Now().UTC().Format(time.RFC3339Nano), a.attemptOf(taskID), data)
	if err != nil {
		log.Printf("[agent] failed to serialize envelope (type=%s): %v", envType, err)
		return
	}
	subj := scanResultsSubject(a.nodeID, taskID)
	if _, err := a.js.PublishAsync(subj, payload); err != nil {
		log.Printf("[agent] failed to publish %s envelope: %v", envType, err)
	}
}

func (a *Agent) publishStatus(t *Task, done, total int) {
	a.publishProgress(t, done, total, defaultEngineRunConfig())
}

func (a *Agent) publishProgress(t *Task, done, total int, cfg engineRunConfig) {
	done += t.skipped
	total += t.skipped
	span := cfg.progressSpan
	if span <= 0 {
		span = 100
	}
	base := cfg.progressBase
	if base < 0 {
		base = 0
	}
	pct := base
	if total > 0 {
		pct = base + done*span/total
	}
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	a.publishEnvelope(t.TaskID, "status", map[string]any{
		"state":    "running",
		"status":   "running",
		"progress": pct,
		"total":    total,
	})
}

func expandTargets(targets []string) ([]struct {
	ip     string
	domain string
}, error) {
	var out []struct {
		ip     string
		domain string
	}
	for _, raw := range targets {
		t := strings.TrimSpace(raw)
		if t == "" {
			continue
		}
		if strings.HasPrefix(strings.ToLower(t), "http://") || strings.HasPrefix(strings.ToLower(t), "https://") {
			u, err := url.Parse(t)
			if err != nil || u.Hostname() == "" {
				log.Printf("[agent] cannot parse URL target %s: %v", t, err)
				continue
			}
			host := u.Hostname()
			if ip := net.ParseIP(host); ip != nil {
				out = append(out, struct {
					ip     string
					domain string
				}{ip: ip.String()})
				continue
			}
			ips, err := net.LookupHost(host)
			if err != nil || len(ips) == 0 {
				log.Printf("[agent] cannot resolve URL host %s: %v", host, err)
				continue
			}
			for _, ip := range ips {
				out = append(out, struct {
					ip     string
					domain string
				}{ip: ip, domain: host})
			}
			continue
		}
		if net.ParseIP(t) != nil {
			out = append(out, struct {
				ip     string
				domain string
			}{ip: t})
			continue
		}

		if strings.Contains(t, "/") {
			ips, err := utils.ExpandCIDR(t)
			if err != nil {
				return nil, fmt.Errorf("invalid CIDR %s: %w", t, err)
			}
			for _, ip := range ips {
				out = append(out, struct {
					ip     string
					domain string
				}{ip: ip})
			}
			continue
		}

		ips, err := net.LookupHost(t)
		if err != nil || len(ips) == 0 {
			log.Printf("[agent] cannot resolve domain %s: %v", t, err)
			continue
		}
		for _, ip := range ips {
			out = append(out, struct {
				ip     string
				domain string
			}{ip: ip, domain: t})
		}
	}
	return out, nil
}

func (a *Agent) runNextAssetsEngine(ctx context.Context, t *Task, cancelCh chan struct{},
	targets []struct {
		ip     string
		domain string
	}, total int, tags string, cfg engineRunConfig) (string, error) {

	portSpec := t.Ports
	if portSpec == "" {
		portSpec = config.WebPorts
	}
	ports, err := scanner.ParsePorts(portSpec)
	if err != nil {
		return "", fmt.Errorf("invalid port parameter: %w", err)
	}
	threads := t.Threads
	if threads <= 0 {
		threads = 200
	}
	hostWorkers := threads / 100
	if hostWorkers < 1 {
		hostWorkers = 1
	}
	if hostWorkers > 8 {
		hostWorkers = 8
	}
	if hostWorkers > total {
		hostWorkers = total
	}

	sink := newNATSSink(a.js, t.TaskID, a.nodeID, a.signKey, t.Attempt)
	closed := false
	defer func() {
		if !closed {
			sink.Close()
		}
	}()

	log.Printf("[agent] task %d using the nextassets engine, targets: %d", t.TaskID, total)
	sink.Log(fmt.Sprintf("engine=nextassets, targets=%d, ports=%d, threads=%d, host_workers=%d, screenshot=%v, dir_scan=%v, crawl=%v",
		total, len(ports), threads, hostWorkers, t.Screenshot, t.DirScan, t.Crawl))
	a.publishProgress(t, 0, total, cfg)

	var (
		mu       sync.Mutex
		done     int
		failures int
		lastErr  error
		wg       sync.WaitGroup
	)
	jobs := make(chan int)
	for w := 0; w < hostWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				tgt := targets[i]
				sink.Log(fmt.Sprintf("[%d/%d] scanning %s", i+1, total, displayTarget(tgt.ip, tgt.domain)))
				r, err := scanner.ScanHost(ctx, sink, tgt.ip, scanner.Options{
					Ports:      ports,
					Threads:    threads,
					Tags:       tags,
					Domain:     tgt.domain,
					Screenshot: t.Screenshot,
					DirScan:    t.DirScan,
					Crawl:      t.Crawl,
				})
				mu.Lock()
				done++
				n := done
				if err != nil && ctx.Err() == nil {
					failures++
					lastErr = err
				}
				mu.Unlock()
				if err != nil && ctx.Err() == nil {
					sink.Log(fmt.Sprintf("scan of %s failed: %v", tgt.ip, err))
				}
				if ctx.Err() == nil && cfg.emitCheckpoint {
					sink.Checkpoint(targetKey(tgt.ip, tgt.domain))
				}
				if err == nil {
					sink.Log(fmt.Sprintf("[%d/%d] %s done: %d open ports, %d assets, %d findings", n, total, tgt.ip, r.OpenPorts, r.Assets, r.Vulns))
				}
				a.publishProgress(t, n, total, cfg)
			}
		}()
	}
feed:
	for i := range targets {
		select {
		case jobs <- i:
		case <-ctx.Done():
			break feed
		}
	}
	close(jobs)
	wg.Wait()

	if err := ctx.Err(); err != nil {
		if isCancelled(cancelCh) {
			return "", fmt.Errorf("cancelled")
		}
		return "", fmt.Errorf("task timed out: %w", err)
	}

	sink.Close()
	closed = true
	summary := fmt.Sprintf("engine=nextassets: scanned %d targets, found %d assets, %d vulns, %d failed", total, sink.assetCount(), sink.vulnCount(), failures)
	if failures == total {
		return summary, fmt.Errorf("all %d targets failed: %v", total, lastErr)
	}
	if cfg.emitDone {
		a.publishEnvelope(t.TaskID, "done", map[string]any{"summary": summary})
	}
	return summary, nil
}

func displayTarget(ip, domain string) string {
	if domain != "" {
		return domain + " (" + ip + ")"
	}
	return ip
}

func isCancelled(cancelCh chan struct{}) bool {
	select {
	case <-cancelCh:
		return true
	default:
		return false
	}
}

func targetKey(ip, domain string) string {
	if domain != "" {
		return domain + "@" + ip
	}
	return ip
}
