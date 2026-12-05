package node

import (
	"context"
	"crypto/md5"
	"encoding/json"
	"fmt"
	"log"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/fingerprint"
	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"github.com/Gh0xE9/NextAssets/backend/biz/nuclei"
	"github.com/Gh0xE9/NextAssets/backend/biz/scanengine"
	"github.com/Gh0xE9/NextAssets/backend/biz/targets"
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
	POC        bool              `json:"poc"`
	Tags       []string          `json:"tags"`
	Screenshot bool              `json:"screenshot"`
	DirScan    bool              `json:"dir_scan"`
	Crawl      bool              `json:"crawl"`
	TimeoutSec int               `json:"timeout_sec"`
	NodeID     *uint             `json:"node_id"`
	NodeIDs    []uint            `json:"node_ids"`
	ProjectID  *uint             `json:"project_id"`
	Engine     string            `json:"engine"`
	Engines    []string          `json:"engines"`
	FscanOpts  map[string]string `json:"fscan_opts"`

	SubdomainBrute   bool               `json:"subdomain_brute,omitempty"`
	SubdomainMax     int                `json:"subdomain_max,omitempty"`
	SubdomainThreads int                `json:"subdomain_threads,omitempty"`
	SubdomainWords   []string           `json:"subdomain_words,omitempty"`
	FingerprintRules []fingerprint.Wire `json:"fingerprint_rules,omitempty"`
	NucleiTemplates  []nuclei.Wire      `json:"nuclei_templates,omitempty"`
}

type taskPayload struct {
	TaskID     uint              `json:"task_id"`
	Name       string            `json:"name,omitempty"`
	NodeID     uint              `json:"node_id"`
	Targets    []string          `json:"targets"`
	Ports      string            `json:"ports"`
	Threads    int               `json:"threads"`
	Brute      bool              `json:"brute"`
	POC        bool              `json:"poc,omitempty"`
	Tags       []string          `json:"tags"`
	Screenshot bool              `json:"screenshot"`
	DirScan    bool              `json:"dir_scan"`
	Crawl      bool              `json:"crawl"`
	TimeoutSec int               `json:"timeout_sec"`
	Engine     string            `json:"engine,omitempty"`
	Engines    []string          `json:"engines,omitempty"`
	FscanOpts  map[string]string `json:"fscan_opts,omitempty"`
	Attempt    int               `json:"attempt,omitempty"`
	Skip       []string          `json:"skip,omitempty"`

	SubdomainBrute   bool               `json:"subdomain_brute,omitempty"`
	SubdomainMax     int                `json:"subdomain_max,omitempty"`
	SubdomainThreads int                `json:"subdomain_threads,omitempty"`
	SubdomainWords   []string           `json:"subdomain_words,omitempty"`
	FingerprintRules []fingerprint.Wire `json:"fingerprint_rules,omitempty"`
	NucleiTemplates  []nuclei.Wire      `json:"nuclei_templates,omitempty"`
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
		if err := NodeAssignError(&n); err != nil {
			return nil, err
		}
		return &n, nil
	}
	if err := ScopeEligible(p.db).Order("active_tasks ASC, id ASC").First(&n).Error; err != nil {
		return nil, fmt.Errorf("no online node available")
	}
	return &n, nil
}

func (p *Publisher) CreateTaskSliced(req *TaskRequest) ([]*ScanTask, error) {
	var nodes []ScannerNode
	q := ScopeEligible(p.db).Order("id ASC")
	if len(req.NodeIDs) > 0 {
		q = q.Where("id IN ?", req.NodeIDs)
	}
	if err := q.Find(&nodes).Error; err != nil || len(nodes) == 0 {
		return nil, fmt.Errorf("no online node available")
	}
	if err := normalizeTaskEngines(req); err != nil {
		return nil, err
	}
	applyBundledScanOptions(req)

	shards, err := targets.Shard(req.Targets, len(nodes))
	if err != nil {
		return nil, err
	}
	if len(shards) < 2 {
		sub := *req
		if len(shards) == 1 {
			sub.Targets = shards[0]
		}
		t, err := p.CreateTask(&sub)
		if err != nil {
			return nil, err
		}
		return []*ScanTask{t}, nil
	}
	created := make([]*ScanTask, 0, len(shards))
	for i, piece := range shards {
		if i >= len(nodes) || len(piece) == 0 {
			continue
		}
		sub := *req
		sub.Targets = piece
		sub.NodeID = &nodes[i].ID
		sub.Name = fmt.Sprintf("%s [shard %d/%d @%s]", req.Name, i+1, len(shards), nodes[i].Name)
		t, err := p.CreateTask(&sub)
		if err != nil {
			return created, fmt.Errorf("shard %d dispatch failed: %v", i+1, err)
		}
		created = append(created, t)
	}
	return created, nil
}

func (p *Publisher) CreateTask(req *TaskRequest) (*ScanTask, error) {
	node, nodeErr := p.pickNode(req.NodeID)

	normalized, invalid, err := targets.NormalizeForScan(req.Targets)
	if err != nil {
		return nil, err
	}
	if len(invalid) > 0 && len(normalized) == 0 {
		return nil, fmt.Errorf("%s", invalid[0].Error)
	}
	if len(normalized) == 0 {
		return nil, fmt.Errorf("no valid targets")
	}
	req.Targets = normalized

	if req.ProjectID != nil {
		var cnt int64
		if err := p.db.Model(&Project{}).Where("id = ?", *req.ProjectID).Count(&cnt).Error; err != nil || cnt == 0 {
			return nil, fmt.Errorf("Project not found")
		}
	}

	if err := normalizeTaskEngines(req); err != nil {
		return nil, err
	}
	applyBundledScanOptions(req)
	engine := req.Engine

	params := TaskParams{
		Ports:      req.Ports,
		Threads:    req.Threads,
		Brute:      req.Brute,
		POC:        req.POC,
		Tags:       req.Tags,
		Screenshot: req.Screenshot,
		DirScan:    req.DirScan,
		Crawl:      req.Crawl,
		TimeoutSec: req.TimeoutSec,
		Engine:     engine,
		Engines:    req.Engines,
		FscanOpts:  req.FscanOpts,

		SubdomainBrute:   req.SubdomainBrute,
		SubdomainMax:     req.SubdomainMax,
		SubdomainThreads: req.SubdomainThreads,
		SubdomainWords:   req.SubdomainWords,
	}
	params.FingerprintRules = fingerprint.WireRules(p.db)
	var nucleiWarns []string
	if scanengine.Has(req.Engines, scanengine.Nuclei) {
		tpls, warns, err := nuclei.Bundle(p.db)
		if err != nil {
			return nil, fmt.Errorf("failed to load Nuclei templates: %v", err)
		}
		params.NucleiTemplates = tpls
		nucleiWarns = warns
	}
	// dispatchTask builds the wire payload from req, so the resolved rules and
	// templates must land back on the request, not only in the stored params.
	req.FingerprintRules = params.FingerprintRules
	req.NucleiTemplates = params.NucleiTemplates
	paramsJSON, _ := json.Marshal(params)
	targetsJSON, _ := json.Marshal(req.Targets)

	task := &ScanTask{
		Name:      req.Name,
		ProjectID: req.ProjectID,
		Engine:    engine,
		Targets:   string(targetsJSON),
		Params:    string(paramsJSON),
		Status:    "pending",
	}
	if node != nil {
		task.NodeID = &node.ID
	}
	if err := p.db.Create(task).Error; err != nil {
		return nil, fmt.Errorf("failed to create task: %v", err)
	}
	for _, w := range nucleiWarns {
		taskLog(p.db, task.ID, w)
	}

	if node == nil {
		why := "queued: no online node available"
		if nodeErr != nil {
			why = "queued: " + nodeErr.Error()
		}
		taskLog(p.db, task.ID, why+". The task starts automatically when a node comes online")
		task.Error = why
		return task, nil
	}

	if err := p.dispatchTask(task, req, node, 1, nil); err != nil {
		p.db.Model(task).Updates(map[string]any{"status": "pending", "error": "queued: " + err.Error()})
		taskLog(p.db, task.ID, "Dispatch failed, task left in queue: "+err.Error())
		task.Status = "pending"
		return task, nil
	}
	return task, nil
}

func (p *Publisher) dispatchTask(task *ScanTask, req *TaskRequest, node *ScannerNode, attempt int, skip []string) error {
	payload := taskPayload{
		TaskID:     task.ID,
		Name:       req.Name,
		NodeID:     node.ID,
		Targets:    req.Targets,
		Ports:      req.Ports,
		Threads:    req.Threads,
		Brute:      req.Brute,
		POC:        req.POC,
		Tags:       req.Tags,
		Screenshot: req.Screenshot,
		DirScan:    req.DirScan,
		Crawl:      req.Crawl,
		TimeoutSec: req.TimeoutSec,
		Engine:     req.Engine,
		Engines:    req.Engines,
		FscanOpts:  req.FscanOpts,
		Attempt:    attempt,
		Skip:       skip,

		SubdomainBrute:   req.SubdomainBrute,
		SubdomainMax:     req.SubdomainMax,
		SubdomainThreads: req.SubdomainThreads,
		SubdomainWords:   req.SubdomainWords,
		FingerprintRules: req.FingerprintRules,
		NucleiTemplates:  req.NucleiTemplates,
	}
	if payload.Engine == "" {
		payload.Engine = task.Engine
	}
	data, _ := json.Marshal(payload)
	js := p.jetstreamJS()
	if js == nil {
		return fmt.Errorf("NATS is not connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if _, err := js.Publish(ctx, fmt.Sprintf("scan.tasks.%d", node.ID), data); err != nil {
		return fmt.Errorf("failed to dispatch task to node: %v", err)
	}
	if err := p.db.Model(task).Updates(map[string]any{"status": "dispatched", "node_id": node.ID, "error": ""}).Error; err != nil {
		log.Printf("failed to mark task %d as dispatched: %v", task.ID, err)
	}
	task.Status = "dispatched"
	task.NodeID = &node.ID
	return nil
}

// DispatchQueuedPending starts pending tasks that never got a node (or whose
// original node is gone) once an online node is available.
func (p *Publisher) DispatchQueuedPending() int {
	var tasks []ScanTask
	p.db.Where("status = ? AND node_id IS NULL", "pending").Order("id ASC").Limit(20).Find(&tasks)
	n := 0
	for i := range tasks {
		node, err := p.pickNode(nil)
		if err != nil {
			return n
		}
		var params TaskParams
		_ = json.Unmarshal([]byte(tasks[i].Params), &params)
		var tgts []string
		_ = json.Unmarshal([]byte(tasks[i].Targets), &tgts)
		req := &TaskRequest{
			Name: tasks[i].Name, Targets: tgts, Ports: params.Ports, Threads: params.Threads,
			Brute: params.Brute, POC: params.POC, Tags: params.Tags, Screenshot: params.Screenshot,
			DirScan: params.DirScan, Crawl: params.Crawl, TimeoutSec: params.TimeoutSec,
			Engine: tasks[i].Engine, Engines: params.Engines, FscanOpts: params.FscanOpts, ProjectID: tasks[i].ProjectID,
			SubdomainBrute: params.SubdomainBrute, SubdomainMax: params.SubdomainMax,
			SubdomainThreads: params.SubdomainThreads, SubdomainWords: params.SubdomainWords,
			FingerprintRules: params.FingerprintRules, NucleiTemplates: params.NucleiTemplates,
		}
		if err := p.dispatchTask(&tasks[i], req, node, 1, nil); err != nil {
			continue
		}
		taskLog(p.db, tasks[i].ID, "Queued task dispatched to node "+node.Name)
		n++
	}
	return n
}

func (p *Publisher) CancelTask(id uint) (*ScanTask, error) {
	var task ScanTask
	if err := p.db.First(&task, id).Error; err != nil {
		return nil, fmt.Errorf("Task not found")
	}
	if task.Status == "completed" || task.Status == "cancelled" {
		return &task, fmt.Errorf("task is already in final state %s", task.Status)
	}

	if task.NodeID != nil {
		if nc := data.NATSConn(); nc != nil {
			if err := nc.Publish(CancelSubject(task.NodeID, task.ID), []byte(fmt.Sprintf(`{"task_id":%d}`, task.ID))); err != nil {
				return nil, fmt.Errorf("failed to publish cancel message: %v", err)
			}
		} else if task.Status == "running" || task.Status == "dispatched" {
			return nil, fmt.Errorf("NATS is not connected")
		}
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

func normalizeTaskEngines(req *TaskRequest) error {
	if req == nil {
		return fmt.Errorf("invalid task request")
	}
	joined, list, err := scanengine.Normalize(req.Engine, req.Engines)
	if err != nil {
		return err
	}
	req.Engine = joined
	req.Engines = list
	return nil
}
