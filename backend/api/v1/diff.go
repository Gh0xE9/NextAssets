package v1

import (
	"net/http"
	"strconv"

	"github.com/Gh0xE9/NextAssets/backend/biz/asdiff"
	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type DiffHandler struct{ db *gorm.DB }

func NewDiffHandler(db *gorm.DB) *DiffHandler { return &DiffHandler{db: db} }

func (h *DiffHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("/diffs", h.Compare)
	r.GET("/diffs/suggest", h.Suggest)
}

func (h *DiffHandler) Compare(c *gin.Context) {
	fromID, err1 := strconv.ParseUint(c.Query("from_task"), 10, 64)
	toID, err2 := strconv.ParseUint(c.Query("to_task"), 10, 64)
	if err1 != nil || err2 != nil || fromID == 0 || toID == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "from_task and to_task are required"})
		return
	}
	if !h.canTask(c, uint(fromID)) || !h.canTask(c, uint(toID)) {
		return
	}
	res, err := asdiff.CompareTasks(h.db, uint(fromID), uint(toID))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Failed to compare the selected scans"})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *DiffHandler) Suggest(c *gin.Context) {
	var projectID uint
	if ps := c.Query("project_id"); ps != "" {
		n, err := strconv.ParseUint(ps, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid project_id"})
			return
		}
		projectID = uint(n)
		if !auth.CanAccessProject(c, projectID) {
			c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
			return
		}
	} else if u := auth.Current(c); u != nil && u.Role == auth.RoleProject {
		ids := u.ProjectIDs()
		if len(ids) == 1 {
			projectID = ids[0]
		} else if len(ids) == 0 {
			c.JSON(http.StatusOK, gin.H{"from_task": 0, "to_task": 0, "items": []any{}})
			return
		}
	}
	fromID, toID, err := asdiff.SuggestPair(h.db, projectID, c.Query("target"))
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to find comparable scans"})
		return
	}
	// Recent completed tasks in the same project, for the picker.
	q := h.db.Model(&node.ScanTask{}).Where("status = ?", "completed")
	q = auth.ScopeProjects(q, c, "project_id")
	if projectID > 0 {
		q = q.Where("project_id = ?", projectID)
	}
	var tasks []node.ScanTask
	q.Order("COALESCE(finished_at, created_at) DESC, id DESC").Limit(30).Find(&tasks)
	c.JSON(http.StatusOK, gin.H{"from_task": fromID, "to_task": toID, "items": tasks})
}

func (h *DiffHandler) canTask(c *gin.Context, id uint) bool {
	var t node.ScanTask
	if err := h.db.First(&t, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Scan not found"})
		return false
	}
	if t.ProjectID != nil && !auth.CanAccessProject(c, *t.ProjectID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return false
	}
	if t.ProjectID == nil {
		if u := auth.Current(c); u != nil && u.Role == auth.RoleProject {
			c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this scan"})
			return false
		}
	}
	return true
}
