package agent

import (
	"encoding/json"
	"fmt"
	"log"
	"math"
	"net"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nats-io/nats.go"
)

const (
	version                   = "1.2.0"
	heartbeatInterval         = 15 * time.Second
	defaultTaskTimeout        = 24 * time.Hour
	defaultMaxConcurrentTasks = 4
)

type Task struct {
	TaskID     int64    `json:"task_id"`
	NodeID     int64    `json:"node_id"`
	Targets    []string `json:"targets"`
	Ports      string   `json:"ports"`
	Threads    int      `json:"threads"`
	Brute      bool     `json:"brute"`
	POC        bool     `json:"poc,omitempty"`
	Tags       []string `json:"tags"`
	Screenshot bool     `json:"screenshot"`
	DirScan    bool     `json:"dir_scan,omitempty"`
	Crawl      bool     `json:"crawl,omitempty"`
	Attempt    int      `json:"attempt,omitempty"`
	Skip       []string `json:"skip,omitempty"`

	skipped    int
	TimeoutSec int            `json:"timeout_sec"`
	Engine     string         `json:"engine,omitempty"`
	Engines    []string       `json:"engines,omitempty"`
	FscanOpts  map[string]any `json:"fscan_opts,omitempty"`

	SubdomainBrute   bool         `json:"subdomain_brute,omitempty"`
	SubdomainMax     int          `json:"subdomain_max,omitempty"`
	SubdomainThreads int          `json:"subdomain_threads,omitempty"`
	SubdomainWords   []string     `json:"subdomain_words,omitempty"`
	FPRules          []fpRuleWire `json:"fingerprint_rules,omitempty"`

	NucleiTemplates []nucleiTpl `json:"nuclei_templates,omitempty"`
}

// fpRuleWire mirrors backend/biz/fingerprint.Wire.
type fpRuleWire struct {
	ID        uint   `json:"id"`
	Name      string `json:"name"`
	Category  string `json:"category,omitempty"`
	Header    string `json:"header,omitempty"`
	HeaderRe  string `json:"header_re,omitempty"`
	BodyRe    string `json:"body_re,omitempty"`
	TitleRe   string `json:"title_re,omitempty"`
	IconHash  string `json:"icon_hash,omitempty"`
	VersionRe string `json:"version_re,omitempty"`
}

type Envelope struct {
	Type    string          `json:"type"`
	TaskID  int64           `json:"task_id"`
	NodeID  int64           `json:"node_id"`
	Attempt int             `json:"attempt,omitempty"`
	Ts      string          `json:"ts"`
	Data    json.RawMessage `json:"data"`
	Sig     string          `json:"sig"`
}

type Heartbeat struct {
	NodeID      int64    `json:"node_id"`
	Hostname    string   `json:"hostname"`
	Version     string   `json:"version"`
	IP          string   `json:"ip"`
	ActiveTasks int      `json:"active_tasks"`
	MaxTasks    int      `json:"max_tasks"`
	Engines     string   `json:"engines"`
	Tasks       []string `json:"tasks,omitempty"`
	Ts          string   `json:"ts"`
	Sig         string   `json:"sig"`
}

type Agent struct {
	nodeID     int64
	nodeToken  string
	signKey    []byte
	maxTasks   int
	hostname   string
	outboundIP string

	nc *nats.Conn
	js nats.JetStream

	activeTasks atomic.Int64

	cancelMu    sync.Mutex
	cancelledMu sync.RWMutex
	cancelled   map[uint64]int
	cancelRegs  map[int64]*taskCtl

	attemptMu sync.Mutex
	attempts  map[int64]int
}

func Run() error {
	a := &Agent{
		nodeToken:  os.Getenv("NEXTASSETS_NODE_TOKEN"),
		cancelled:  make(map[uint64]int),
		cancelRegs: make(map[int64]*taskCtl),
		attempts:   make(map[int64]int),
		hostname:   hostname(),
	}

	nodeIDStr := os.Getenv("NEXTASSETS_NODE_ID")
	if nodeIDStr == "" {
		return fmt.Errorf("agent mode requires the NEXTASSETS_NODE_ID environment variable")
	}
	id, err := strconv.ParseInt(nodeIDStr, 10, 64)
	if err != nil {
		return fmt.Errorf("NEXTASSETS_NODE_ID must be a number: %w", err)
	}
	a.nodeID = id
	if a.nodeToken == "" {
		return fmt.Errorf("agent mode requires the NEXTASSETS_NODE_TOKEN environment variable")
	}
	a.signKey = signingKey(a.nodeToken)
	a.outboundIP = outboundIP()

	url := os.Getenv("NEXTASSETS_NATS_URL")
	if url == "" {
		url = "nats://127.0.0.1:4222"
	}

	opts := []nats.Option{
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2 * time.Second),
		nats.ReconnectJitter(1*time.Second, 5*time.Second),
		nats.ReconnectErrHandler(func(c *nats.Conn, e error) {
			log.Printf("[agent] NATS reconnecting: %v", e)
		}),
	}

	opts = append(opts, nats.CustomInboxPrefix(fmt.Sprintf("_INBOX_node%d", a.nodeID)), nats.Name(fmt.Sprintf("scanner-node-%d", a.nodeID)))
	if token := os.Getenv("NEXTASSETS_NATS_TOKEN"); token != "" {
		opts = append(opts, nats.Token(token))
	} else {
		opts = append(opts, nats.UserInfo(fmt.Sprintf("node-%d", a.nodeID), a.nodeToken))
	}

	backoff := time.Second
	for attempt := 1; ; attempt++ {
		nc, err := nats.Connect(url, opts...)
		if err == nil {
			a.nc = nc
			break
		}
		log.Printf("[agent] NATS connection failed (%v); retrying in %v", err, backoff)
		if attempt%3 == 0 {
			backoff *= 2
			if backoff > 30*time.Second {
				backoff = 30 * time.Second
			}
		}
		time.Sleep(backoff)
	}
	log.Printf("[agent] connected to NATS: %s (node_id=%d)", url, a.nodeID)

	js, err := a.nc.JetStream()
	if err != nil {
		return fmt.Errorf("failed to create the JetStream context: %w", err)
	}
	a.js = js

	if _, err := a.nc.Subscribe(fmt.Sprintf("scan.cancel.%d.*", a.nodeID), func(m *nats.Msg) {
		parts := strings.Split(m.Subject, ".")
		if len(parts) != 4 {
			return
		}
		taskID, err := strconv.ParseInt(parts[3], 10, 64)
		if err != nil {
			return
		}
		var ctl struct {
			Action  string `json:"action"`
			Attempt int    `json:"attempt"`
		}
		_ = json.Unmarshal(m.Data, &ctl)
		if ctl.Action == "" {
			ctl.Action = "cancel"
		}
		upTo := ctl.Attempt
		if ctl.Action == "cancel" || upTo <= 0 {
			upTo = math.MaxInt32
		}
		a.cancelledMu.Lock()
		if upTo > a.cancelled[uint64(taskID)] {
			a.cancelled[uint64(taskID)] = upTo
		}
		a.cancelledMu.Unlock()
		a.cancelMu.Lock()
		if reg, ok := a.cancelRegs[taskID]; ok && reg.attempt <= upTo {
			if reg.stop(ctl.Action) {
				log.Printf("[agent] task %d (attempt %d) received %s", taskID, reg.attempt, ctl.Action)
			}
		}
		a.cancelMu.Unlock()
	}); err != nil {
		return fmt.Errorf("failed to subscribe to the cancel subject: %w", err)
	}

	taskSubj := fmt.Sprintf("scan.tasks.%d", a.nodeID)
	durable := fmt.Sprintf("scanner-node-%d", a.nodeID)

	if err := js.DeleteConsumer("SCAN_TASKS", durable); err == nil {
		log.Printf("[agent] recreated durable consumer %s (unfinished tasks will be redelivered)", durable)
	}
	maxTasks := defaultMaxConcurrentTasks
	if v := os.Getenv("NEXTASSETS_MAX_TASKS"); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n > 0 && n <= 64 {
			maxTasks = n
		}
	}
	a.maxTasks = maxTasks
	sem := make(chan struct{}, maxTasks)
	if _, err := js.Subscribe(taskSubj, func(m *nats.Msg) {

		var probe struct {
			TaskID  uint64 `json:"task_id"`
			Attempt int    `json:"attempt"`
		}
		if json.Unmarshal(m.Data, &probe) == nil && probe.TaskID > 0 {
			if probe.Attempt <= 0 {
				probe.Attempt = 1
			}
			if a.isStopped(probe.TaskID, probe.Attempt) {
				log.Printf("[agent] task %d (attempt %d) cancelled or paused; skipping", probe.TaskID, probe.Attempt)
				_ = m.Ack()
				return
			}
			log.Printf("[agent] received task %d (waiting for a free slot)", probe.TaskID)
		}

		acquired := false
		for !acquired {
			if a.isStopped(probe.TaskID, probe.Attempt) {
				log.Printf("[agent] task %d cancelled or paused while waiting for a slot; skipping", probe.TaskID)
				_ = m.Ack()
				return
			}
			select {
			case sem <- struct{}{}:
				acquired = true
			case <-time.After(2 * time.Second):
			}
		}
		defer func() { <-sem }()
		if r := recover(); r != nil {
			log.Printf("[agent] task handler panic: %v", r)
		}
		a.handleTaskMessage(m)
	}, nats.Durable(durable), nats.ManualAck(), nats.AckWait(30*time.Minute)); err != nil {
		return fmt.Errorf("failed to subscribe to task subject %s: %w", taskSubj, err)
	}
	log.Printf("[agent] subscribed to task subject: %s (durable=%s)", taskSubj, durable)

	go a.heartbeatLoop()

	select {}
}

func hostname() string {
	h, err := os.Hostname()
	if err != nil {
		return "unknown"
	}
	return h
}

func outboundIP() string {
	if v := os.Getenv("NEXTASSETS_NODE_IP"); v != "" {
		return v
	}
	conn, err := net.Dial("udp", "8.8.8.8:80")
	if err != nil {
		return ""
	}
	defer conn.Close()
	return conn.LocalAddr().(*net.UDPAddr).IP.String()
}

func (a *Agent) heartbeatLoop() {
	ticker := time.NewTicker(heartbeatInterval)
	defer ticker.Stop()
	a.publishHeartbeat()
	for range ticker.C {
		a.publishHeartbeat()
	}
}

func (a *Agent) publishHeartbeat() {
	hb := Heartbeat{
		NodeID:      a.nodeID,
		Hostname:    a.hostname,
		Version:     version,
		IP:          a.outboundIP,
		ActiveTasks: int(a.activeTasks.Load()),
		MaxTasks:    a.maxTasks,
		Engines:     "nextassets,fscan",
		Tasks:       a.runningTasks(),
		Ts:          time.Now().UTC().Format(time.RFC3339),
	}
	hb.Sig = sign(a.signKey, heartbeatSigningString(&hb))
	payload, _ := json.Marshal(hb)
	subj := fmt.Sprintf("nodes.heartbeat.%d", a.nodeID)
	if _, err := a.js.PublishAsync(subj, payload); err != nil {
		log.Printf("[agent] heartbeat publish failed: %v", err)
	}
}

func (a *Agent) handleTaskMessage(m *nats.Msg) {

	_ = m.Ack()
	var t Task
	if err := json.Unmarshal(m.Data, &t); err != nil {
		log.Printf("[agent] failed to parse task: %v", err)
		return
	}

	if t.NodeID == 0 {
		t.NodeID = a.nodeID
	}
	if t.Attempt <= 0 {
		t.Attempt = 1
	}

	log.Printf("[agent] received task %d (attempt=%d targets=%v skip=%d engine=%s)", t.TaskID, t.Attempt, t.Targets, len(t.Skip), t.Engine)

	reg := &taskCtl{ch: make(chan struct{}), attempt: t.Attempt}
	a.cancelMu.Lock()
	a.cancelRegs[t.TaskID] = reg
	a.cancelMu.Unlock()
	a.setAttempt(t.TaskID, t.Attempt)
	a.activeTasks.Add(1)

	var execErr error
	func() {
		defer func() {
			a.cancelMu.Lock()
			if a.cancelRegs[t.TaskID] == reg {
				delete(a.cancelRegs, t.TaskID)
			}
			a.cancelMu.Unlock()
			a.activeTasks.Add(-1)
		}()
		execErr = a.executeTask(&t, reg.ch)
	}()

	switch reg.reason() {
	case "pause":
		log.Printf("[agent] task %d paused", t.TaskID)
		a.publishEnvelope(t.TaskID, "paused", map[string]any{"message": "Task paused; completed targets saved to the checkpoint"})
	case "supersede":
		log.Printf("[agent] task %d attempt %d superseded by a newer attempt; stopping", t.TaskID, t.Attempt)
	default:
		if execErr != nil {
			log.Printf("[agent] task %d failed: %v", t.TaskID, execErr)
			a.publishEnvelope(t.TaskID, "error", map[string]any{"message": execErr.Error()})
		}
	}
}

type taskCtl struct {
	ch      chan struct{}
	attempt int
	mu      sync.Mutex
	why     string
}

func (c *taskCtl) stop(why string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.why != "" {
		return false
	}
	c.why = why
	close(c.ch)
	return true
}

func (c *taskCtl) reason() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.why
}

func (a *Agent) isStopped(taskID uint64, attempt int) bool {
	a.cancelledMu.RLock()
	defer a.cancelledMu.RUnlock()
	return attempt <= a.cancelled[taskID]
}

func (a *Agent) runningTasks() []string {
	a.cancelMu.Lock()
	defer a.cancelMu.Unlock()
	out := make([]string, 0, len(a.cancelRegs))
	for id, r := range a.cancelRegs {
		out = append(out, fmt.Sprintf("%d:%d", id, r.attempt))
	}
	sort.Strings(out)
	return out
}

func (a *Agent) setAttempt(taskID int64, attempt int) {
	a.attemptMu.Lock()
	a.attempts[taskID] = attempt
	a.attemptMu.Unlock()
}

func (a *Agent) attemptOf(taskID int64) int {
	a.attemptMu.Lock()
	defer a.attemptMu.Unlock()
	return a.attempts[taskID]
}
