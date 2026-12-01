package v1

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/scanengine"
	"github.com/Gh0xE9/NextAssets/backend/biz/scantpl"
	"github.com/Gh0xE9/NextAssets/backend/biz/schedule"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type SchedulesHandler struct {
	db  *gorm.DB
	pub *node.Publisher
}

func NewSchedulesHandler(db *gorm.DB, pub *node.Publisher) *SchedulesHandler {
	return &SchedulesHandler{db: db, pub: pub}
}

func (h *SchedulesHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("", h.List)
	r.POST("", h.Create)
	r.GET("/:id", h.Get)
	r.PUT("/:id", h.Update)
	r.DELETE("/:id", h.Delete)
	r.POST("/:id/enable", h.Enable)
	r.POST("/:id/run", h.RunNow)
	r.GET("/:id/runs", h.Runs)
}

func (h *SchedulesHandler) scoped() func(*gin.Context) *gorm.DB {
	return func(c *gin.Context) *gorm.DB {
		q := h.db.Model(&schedule.Schedule{})
		return auth.ScopeProjects(q, c, "project_id")
	}
}

func (h *SchedulesHandler) List(c *gin.Context) {
	var rows []schedule.Schedule
	q := h.scoped()(c)
	if err := q.Order("id DESC").Find(&rows).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list schedules"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": len(rows)})
}

func (h *SchedulesHandler) Get(c *gin.Context) {
	s, ok := h.load(c)
	if !ok {
		return
	}
	c.JSON(http.StatusOK, s)
}

type scheduleReq struct {
	Name        string          `json:"name"`
	Enabled     bool            `json:"enabled"`
	Kind        string          `json:"kind"`
	IntervalMin int             `json:"interval_min"`
	CronExpr    string          `json:"cron_expr"`
	Timezone    string          `json:"timezone"`
	TemplateID  *uint           `json:"template_id"`
	ProjectID   *uint           `json:"project_id"`
	Targets     []string        `json:"targets"`
	Engine      string          `json:"engine"`
	Engines     []string        `json:"engines"`
	Params      json.RawMessage `json:"params"`
	NodeID      *uint           `json:"node_id"`
	Slice       bool            `json:"slice"`
}

func (h *SchedulesHandler) Create(c *gin.Context) {
	var req scheduleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	s, err := h.build(c, req, nil)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	s.CreatedBy = auth.CurrentID(c)
	if err := s.RefreshNext(time.Now()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.db.Create(s).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save the schedule"})
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *SchedulesHandler) Update(c *gin.Context) {
	cur, ok := h.load(c)
	if !ok {
		return
	}
	var req scheduleReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	s, err := h.build(c, req, cur)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	s.ID = cur.ID
	s.CreatedBy = cur.CreatedBy
	s.CreatedAt = cur.CreatedAt
	s.LastRunAt = cur.LastRunAt
	s.LastStatus = cur.LastStatus
	s.LastError = cur.LastError
	s.LastTaskID = cur.LastTaskID
	if err := s.RefreshNext(time.Now()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.db.Model(cur).Select("*").Updates(s).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to save the schedule"})
		return
	}
	h.db.First(cur, cur.ID)
	c.JSON(http.StatusOK, cur)
}

func (h *SchedulesHandler) Delete(c *gin.Context) {
	s, ok := h.load(c)
	if !ok {
		return
	}
	_ = h.db.Where("schedule_id = ?", s.ID).Delete(&schedule.Run{}).Error
	if err := h.db.Delete(&schedule.Schedule{}, s.ID).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete the schedule"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}

func (h *SchedulesHandler) Enable(c *gin.Context) {
	s, ok := h.load(c)
	if !ok {
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	s.Enabled = req.Enabled
	if err := s.RefreshNext(time.Now()); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := h.db.Model(s).Updates(map[string]any{"enabled": s.Enabled, "next_run_at": s.NextRunAt}).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update the schedule"})
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *SchedulesHandler) RunNow(c *gin.Context) {
	s, ok := h.load(c)
	if !ok {
		return
	}
	task, run, err := schedule.Fire(h.db, h.pub, s, "manual")
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"task": task, "run": run})
}

func (h *SchedulesHandler) Runs(c *gin.Context) {
	s, ok := h.load(c)
	if !ok {
		return
	}
	var rows []schedule.Run
	h.db.Where("schedule_id = ?", s.ID).Order("id DESC").Limit(100).Find(&rows)
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": len(rows)})
}

func (h *SchedulesHandler) load(c *gin.Context) (*schedule.Schedule, bool) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid id"})
		return nil, false
	}
	var s schedule.Schedule
	q := auth.ScopeProjects(h.db, c, "project_id")
	if err := q.First(&s, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Schedule not found"})
		return nil, false
	}
	if s.ProjectID != nil && !auth.CanAccessProject(c, *s.ProjectID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return nil, false
	}
	return &s, true
}

func (h *SchedulesHandler) build(c *gin.Context, req scheduleReq, cur *schedule.Schedule) (*schedule.Schedule, error) {
	name := strings.TrimSpace(req.Name)
	if name == "" {
		return nil, errf("Enter a schedule name")
	}
	kind := strings.ToLower(strings.TrimSpace(req.Kind))
	if kind == "" {
		kind = schedule.KindInterval
	}
	tz := strings.TrimSpace(req.Timezone)
	if tz == "" {
		tz = "Asia/Shanghai"
	}
	if _, err := schedule.LoadTZ(tz); err != nil {
		return nil, err
	}
	if kind == schedule.KindCron {
		if _, err := schedule.ParseCron(req.CronExpr); err != nil {
			return nil, err
		}
	} else if kind == schedule.KindInterval {
		if req.IntervalMin < 5 {
			return nil, errf("The interval must be at least 5 minutes")
		}
	} else {
		return nil, errf("kind must be interval or cron")
	}
	targets := cleanTargets(req.Targets)
	if len(targets) == 0 {
		return nil, errf("Enter at least one target")
	}
	if req.ProjectID != nil && !auth.CanAccessProject(c, *req.ProjectID) {
		return nil, auth.ErrProjectForbidden
	}
	if req.TemplateID != nil {
		var t scantpl.Template
		if err := h.db.First(&t, *req.TemplateID).Error; err != nil {
			return nil, errf("Template not found")
		}
	}
	tb, _ := json.Marshal(targets)
	params := strings.TrimSpace(string(req.Params))
	engine := strings.TrimSpace(req.Engine)
	if engine != "" || len(req.Engines) > 0 {
		var err error
		engine, _, err = scanengine.Normalize(req.Engine, req.Engines)
		if err != nil {
			return nil, err
		}
	}
	s := &schedule.Schedule{
		Name: name, Enabled: req.Enabled, Kind: kind, IntervalMin: req.IntervalMin,
		CronExpr: strings.TrimSpace(req.CronExpr), Timezone: tz, TemplateID: req.TemplateID,
		ProjectID: req.ProjectID, Targets: string(tb), Engine: engine,
		Params: params, NodeID: req.NodeID, Slice: req.Slice,
	}
	if err := s.RefreshNext(time.Now()); err != nil {
		// RefreshNext returns error via method; already validated above.
	}
	_ = cur
	return s, nil
}

func cleanTargets(in []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t == "" || seen[t] {
			continue
		}
		seen[t] = true
		out = append(out, t)
	}
	return out
}
