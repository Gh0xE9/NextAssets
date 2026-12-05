package v1

import (
	"encoding/json"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/Gh0xE9/NextAssets/backend/biz/passive"
	"github.com/Gh0xE9/NextAssets/backend/biz/targets"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type PassiveHandler struct {
	svc *passive.Service
}

func NewPassiveHandler(db *gorm.DB, pub *node.Publisher) *PassiveHandler {
	_ = passive.EnsureTables(db)
	return &PassiveHandler{svc: passive.NewService(db, pub)}
}

func (h *PassiveHandler) RegisterRoutes(r gin.IRoutes) {
	r.POST("/count", h.Count)
	r.POST("/pull", h.Pull)
	r.GET("/jobs", h.ListJobs)
	r.GET("/jobs/:id", h.GetJob)
	r.DELETE("/jobs/:id", h.DeleteJob)
	r.GET("/jobs/:id/assets", h.ListAssets)
	r.POST("/jobs/:id/scan", h.Scan)
	r.POST("/parse-targets", h.ParseTargets)
	r.POST("/assets/targets", h.AssetTargets)
}

func (h *PassiveHandler) Count(c *gin.Context) {
	var req passive.CountRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	out, err := h.svc.Count(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"results": out})
}

func (h *PassiveHandler) Pull(c *gin.Context) {
	var req passive.PullRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if req.ProjectID != nil && !auth.CanAccessProject(c, *req.ProjectID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	job, err := h.svc.StartPull(c.Request.Context(), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *PassiveHandler) ListJobs(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	items, total, err := h.svc.ListJobs(limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list passive jobs"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}

func (h *PassiveHandler) GetJob(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	job, err := h.svc.GetJob(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
		return
	}
	c.JSON(http.StatusOK, job)
}

func (h *PassiveHandler) DeleteJob(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if err := h.svc.DeleteJob(uint(id)); err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Job not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Delete failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (h *PassiveHandler) ListAssets(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	out, err := h.svc.ListAssets(uint(id), c.Query("platform"), limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list assets"})
		return
	}
	c.JSON(http.StatusOK, out)
}

func (h *PassiveHandler) Scan(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	// Targets are resolved from the job, so they must not be required at bind time.
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 4<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var req passive.ScanFromJobRequest
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
			return
		}
	}
	if req.ProjectID != nil && !auth.CanAccessProject(c, *req.ProjectID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	tasks, err := h.svc.ScanFromJob(uint(id), req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"tasks": tasks, "count": len(tasks)})
}

func (h *PassiveHandler) ParseTargets(c *gin.Context) {
	var req struct {
		Text    string   `json:"text"`
		Targets []string `json:"targets"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	text := req.Text
	if text == "" && len(req.Targets) > 0 {
		text = strings.Join(req.Targets, "\n")
	}
	parsed := targets.ParseLines(text)
	sum := targets.Summarize(parsed)
	values, invalid, err := targets.NormalizeForScan(targets.ValidValues(parsed))
	out := gin.H{"parsed": parsed, "summary": sum, "scan_targets": values, "invalid": invalid}
	if err != nil {
		out["error"] = err.Error()
		c.JSON(http.StatusBadRequest, out)
		return
	}
	c.JSON(http.StatusOK, out)
}

// AssetTargets returns unique scan targets for selected passive assets (or a whole job).
// Used by the task-create wizard "import from passive mapping" step.
func (h *PassiveHandler) AssetTargets(c *gin.Context) {
	var req struct {
		JobID    uint   `json:"job_id" binding:"required"`
		AssetIDs []uint `json:"asset_ids"`
		All      bool   `json:"all"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || req.JobID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "job_id is required"})
		return
	}
	all := req.All || len(req.AssetIDs) == 0
	targetsOut, err := h.svc.ResolveTargets(req.JobID, req.AssetIDs, all)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"targets": targetsOut, "count": len(targetsOut)})
}
