package schedule

import (
	"encoding/json"
	"fmt"
	"log"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/scantpl"
	"gorm.io/gorm"
)

// Fire creates a scan task from a schedule and records a run.
// reason is "manual" or "scheduler".
func Fire(db *gorm.DB, pub *node.Publisher, s *Schedule, reason string) (*node.ScanTask, *Run, error) {
	if db == nil || pub == nil || s == nil {
		return nil, nil, fmt.Errorf("schedule is not ready")
	}
	req, err := taskRequest(db, s)
	if err != nil {
		failRun(db, s, reason, err)
		return nil, nil, err
	}
	var task *node.ScanTask
	var createdIDs []uint
	if s.Slice {
		tasks, err := pub.CreateTaskSliced(req)
		if err != nil {
			failRun(db, s, reason, err)
			return nil, nil, err
		}
		if len(tasks) == 0 {
			err := fmt.Errorf("no task was created")
			failRun(db, s, reason, err)
			return nil, nil, err
		}
		task = tasks[0]
		for _, t := range tasks {
			createdIDs = append(createdIDs, t.ID)
		}
	} else {
		var err error
		task, err = pub.CreateTask(req)
		if err != nil {
			failRun(db, s, reason, err)
			return nil, nil, err
		}
		createdIDs = []uint{task.ID}
	}
	now := time.Now()
	_ = db.Model(&node.ScanTask{}).Where("id IN ?", createdIDs).Update("source", "schedule").Error
	run := &Run{ScheduleID: s.ID, TaskID: &task.ID, Status: "success", StartedAt: now, FinishedAt: &now}
	_ = db.Create(run).Error
	_ = s.RefreshNext(now)
	_ = db.Model(s).Updates(map[string]any{
		"last_run_at":  now,
		"last_status":  "success",
		"last_error":   "",
		"last_task_id": task.ID,
		"next_run_at":  s.NextRunAt,
	}).Error
	log.Printf("schedule %d (%s) fired task %d (%s)", s.ID, s.Name, task.ID, reason)
	return task, run, nil
}

func failRun(db *gorm.DB, s *Schedule, reason string, err error) {
	now := time.Now()
	msg := err.Error()
	run := &Run{ScheduleID: s.ID, Status: "failed", Error: msg, StartedAt: now, FinishedAt: &now}
	_ = db.Create(run).Error
	_ = s.RefreshNext(now)
	_ = db.Model(s).Updates(map[string]any{
		"last_run_at": now,
		"last_status": "failed",
		"last_error":  msg,
		"next_run_at": s.NextRunAt,
	}).Error
	log.Printf("schedule %d (%s) failed (%s): %s", s.ID, s.Name, reason, msg)
}

func taskRequest(db *gorm.DB, s *Schedule) (*node.TaskRequest, error) {
	var targets []string
	if s.Targets != "" {
		if err := json.Unmarshal([]byte(s.Targets), &targets); err != nil {
			return nil, fmt.Errorf("invalid targets")
		}
	}
	if len(targets) == 0 {
		return nil, fmt.Errorf("schedule has no targets")
	}
	req := &node.TaskRequest{
		Name:      scheduleTaskName(s),
		Targets:   targets,
		ProjectID: s.ProjectID,
		NodeID:    s.NodeID,
		Engine:    s.Engine,
		Slice:     s.Slice,
	}
	if s.TemplateID != nil {
		var t scantpl.Template
		if err := db.First(&t, *s.TemplateID).Error; err != nil {
			return nil, fmt.Errorf("template not found")
		}
		applyTemplate(req, t)
	}
	if s.Params != "" && s.Params != "null" {
		var raw map[string]json.RawMessage
		var p node.TaskParams
		if json.Unmarshal([]byte(s.Params), &raw) == nil && json.Unmarshal([]byte(s.Params), &p) == nil {
			applyParamsSelective(req, p, raw)
		}
	}
	// A schedule-level engine selection overrides the template when the user set one.
	if strings.TrimSpace(s.Engine) != "" {
		req.Engine = s.Engine
	}
	if req.Engine == "" {
		req.Engine = "nextassets"
	}
	return req, nil
}

func applyTemplate(req *node.TaskRequest, t scantpl.Template) {
	p := t.TaskParams()
	applyParams(req, p)
	if t.NodePolicy == "node" && t.NodeID != nil && req.NodeID == nil {
		req.NodeID = t.NodeID
	}
	if t.Slice {
		req.Slice = true
	}
}

func applyParams(req *node.TaskRequest, p node.TaskParams) {
	if p.Ports != "" {
		req.Ports = p.Ports
	}
	if p.Threads != 0 {
		req.Threads = p.Threads
	}
	req.Brute = p.Brute
	req.POC = p.POC
	req.Screenshot = p.Screenshot
	req.DirScan = p.DirScan
	req.Crawl = p.Crawl
	if p.TimeoutSec != 0 {
		req.TimeoutSec = p.TimeoutSec
	}
	if p.Engine != "" {
		req.Engine = p.Engine
	}
	if len(p.Engines) > 0 {
		req.Engines = p.Engines
	}
	if len(p.Tags) > 0 {
		req.Tags = p.Tags
	}
	if len(p.FscanOpts) > 0 {
		req.FscanOpts = p.FscanOpts
	}
}

func applyParamsSelective(req *node.TaskRequest, p node.TaskParams, present map[string]json.RawMessage) {
	if p.Ports != "" {
		req.Ports = p.Ports
	}
	if p.Threads != 0 {
		req.Threads = p.Threads
	}
	if _, ok := present["brute"]; ok {
		req.Brute = p.Brute
	}
	if _, ok := present["poc"]; ok {
		req.POC = p.POC
	}
	if _, ok := present["screenshot"]; ok {
		req.Screenshot = p.Screenshot
	}
	if _, ok := present["dir_scan"]; ok {
		req.DirScan = p.DirScan
	}
	if _, ok := present["crawl"]; ok {
		req.Crawl = p.Crawl
	}
	if p.TimeoutSec != 0 {
		req.TimeoutSec = p.TimeoutSec
	}
	if p.Engine != "" {
		req.Engine = p.Engine
	}
	if len(p.Engines) > 0 {
		req.Engines = p.Engines
	}
	if len(p.Tags) > 0 {
		req.Tags = p.Tags
	}
	if len(p.FscanOpts) > 0 {
		req.FscanOpts = p.FscanOpts
	}
}

func scheduleTaskName(s *Schedule) string {
	name := strings.TrimSpace(s.Name)
	if name == "" {
		name = "scheduled scan"
	}
	return name + " @ " + time.Now().Format("2006-01-02 15:04")
}

// StartRunner periodically fires due schedules. Safe to call once at process start.
func StartRunner(db *gorm.DB, pub *node.Publisher) {
	go func() {
		tick := time.NewTicker(20 * time.Second)
		defer tick.Stop()
		for range tick.C {
			Tick(db, pub, time.Now())
		}
	}()
}

// Tick fires every enabled schedule whose next_run_at is due.
func Tick(db *gorm.DB, pub *node.Publisher, now time.Time) int {
	if db == nil || pub == nil {
		return 0
	}
	var rows []Schedule
	if err := db.Where("enabled = ? AND next_run_at IS NOT NULL AND next_run_at <= ?", true, now).
		Order("next_run_at ASC").Limit(20).Find(&rows).Error; err != nil {
		log.Printf("schedule tick: %v", err)
		return 0
	}
	n := 0
	for i := range rows {
		s := &rows[i]
		// Skip if last fire was less than 30s ago (avoid double fire on slow ticks).
		if s.LastRunAt != nil && now.Sub(*s.LastRunAt) < 30*time.Second {
			continue
		}
		if _, _, err := Fire(db, pub, s, "scheduler"); err != nil {
			log.Printf("schedule %d: %v", s.ID, err)
		}
		n++
	}
	return n
}
