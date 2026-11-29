package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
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
	total := len(targets)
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
		return fmt.Errorf("未知引擎: %s", engine)
	}
}

func (a *Agent) publishEnvelope(taskID int64, envType string, data any) {
	env := Envelope{
		Type:   envType,
		TaskID: taskID,
		NodeID: a.nodeID,
		Ts:     time.Now().Format(time.RFC3339),
		Data:   data,
	}
	subj := scanResultsSubject(taskID)
	payload, _ := json.Marshal(env)
	if _, err := a.js.PublishAsync(subj, payload); err != nil {
		log.Printf("[agent] 发布 %s 信封失败: %v", envType, err)
	}
}

func (a *Agent) publishStatus(t *Task, done, total int) {
	// 契约:progress 为 0-100 的百分比
	pct := 0
	if total > 0 {
		pct = done * 100 / total
		if pct > 100 {
			pct = 100
		}
	}
	a.publishEnvelope(t.TaskID, "status", map[string]any{
		"status":   "running",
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
				return nil, fmt.Errorf("CIDR解析失败 %s: %w", t, err)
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
			log.Printf("[agent] 无法解析域名 %s: %v", t, err)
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

// runNextAssetsEngine 使用内置扫描管线（端口扫描/HTTP探测/截图/GeoIP）执行任务。
func (a *Agent) runNextAssetsEngine(ctx context.Context, t *Task, cancelCh chan struct{},
	targets []struct {
		ip     string
		domain string
	}, total int, tags string) error {

	// 截图开关
	scanner.ScreenshotEnabled = t.Screenshot

	sink := newNATSSink(a.js, t.TaskID, a.nodeID)
	defer sink.Close()

	log.Printf("[agent] 任务 %d 使用 nextassets 引擎，目标数: %d", t.TaskID, total)
	a.publishEnvelope(t.TaskID, "log", map[string]any{
		"message": fmt.Sprintf("engine=nextassets, targets=%d, ports=%s, threads=%d", total, t.Ports, t.Threads),
	})

	for i, tgt := range targets {
		if err := ctx.Err(); err != nil {
			if isCancelled(cancelCh) {
				return fmt.Errorf("cancelled")
			}
			return fmt.Errorf("任务超时: %w", err)
		}

		ports := t.Ports
		if ports == "" {
			ports = config.WebPorts
		}

		sink.Log(fmt.Sprintf("[%d/%d] 开始扫描 %s", i+1, total, tgt.ip))
		assets, err := scanner.ScanSingleWithSink(sink, tgt.ip, tgt.domain, ports, tags)
		if err != nil {
			log.Printf("[agent] 扫描目标 %s 失败: %v", tgt.ip, err)
			sink.Log(fmt.Sprintf("扫描目标 %s 失败: %v", tgt.ip, err))
		}

		sink.Log(fmt.Sprintf("[%d/%d] %s 完成,发现 %d 项", i+1, total, tgt.ip, assets))
		a.publishStatus(t, i+1, total)
		_ = assets
	}

	a.publishEnvelope(t.TaskID, "done", map[string]any{
		"summary": fmt.Sprintf("scanned %d targets, found %d assets", total, sink.assetCount()),
	})
	return nil
}

func isCancelled(cancelCh chan struct{}) bool {
	select {
	case <-cancelCh:
		return true
	default:
		return false
	}
}
