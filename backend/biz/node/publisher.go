package node

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	data "github.com/Gh0xE9/NextAssets/backend/db"
	"github.com/nats-io/nats.go/jetstream"
	"gorm.io/gorm"
)

type TaskRequest struct {
	Name       string            `json:"name"`
	Slice      bool              `json:"slice"`
	Targets    []string          `json:"targets" binding:"required,min=1"`
	Ports      string            `json:"ports"`
	Threads    int               `json:"threads"`
	Brute      bool              `json:"brute"`
	Tags       []string          `json:"tags"`
	Screenshot bool              `json:"screenshot"`
	DirScan    bool              `json:"dir_scan"`
	Crawl      bool              `json:"crawl"`
	TimeoutSec int               `json:"timeout_sec"`
	NodeID     *uint             `json:"node_id"`
	NodeIDs    []uint            `json:"node_ids"`
	ProjectID  *uint             `json:"project_id"`
	Engine     string            `json:"engine"`
	FscanOpts  map[string]string `json:"fscan_opts"`
}

type taskPayload struct {
	TaskID     uint              `json:"task_id"`
	Name       string            `json:"name,omitempty"`
	NodeID     uint              `json:"node_id"`
	Targets    []string          `json:"targets"`
	Ports      string            `json:"ports"`
	Threads    int               `json:"threads"`
	Brute      bool              `json:"brute"`
	Tags       []string          `json:"tags"`
	Screenshot bool              `json:"screenshot"`
	DirScan    bool              `json:"dir_scan"`
	Crawl      bool              `json:"crawl"`
	TimeoutSec int               `json:"timeout_sec"`
	Engine     string            `json:"engine,omitempty"`
	FscanOpts  map[string]string `json:"fscan_opts,omitempty"`
	Attempt    int               `json:"attempt,omitempty"`
	Skip       []string          `json:"skip,omitempty"`
}

type Publisher struct {
	db *gorm.DB
	js jetstream.JetStream
}

func NewPublisher(db *gorm.DB, js jetstream.JetStream) *Publisher {
	return &Publisher{db: db, js: js}
}

func (p *Publisher) jetstreamJS() jetstream.JetStream {
	if p.js != nil {
		return p.js
	}
	return data.JS()
}

func (p *Publisher) pickNode(nodeID *uint) (*ScannerNode, error) {
	var n ScannerNode
	if nodeID != nil {
		if err := p.db.First(&n, *nodeID).Error; err != nil {
			return nil, fmt.Errorf("node not found: %v", err)
		}
		if n.Status != "online" {
			return nil, fmt.Errorf("node %s is offline", n.Name)
		}
		return &n, nil
	}
	if err := p.db.Where("status = ?", "online").Order("id ASC").First(&n).Error; err != nil {
		return nil, fmt.Errorf("no online node available")
	}
	return &n, nil
}

func incIP(ip net.IP) {
	for i := len(ip) - 1; i >= 0; i-- {
		ip[i]++
		if ip[i] > 0 {
			break
		}
	}
}

func (p *Publisher) CreateTaskSliced(req *TaskRequest) ([]*ScanTask, error) {
	var nodes []ScannerNode
	q := p.db.Where("status = ?", "online").Order("id ASC")
	if len(req.NodeIDs) > 0 {
		q = q.Where("id IN ?", req.NodeIDs)
	}
	if err := q.Find(&nodes).Error; err != nil || len(nodes) == 0 {
		return nil, fmt.Errorf("no online node available")
	}
	if req.Engine == "" {
		req.Engine = "nextassets"
	}

	created := make([]*ScanTask, 0, len(nodes))

	expand := []string{}
	for _, tgt := range req.Targets {
		if strings.Contains(tgt, "/") {
			if _, ipNet, err := net.ParseCIDR(tgt); err == nil {
				ones, bits := ipNet.Mask.Size()
				if bits == 32 && ones >= 24 {
					for ip := ipNet.IP.Mask(ipNet.Mask); ipNet.Contains(ip); incIP(ip) {
						expand = append(expand, ip.String())
					}
					continue
				}
			}
		}
		expand = append(expand, tgt)
	}
	shards := make([][]string, len(nodes))
	for i, tgt := range expand {
		shards[i%len(nodes)] = append(shards[i%len(nodes)], tgt)
	}
	shardCount := 0
	for i := range nodes {
		if len(shards[i]) == 0 {
			continue
		}
		shardCount++
	}
	if shardCount < 2 {

		t, err := p.CreateTask(req)
		if err != nil {
			return nil, err
		}
		return []*ScanTask{t}, nil
	}
	idx := 0
	for i, n := range nodes {
		if len(shards[i]) == 0 {
			continue
		}
		idx++
		sub := *req
		sub.Targets = shards[i]
		sub.NodeID = &nodes[i].ID
		sub.Name = fmt.Sprintf("%s [shard %d/%d @%s]", req.Name, idx, shardCount, n.Name)
		t, err := p.CreateTask(&sub)
		if err != nil {
			return created, fmt.Errorf("shard %d dispatch failed: %v", idx, err)
		}
		created = append(created, t)
	}
	return created, nil
}

func (p *Publisher) CreateTask(req *TaskRequest) (*ScanTask, error) {
	node, err := p.pickNode(req.NodeID)
	if err != nil {
		return nil, err
	}

	if req.ProjectID != nil {
		var cnt int64
		if err := p.db.Model(&Project{}).Where("id = ?", *req.ProjectID).Count(&cnt).Error; err != nil || cnt == 0 {
			return nil, fmt.Errorf("Project not found")
		}
	}

	engine := req.Engine
	if engine == "" {
		engine = "nextassets"
	}

	params := TaskParams{
		Ports:      req.Ports,
		Threads:    req.Threads,
		Brute:      req.Brute,
		Tags:       req.Tags,
		Screenshot: req.Screenshot,
		DirScan:    req.DirScan,
		Crawl:      req.Crawl,
		TimeoutSec: req.TimeoutSec,
		Engine:     engine,
		FscanOpts:  req.FscanOpts,
	}
	paramsJSON, _ := json.Marshal(params)
	targetsJSON, _ := json.Marshal(req.Targets)

	task := &ScanTask{
		Name:      req.Name,
		NodeID:    &node.ID,
		ProjectID: req.ProjectID,
		Engine:    engine,
		Targets:   string(targetsJSON),
		Params:    string(paramsJSON),
		Status:    "pending",
	}
	if err := p.db.Create(task).Error; err != nil {
		return nil, fmt.Errorf("failed to create task: %v", err)
	}

	payload := taskPayload{
		TaskID:     task.ID,
		Name:       req.Name,
		NodeID:     node.ID,
		Targets:    req.Targets,
		Ports:      req.Ports,
		Threads:    req.Threads,
		Brute:      req.Brute,
		Tags:       req.Tags,
		Screenshot: req.Screenshot,
		DirScan:    req.DirScan,
		Crawl:      req.Crawl,
		TimeoutSec: req.TimeoutSec,
		Engine:     engine,
		FscanOpts:  req.FscanOpts,
		Attempt:    1,
	}
	data, _ := json.Marshal(payload)

	js := p.jetstreamJS()
	if js == nil {
		return nil, fmt.Errorf("NATS is not connected; task %d stays pending", task.ID)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := js.Publish(ctx, fmt.Sprintf("scan.tasks.%d", node.ID), data); err != nil {
		return nil, fmt.Errorf("failed to dispatch task to node: %v", err)
	}

	if err := p.db.Model(task).Update("status", "dispatched").Error; err != nil {
		log.Printf("failed to mark task %d as dispatched: %v", task.ID, err)
	}
	task.Status = "dispatched"
	return task, nil
}

func (p *Publisher) CancelTask(id uint) (*ScanTask, error) {
	var task ScanTask
	if err := p.db.First(&task, id).Error; err != nil {
		return nil, fmt.Errorf("Task not found")
	}
	if task.Status == "completed" || task.Status == "cancelled" {
		return &task, fmt.Errorf("task is already in final state %s", task.Status)
	}

	nc := data.NATSConn()
	if nc == nil {
		return nil, fmt.Errorf("NATS is not connected")
	}
	if err := nc.Publish(CancelSubject(task.NodeID, task.ID), []byte(fmt.Sprintf(`{"task_id":%d}`, task.ID))); err != nil {
		return nil, fmt.Errorf("failed to publish cancel message: %v", err)
	}
	if err := p.db.Model(&task).Updates(map[string]interface{}{"status": "cancelled"}).Error; err != nil {
		return nil, err
	}
	task.Status = "cancelled"
	return &task, nil
}

func computeAssetHash(a *model.Asset) string {
	if a.Hash != "" {
		return a.Hash
	}
	key := a.IP + "|" + a.Domain
	return fmt.Sprintf("%x", md5.Sum([]byte(key)))
}
