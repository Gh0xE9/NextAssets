package node

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/model"
	"gorm.io/gorm"
)

type AssetChange struct {
	ID         uint      `json:"id" gorm:"primaryKey;autoIncrement"`
	ProjectID  *uint     `json:"project_id" gorm:"index"`
	TaskID     uint      `json:"task_id" gorm:"index"`
	AssetID    int64     `json:"asset_id" gorm:"index"`
	IP         string    `json:"ip" gorm:"size:64"`
	Port       int       `json:"port"`
	Domain     string    `json:"domain" gorm:"size:255"`
	ChangeType string    `json:"change_type" gorm:"size:16;index;comment:new_port/offline/online/title_change"`
	OldValue   string    `json:"old_value" gorm:"type:text"`
	NewValue   string    `json:"new_value" gorm:"type:text"`
	CreatedAt  time.Time `json:"created_at" gorm:"autoCreateTime;index"`
}

func (AssetChange) TableName() string { return "asset_changes" }

var ChangeTypeLabels = map[string]map[string]string{
	"zh": {"new_port": "新增端口", "offline": "资产下线", "online": "资产恢复", "title_change": "标题变化"},
	"en": {"new_port": "New port", "offline": "Asset offline", "online": "Asset back online", "title_change": "Title changed"},
}

func ChangeLabel(lang, k string) string {
	if m, ok := ChangeTypeLabels[lang]; ok {
		if v, ok := m[k]; ok {
			return v
		}
	}
	if v, ok := ChangeTypeLabels["en"][k]; ok {
		return v
	}
	return k
}

type assetCtx struct {
	Port    any    `json:"port"`
	Title   string `json:"title"`
	Service string `json:"service"`
}

func parseAssetCtx(s string) assetCtx {
	var c assetCtx
	_ = json.Unmarshal([]byte(s), &c)
	return c
}

func (c assetCtx) port() int {
	switch v := c.Port.(type) {
	case float64:
		return int(v)
	case string:
		n, _ := strconv.Atoi(v)
		return n
	}
	return 0
}

func projectHasBaseline(db *gorm.DB, projectID uint, taskID uint) bool {
	var n int64
	db.Model(&ScanTask{}).Where("project_id = ? AND id <> ? AND status = ?", projectID, taskID, "completed").Count(&n)
	return n > 0
}

func recordIngestChanges(db *gorm.DB, taskID uint, existing *model.Asset, asset *model.Asset) {
	pid := taskProjectID(db, taskID)
	nc := parseAssetCtx(asset.Context)
	base := AssetChange{ProjectID: pid, TaskID: taskID, AssetID: asset.ID, IP: asset.IP, Port: nc.port(), Domain: asset.Domain}
	if existing != nil {
		oc := parseAssetCtx(existing.Context)
		if existing.Status == 0 && asset.Status != 0 {
			c := base
			c.ChangeType, c.OldValue, c.NewValue = "online", "offline", "online"
			db.Create(&c)
		}
		if strings.TrimSpace(oc.Title) != strings.TrimSpace(nc.Title) && (oc.Title != "" || nc.Title != "") {
			c := base
			c.ChangeType, c.OldValue, c.NewValue = "title_change", oc.Title, nc.Title
			db.Create(&c)
		}
	}
	if pid == nil || !projectHasBaseline(db, *pid, taskID) {
		return
	}
	
	var seen int64
	db.Model(&AssetTask{}).Where("asset_id = ? AND project_id = ? AND task_id <> ?", asset.ID, *pid, taskID).Count(&seen)
	if seen == 0 {
		c := base
		c.ChangeType = "new_port"
		c.NewValue = strings.TrimSpace(strings.Join([]string{nc.Service, nc.Title}, " "))
		db.Create(&c)
	}
}

func ParsePortSpec(spec string) map[int]bool {
	out := map[int]bool{}
	for _, part := range strings.Split(strings.ReplaceAll(spec, " ", ""), ",") {
		if part == "" {
			continue
		}
		if i := strings.Index(part, "-"); i > 0 {
			a, e1 := strconv.Atoi(part[:i])
			b, e2 := strconv.Atoi(part[i+1:])
			if e1 != nil || e2 != nil || a > b || b > 65535 || b-a > 65535 {
				continue
			}
			for p := a; p <= b; p++ {
				out[p] = true
			}
			continue
		}
		if p, err := strconv.Atoi(part); err == nil && p > 0 && p <= 65535 {
			out[p] = true
		}
	}
	return out
}

type targetSet struct {
	ips     map[string]bool
	nets    []*net.IPNet
	domains map[string]bool
}

func newTargetSet(targets []string) targetSet {
	ts := targetSet{ips: map[string]bool{}, domains: map[string]bool{}}
	for _, t := range targets {
		t = strings.TrimSpace(t)
		switch {
		case t == "":
		case net.ParseIP(t) != nil:
			ts.ips[net.ParseIP(t).String()] = true
		case strings.Contains(t, "/"):
			if _, n, err := net.ParseCIDR(t); err == nil {
				ts.nets = append(ts.nets, n)
			}
		default:
			ts.domains[strings.ToLower(t)] = true
		}
	}
	return ts
}

func (ts targetSet) covers(ip, domain string) bool {
	if domain != "" && ts.domains[strings.ToLower(domain)] {
		return true
	}
	p := net.ParseIP(ip)
	if p == nil {
		return false
	}
	if ts.ips[p.String()] {
		return true
	}
	for _, n := range ts.nets {
		if n.Contains(p) {
			return true
		}
	}
	return false
}

func detectOffline(db *gorm.DB, taskID uint) int {
	var t ScanTask
	if err := db.First(&t, taskID).Error; err != nil || t.ProjectID == nil {
		return 0
	}
	if !projectHasBaseline(db, *t.ProjectID, taskID) {
		return 0
	}
	var params TaskParams
	_ = json.Unmarshal([]byte(t.Params), &params)
	ports := ParsePortSpec(params.Ports)
	if len(ports) == 0 {
		return 0 
	}
	var targets []string
	_ = json.Unmarshal([]byte(t.Targets), &targets)
	ts := newTargetSet(targets)

	var assets []model.Asset
	db.Raw(`SELECT a.* FROM assets a WHERE a.status = 1
		AND a.id IN (SELECT asset_id FROM asset_tasks WHERE project_id = ?)
		AND a.id NOT IN (SELECT asset_id FROM asset_tasks WHERE task_id = ?)`, *t.ProjectID, taskID).Scan(&assets)
	n := 0
	for _, a := range assets {
		c := parseAssetCtx(a.Context)
		if !ports[c.port()] || !ts.covers(a.IP, a.Domain) {
			continue
		}
		db.Model(&model.Asset{}).Where("id = ?", a.ID).UpdateColumn("status", 0)
		db.Create(&AssetChange{ProjectID: t.ProjectID, TaskID: taskID, AssetID: a.ID, IP: a.IP, Port: c.port(), Domain: a.Domain,
			ChangeType: "offline", OldValue: strings.TrimSpace(c.Service + " " + c.Title), NewValue: "not found in this rescan"})
		n++
	}
	return n
}

func onTaskCompleted(db *gorm.DB, taskID uint) {
	var done ScanTask
	if db.First(&done, taskID).Error == nil {
		NotifyTaskFinished(db, &done, true)
	}
	detectOffline(db, taskID)
	var changes []AssetChange
	db.Where("task_id = ?", taskID).Order("id ASC").Find(&changes)
	if len(changes) == 0 {
		return
	}
	var t ScanTask
	db.Select("id", "name", "project_id").First(&t, taskID)
	taskLog(db, taskID, fmt.Sprintf("Asset changes: %s", summarizeChanges("en", changes)))
	go func() {
		if res := NotifyChanges(db, &t, changes); len(res) > 0 {
			parts := []string{}
			for _, r := range res {
				s := r.Channel + " ok"
				if r.Error != "" {
					s = r.Channel + " failed (" + r.Error + ")"
				}
				parts = append(parts, s)
			}
			taskLog(db, taskID, "Notifications: "+strings.Join(parts, ", "))
		}
	}()
}

func summarizeChanges(lang string, changes []AssetChange) string {
	cnt := map[string]int{}
	for _, c := range changes {
		cnt[c.ChangeType]++
	}
	parts := []string{}
	for _, k := range []string{"new_port", "offline", "online", "title_change"} {
		if cnt[k] > 0 {
			parts = append(parts, fmt.Sprintf("%s %d", ChangeLabel(lang, k), cnt[k]))
		}
	}
	sep := ", "
	if lang == "zh" {
		sep = ","
	}
	return strings.Join(parts, sep)
}

func (p *Project) Targets() []string {
	var out []string
	_ = json.Unmarshal([]byte(p.MonitorTargets), &out)
	return out
}

func (pub *Publisher) RunProjectMonitor(projectID uint) ([]*ScanTask, error) {
	var p Project
	if err := pub.db.First(&p, projectID).Error; err != nil {
		return nil, fmt.Errorf("Project not found")
	}
	targets := p.Targets()
	if len(targets) == 0 || strings.TrimSpace(p.MonitorPorts) == "" {
		return nil, fmt.Errorf("configure monitor targets and ports first")
	}
	threads, _ := strconv.Atoi(GetSetting(pub.db, "scan.default_threads"))
	timeout, _ := strconv.Atoi(GetSetting(pub.db, "scan.default_timeout"))
	req := &TaskRequest{
		Name:       fmt.Sprintf("Scheduled rescan · %s · %s", p.Name, time.Now().Format("01-02 15:04")),
		Slice:      p.MonitorSlice,
		Targets:    targets,
		Ports:      p.MonitorPorts,
		Threads:    threads,
		TimeoutSec: timeout,
		ProjectID:  &p.ID,
		Engine:     "nextassets",
	}
	var tasks []*ScanTask
	var err error
	if p.MonitorSlice {
		tasks, err = pub.CreateTaskSliced(req)
	} else {
		var t *ScanTask
		t, err = pub.CreateTask(req)
		if t != nil {
			tasks = []*ScanTask{t}
		}
	}
	for _, t := range tasks {
		pub.db.Model(&ScanTask{}).Where("id = ?", t.ID).Update("source", "monitor")
		t.Source = "monitor"
	}
	now := time.Now()
	upd := map[string]any{"monitor_last_run": &now}
	if p.MonitorEnabled && p.MonitorIntervalMin > 0 {
		next := now.Add(time.Duration(p.MonitorIntervalMin) * time.Minute)
		upd["monitor_next_run"] = &next
	}
	pub.db.Model(&Project{}).Where("id = ?", p.ID).Updates(upd)
	return tasks, err
}

func runMonitors(db *gorm.DB, pub *Publisher) {
	var due []Project
	db.Where("monitor_enabled = ? AND monitor_next_run IS NOT NULL AND monitor_next_run <= ?", true, time.Now()).Limit(10).Find(&due)
	for _, p := range due {
		var active int64
		db.Model(&ScanTask{}).Where("project_id = ? AND source = ? AND status IN ?", p.ID, "monitor", ACTIVE_STATUSES).Count(&active)
		if active > 0 {
			next := time.Now().Add(time.Minute)
			db.Model(&Project{}).Where("id = ?", p.ID).Update("monitor_next_run", &next)
			continue
		}
		if _, err := pub.RunProjectMonitor(p.ID); err != nil {
			log.Printf("project %d scheduled rescan dispatch failed: %v", p.ID, err)
			next := time.Now().Add(5 * time.Minute)
			db.Model(&Project{}).Where("id = ?", p.ID).Update("monitor_next_run", &next)
		}
	}
}

var ACTIVE_STATUSES = []string{"pending", "dispatched", "running", "paused", "interrupted", "retry_wait"}
