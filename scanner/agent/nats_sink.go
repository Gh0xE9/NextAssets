package agent

import (
	"fmt"
	"log"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/scanner/biz/model"

	"github.com/nats-io/nats.go"
)

const (
	flushBatchSize = 20
	flushInterval  = 500 * time.Millisecond
)

// natsSink 实现 scanner.Sink：将扫描结果打包为信封，
// 小消息批量缓冲，异步发布到 scan.results.<node_id>.<task_id>。
type natsSink struct {
	js      nats.JetStream
	subject string
	taskID  int64
	nodeID  int64
	attempt int
	key     []byte

	mu       sync.Mutex
	batch    [][]byte
	assets   int
	vulns    int
	closed   bool
	flushCh  chan struct{}
	stopCh   chan struct{}
	doneOnce sync.Once
}

func newNATSSink(js nats.JetStream, taskID, nodeID int64, key []byte, attempt int) *natsSink {
	s := &natsSink{
		js:      js,
		key:     key,
		subject: scanResultsSubject(nodeID, taskID),
		taskID:  taskID,
		nodeID:  nodeID,
		attempt: attempt,
		flushCh: make(chan struct{}, 1),
		stopCh:  make(chan struct{}),
	}
	go s.flushLoop()
	return s
}

// scanResultsSubject 结果主题带节点 ID:节点级 NATS 凭据只允许发布 scan.results.<自己>.>
func scanResultsSubject(nodeID, taskID int64) string {
	return fmt.Sprintf("scan.results.%d.%d", nodeID, taskID)
}

func (s *natsSink) enqueue(envType string, data any) {
	payload, err := buildEnvelope(s.key, envType, s.taskID, s.nodeID, time.Now().UTC().Format(time.RFC3339Nano), s.attempt, data)
	if err != nil {
		log.Printf("[agent] failed to serialize envelope (type=%s): %v", envType, err)
		return
	}
	s.mu.Lock()
	s.batch = append(s.batch, payload)
	full := len(s.batch) >= flushBatchSize
	s.mu.Unlock()
	if full {
		s.kick()
	}
}

func (s *natsSink) kick() {
	select {
	case s.flushCh <- struct{}{}:
	default:
	}
}

// flushLoop 后台刷新协程：批量异步发布。
func (s *natsSink) flushLoop() {
	ticker := time.NewTicker(flushInterval)
	defer ticker.Stop()
	for {
		select {
		case <-s.flushCh:
		case <-ticker.C:
		case <-s.stopCh:
			return
		}
		s.flush()
	}
}

func (s *natsSink) flush() {
	s.mu.Lock()
	if len(s.batch) == 0 {
		s.mu.Unlock()
		return
	}
	batch := s.batch
	s.batch = nil
	s.mu.Unlock()

	for _, payload := range batch {
		// 异步发布；发布失败仅记录（平台可用心跳/重扫弥补）
		if _, err := s.js.PublishAsync(s.subject, payload); err != nil {
			log.Printf("[agent] publish to %s failed: %v", s.subject, err)
		}
	}
}

// Close 停止flush循环并把剩余缓冲发出。
func (s *natsSink) Close() {
	s.doneOnce.Do(func() {
		close(s.stopCh)
		s.flush()
	})
}

func (s *natsSink) Asset(a model.Asset) error {
	s.mu.Lock()
	s.assets++
	s.mu.Unlock()
	s.enqueue("asset", a)
	return nil
}

func (s *natsSink) Vuln(v model.Vuln) error {
	s.mu.Lock()
	s.vulns++
	s.mu.Unlock()
	s.enqueue("vuln", v)
	return nil
}

func (s *natsSink) Log(msg string) error {
	s.enqueue("log", map[string]any{"message": msg})
	return nil
}

func (s *natsSink) assetCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.assets
}

func (s *natsSink) vulnCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.vulns
}

// Checkpoint 记录一个已完成的目标(与资产走同一有序批次,平台收到断点时该目标的结果已在前面)
func (s *natsSink) Checkpoint(key string) {
	s.enqueue("checkpoint", map[string]any{"key": key})
}
