package agent

import (
	"context"
	"fmt"
	"log"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/biz/scanner"
	"github.com/Gh0xE9/NextAssets/scanner/config"
	"github.com/Gh0xE9/NextAssets/scanner/utils"
)

const engineNextAssets = "nextassets"

// executeTask 按engine执行任务；cancelCh关闭时中止。
func (a *Agent) executeTask(t *Task, cancelCh chan struct{}) error {
	// timeout_sec <= 0(或不传)表示不限时:仅响应平台取消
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

	// 解析目标为 (ip, domain) 对
	targets, err := expandTargets(t.Targets)
	if err != nil {
		return err
	}
	// 断点续扫:跳过上次已完成的目标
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

	switch engine := t.Engine; {
	case engine == "" || engine == engineNextAssets:
		// fscan_opts 指定但engine缺省时，同样走fscan引擎
		if len(t.FscanOpts) > 0 {
			return a.runFscanEngine(ctx, t, cancelCh, targets, total)
		}
		return a.runNextAssetsEngine(ctx, t, cancelCh, targets, total, tags)
	case engine == "fscan":
		return a.runFscanEngine(ctx, t, cancelCh, targets, total)
	default:
		return fmt.Errorf("unknown engine: %s", engine)
	}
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
	// 契约:progress 为 0-100 的百分比
	done += t.skipped
	total += t.skipped
	pct := 0
	if total > 0 {
		pct = done * 100 / total
		if pct > 100 {
			pct = 100
		}
	}
	a.publishEnvelope(t.TaskID, "status", map[string]any{
		"state":    "running",
		"status":   "running", // 兼容旧版平台
		"progress": pct,
		"total":    total,
	})
}

// expandTargets 展开目标列表：IP/CIDR -> IP列表；域名 -> 解析出的IP(保留域名)。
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
		if net.ParseIP(t) != nil {
			out = append(out, struct {
				ip     string
				domain string
			}{ip: t})
			continue
		}
		// CIDR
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
		// 域名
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

// runNextAssetsEngine 使用内置扫描管线（端口发现/服务识别/HTTP 指纹/证书/截图/GeoIP）执行任务。
// 多个目标并发扫描(主机并发数随线程数自适应);全部目标失败时返回错误,任务记为失败。
func (a *Agent) runNextAssetsEngine(ctx context.Context, t *Task, cancelCh chan struct{},
	targets []struct {
		ip     string
		domain string
	}, total int, tags string) error {

	portSpec := t.Ports
	if portSpec == "" {
		portSpec = config.WebPorts
	}
	ports, err := scanner.ParsePorts(portSpec)
	if err != nil {
		return fmt.Errorf("invalid port parameter: %w", err)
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
	a.publishStatus(t, 0, total)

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
				if ctx.Err() == nil {
					// 目标已完整扫描(成功或明确失败),记录断点
					sink.Checkpoint(targetKey(tgt.ip, tgt.domain))
				}
				if err == nil {
					sink.Log(fmt.Sprintf("[%d/%d] %s done: %d open ports, %d assets, %d findings", n, total, tgt.ip, r.OpenPorts, r.Assets, r.Vulns))
				}
				a.publishStatus(t, n, total)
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
			return fmt.Errorf("cancelled")
		}
		return fmt.Errorf("task timed out: %w", err)
	}
	// 先把缓冲的资产/漏洞全部发出,再发 done,保证平台收到 done 时结果已齐
	sink.Close()
	closed = true
	if failures == total {
		return fmt.Errorf("all %d targets failed: %v", total, lastErr)
	}
	a.publishEnvelope(t.TaskID, "done", map[string]any{
		"summary": fmt.Sprintf("engine=nextassets: scanned %d targets, found %d assets, %d vulns, %d failed", total, sink.assetCount(), sink.vulnCount(), failures),
	})
	return nil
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

// targetKey 断点键:IP 目标用 IP,域名目标用 "域名@IP"
func targetKey(ip, domain string) string {
	if domain != "" {
		return domain + "@" + ip
	}
	return ip
}
