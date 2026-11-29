package agent

import (
	"encoding/json"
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
// 小消息批量缓冲，异步发布到 scan.results.<task_id>。
type natsSink struct {
	js      nats.JetStream
	subject string
	taskID  int64
	nodeID  int64

	mu       sync.Mutex
	batch    [][]byte
	assets   int
	closed   bool
	flushCh  chan struct{}
	doneOnce sync.Once
}

func newNATSSink(js nats.JetStream, taskID, nodeID int64) *natsSink {
	s := &natsSink{
		js:      js,
		subject: scanResultsSubject(taskID),
		taskID:  taskID,
		nodeID:  nodeID,
		flushCh: make(chan struct{}, 1),
	}
	go s.flushLoop()
	return s
}

func scanResultsSubject(taskID int64) string {
	return fmt.Sprintf("scan.results.%d", taskID)
}

func (s *natsSink) enqueue(envType string, data any) {
	env := Envelope{
		Type:   envType,
		TaskID: s.taskID,
		NodeID: s.nodeID,
		Ts:     time.Now().Format(time.RFC3339),
		Data:   data,
	}
	payload, err := json.Marshal(env)
	if err != nil {
		log.Printf("[agent] 信封序列化失败(type=%s): %v", envType, err)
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
			log.Printf("[agent] 发布到 %s 失败: %v", s.subject, err)
		}
	}
}

// Close 停止flush循环并把剩余缓冲发出。
func (s *natsSink) Close() {
	s.doneOnce.Do(func() {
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
