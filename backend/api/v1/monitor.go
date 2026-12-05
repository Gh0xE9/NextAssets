package v1

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type MonitorHandler struct {
	db  *gorm.DB
	pub *node.Publisher
}

func NewMonitorHandler(db *gorm.DB, pub *node.Publisher) *MonitorHandler {
	return &MonitorHandler{db: db, pub: pub}
}

func (h *MonitorHandler) RegisterRoutes(api gin.IRoutes) {
	api.GET("/projects/:id/monitor", h.GetMonitor)
	api.PUT("/projects/:id/monitor", h.UpdateMonitor)
	api.POST("/projects/:id/monitor/run", h.RunMonitor)
	api.GET("/changes", h.ListChanges)
	api.GET("/notify/channels", h.Channels)
	api.POST("/notify/test", h.TestNotify)
}

func (h *MonitorHandler) loadProject(c *gin.Context) (*node.Project, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return nil, false
	}
	var p node.Project
	if err := h.db.First(&p, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Project not found"})
		return nil, false
	}
	if !auth.CanAccessProject(c, p.ID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return nil, false
	}
	return &p, true
}

func monitorView(p *node.Project) gin.H {
	return gin.H{
		"project_id": p.ID, "enabled": p.MonitorEnabled, "interval_min": p.MonitorIntervalMin,
		"targets": p.Targets(), "ports": p.MonitorPorts, "slice": p.MonitorSlice,
		"last_run": p.MonitorLastRun, "next_run": p.MonitorNextRun,
	}
}

func (h *MonitorHandler) GetMonitor(c *gin.Context) {
	p, ok := h.loadProject(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, monitorView(p))
}

type monitorReq struct {
	Enabled     bool     `json:"enabled"`
	IntervalMin int      `json:"interval_min"`
	Targets     []string `json:"targets"`
	Ports       string   `json:"ports"`
	Slice       bool     `json:"slice"`
}

func (h *MonitorHandler) UpdateMonitor(c *gin.Context) {
	p, ok := h.loadProject(c)
	if !ok {
		return
	}
	var req monitorReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	targets := make([]string, 0, len(req.Targets))
	for _, t := range req.Targets {
		if t = strings.TrimSpace(t); t != "" {
			targets = append(targets, t)
		}
	}
	ports := strings.ReplaceAll(strings.TrimSpace(req.Ports), " ", "")
	if req.Enabled {
		if len(targets) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Enter the monitor targets"})
			return
		}
		if ports == "" || !portSpecRe.MatchString(ports) || len(node.ParsePortSpec(ports)) == 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ports, e.g. 80,443,8000-9000 (offline detection needs an explicit port range)"})
			return
		}
		if req.IntervalMin < 5 || req.IntervalMin > 30*24*60 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "The rescan interval must be between 5 minutes and 30 days"})
			return
		}
	}
	if len(targets) > 1000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "At most 1000 monitor targets"})
		return
	}
	tj, _ := json.Marshal(targets)
	upd := map[string]any{
		"monitor_enabled": req.Enabled, "monitor_targets": string(tj), "monitor_ports": ports, "monitor_slice": req.Slice,
	}
	if req.IntervalMin > 0 {
		upd["monitor_interval_min"] = req.IntervalMin
	}
	if req.Enabled && (!p.MonitorEnabled || p.MonitorIntervalMin != req.IntervalMin || p.MonitorNextRun == nil) {
		next := timeNow().Add(minutes(req.IntervalMin))
		upd["monitor_next_run"] = &next
	}
	if !req.Enabled {
		upd["monitor_next_run"] = nil
	}
	if err := h.db.Model(&node.Project{}).Where("id = ?", p.ID).Updates(upd).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Save failed"})
		return
	}
	h.db.First(p, p.ID)
	c.JSON(http.StatusOK, monitorView(p))
}

func (h *MonitorHandler) RunMonitor(c *gin.Context) {
	p, ok := h.loadProject(c)
	if !ok {
		return
	}
	tasks, err := h.pub.RunProjectMonitor(p.ID)
	if err != nil && len(tasks) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"tasks": tasks, "count": len(tasks)})
}

func (h *MonitorHandler) ListChanges(c *gin.Context) {
	q := auth.ScopeProjects(h.db.Model(&node.AssetChange{}), c, "project_id")
	for _, k := range []string{"project_id", "asset_id", "task_id"} {
		if v := c.Query(k); v != "" {
			n, err := strconv.ParseUint(v, 10, 64)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": k + " is invalid"})
				return
			}
			q = q.Where(k+" = ?", n)
		}
	}
	if types := c.QueryArray("type"); len(types) > 0 {
		var want []string
		for _, raw := range types {
			for _, t := range strings.Split(raw, ",") {
				t = strings.TrimSpace(t)
				if t == "" {
					continue
				}
				if _, ok := node.ChangeTypeLabels["en"][t]; !ok {
					c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid type parameter"})
					return
				}
				want = append(want, t)
			}
		}
		if len(want) == 1 {
			q = q.Where("change_type = ?", want[0])
		} else if len(want) > 1 {
			q = q.Where("change_type IN ?", want)
		}
	}
	page, _ := strconv.Atoi(c.DefaultQuery("page", "1"))
	size, _ := strconv.Atoi(c.DefaultQuery("page_size", "20"))
	if page < 1 {
		page = 1
	}
	if size < 1 || size > 200 {
		size = 20
	}
	var total int64
	q.Count(&total)
	var items []node.AssetChange
	q.Order("id DESC").Offset((page - 1) * size).Limit(size).Find(&items)

	type cnt struct {
		ChangeType string
		N          int64
	}
	var counts []cnt
	sq := auth.ScopeProjects(h.db.Model(&node.AssetChange{}), c, "project_id")
	if v := c.Query("project_id"); v != "" {
		sq = sq.Where("project_id = ?", v)
	}
	sq.Select("change_type, count(*) as n").Group("change_type").Scan(&counts)
	stats := gin.H{}
	for _, x := range counts {
		stats[x.ChangeType] = x.N
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total, "page": page, "page_size": size, "stats": stats})
}

func (h *MonitorHandler) Channels(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"enabled": node.GetSetting(h.db, "notify.enabled") == "true", "channels": node.NotifyChannels(h.db)})
}

func (h *MonitorHandler) TestNotify(c *gin.Context) {
	var req struct {
		Channel string `json:"channel"`
	}
	_ = c.ShouldBindJSON(&req)
	if req.Channel != "" && !map[string]bool{"dingtalk": true, "feishu": true, "wecom": true, "webhook": true}[req.Channel] {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown channel"})
		return
	}
	res := node.SendNotify(h.db, req.Channel, node.TestNotifyMessage(node.NotifyLang(h.db)))
	if len(res) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "No notification channel is configured"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": res})
}

func timeNow() time.Time          { return time.Now() }
func minutes(n int) time.Duration { return time.Duration(n) * time.Minute }
