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

// TaskRequest 创建任务请求（API 层绑定）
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
	ProjectID  *uint             `json:"project_id"`
	Engine     string            `json:"engine"`
	FscanOpts  map[string]string `json:"fscan_opts"`
}

// taskPayload 下发给 agent 的任务 JSON（与 agent 契约一致）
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

// Publisher 任务发布服务
type Publisher struct {
	db *gorm.DB
	js jetstream.JetStream
}

func NewPublisher(db *gorm.DB, js jetstream.JetStream) *Publisher {
	return &Publisher{db: db, js: js}
}

// jetstreamJS 惰性获取 JetStream 句柄：NATS 是异步连接，main 启动时句柄可能尚未就绪
func (p *Publisher) jetstreamJS() jetstream.JetStream {
	if p.js != nil {
		return p.js
	}
	return data.JS()
}

// pickNode 选择节点：显式指定则校验在线，否则取第一个在线节点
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

// incIP IPv4 地址自增
func incIP(ip net.IP) {
	for i := len(ip) - 1; i >= 0; i-- {
		ip[i]++
		if ip[i] > 0 {
			break
		}
	}
}

// CreateTaskSliced 切片下发:把目标列表轮询切分给所有在线节点,
// 每个节点生成一个子任务(同名 + 分片序号),实现多引擎并行扫描。
func (p *Publisher) CreateTaskSliced(req *TaskRequest) ([]*ScanTask, error) {
	var nodes []ScannerNode
	if err := p.db.Where("status = ?", "online").Order("id ASC").Find(&nodes).Error; err != nil || len(nodes) == 0 {
		return nil, fmt.Errorf("no online node available")
	}
	if req.Engine == "" {
		req.Engine = "nextassets"
	}

	created := make([]*ScanTask, 0, len(nodes))
	// 目标切片:CIDR(/24 及更长)先展开为 IP 列表,其余原样;
	// 然后轮询分配给在线节点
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
		// 只有一个节点有目标:退化为单任务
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

// CreateTask 创建并下发扫描任务
func (p *Publisher) CreateTask(req *TaskRequest) (*ScanTask, error) {
	node, err := p.pickNode(req.NodeID)
	if err != nil {
		return nil, err
	}

	// 项目校验：指定了 project_id 时必须存在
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

// CancelTask 取消任务：发布取消消息并置为 cancelled
func (p *Publisher) CancelTask(id uint) (*ScanTask, error) {
	var task ScanTask
	if err := p.db.First(&task, id).Error; err != nil {
		return nil, fmt.Errorf("Task not found")
	}
	if task.Status == "completed" || task.Status == "cancelled" {
		return &task, fmt.Errorf("task is already in final state %s", task.Status)
	}
	// scan.cancel.* 无 JetStream 流,必须走普通 NATS 发布(此前用 JetStream Publish
	// 会因 no-responders 10 秒超时导致 500,取消功能实际不可用)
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

// computeAssetHash 资产去重用 hash（ip+domain，去重主键 assets.hash）
func computeAssetHash(a *model.Asset) string {
	if a.Hash != "" {
		return a.Hash
	}
	key := a.IP + "|" + a.Domain
	return fmt.Sprintf("%x", md5.Sum([]byte(key)))
}
