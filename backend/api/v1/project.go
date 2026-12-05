package v1

import (
	"net/http"
	"strconv"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type ProjectHandler struct {
	db *gorm.DB
}

func NewProjectHandler(db *gorm.DB) *ProjectHandler {
	return &ProjectHandler{db}
}

func (h *ProjectHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("", h.List)
	r.POST("", h.Create)
	r.POST("/batch", h.Batch)
	r.PATCH("/:id", h.Update)
	r.DELETE("/:id", h.Delete)
}

func (h *ProjectHandler) List(c *gin.Context) {
	var projects []node.Project
	q := h.db.Model(&node.Project{})
	if u := auth.Current(c); u != nil && u.Role == auth.RoleProject {
		ids := u.ProjectIDs()
		if len(ids) == 0 {
			c.JSON(http.StatusOK, gin.H{"list": []any{}, "total": 0})
			return
		}
		q = q.Where("id IN ?", ids)
	}
	if err := q.Order("id DESC").Find(&projects).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to query projects"})
		return
	}
	type projectWithCount struct {
		node.Project
		TaskCount int64 `json:"task_count"`
	}
	list := make([]projectWithCount, 0, len(projects))
	for _, p := range projects {
		var cnt int64
		h.db.Model(&node.ScanTask{}).Where("project_id = ?", p.ID).Count(&cnt)
		list = append(list, projectWithCount{Project: p, TaskCount: cnt})
	}
	c.JSON(http.StatusOK, gin.H{"list": list, "total": len(list)})
}

type createProjectReq struct {
	Name        string `json:"name" binding:"required"`
	Description string `json:"description"`
}

func (h *ProjectHandler) Create(c *gin.Context) {
	if !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can create projects"})
		return
	}
	var req createProjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: name is required"})
		return
	}
	var cnt int64
	h.db.Model(&node.Project{}).Where("name = ?", req.Name).Count(&cnt)
	if cnt > 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "A project with this name already exists"})
		return
	}
	p := node.Project{Name: req.Name, Description: req.Description}
	if err := h.db.Create(&p).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create the project"})
		return
	}
	c.JSON(http.StatusOK, p)
}

type updateProjectReq struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

func (h *ProjectHandler) Update(c *gin.Context) {
	if !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can edit projects"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var project node.Project
	if err := h.db.First(&project, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Project not found"})
		return
	}
	var req updateProjectReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	updates := map[string]interface{}{}
	if req.Name != nil {
		if *req.Name == "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: name cannot be empty"})
			return
		}
		var cnt int64
		h.db.Model(&node.Project{}).Where("name = ? AND id != ?", *req.Name, id).Count(&cnt)
		if cnt > 0 {
			c.JSON(http.StatusBadRequest, gin.H{"error": "A project with this name already exists"})
			return
		}
		updates["name"] = *req.Name
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if len(updates) > 0 {
		if err := h.db.Model(&project).Updates(updates).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update the project"})
			return
		}
	}
	c.JSON(http.StatusOK, project)
}

func (h *ProjectHandler) Delete(c *gin.Context) {
	if !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can delete projects"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var rowsAffected int64
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Delete(&node.Project{}, id)
		if res.Error != nil {
			return res.Error
		}
		rowsAffected = res.RowsAffected
		if rowsAffected == 0 {
			return nil
		}
		_ = tx.Exec("DELETE FROM user_projects WHERE project_id = ?", id).Error
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete the project"})
		return
	}
	if rowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Project not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}

func (h *ProjectHandler) Batch(c *gin.Context) {
	if !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can change projects in bulk"})
		return
	}
	var req struct {
		Action string `json:"action"`
		IDs    []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ids is required"})
		return
	}
	if len(req.IDs) > 100 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at most 100 ids per request"})
		return
	}
	if req.Action != "delete" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown action"})
		return
	}
	var rowsAffected int64
	if err := h.db.Transaction(func(tx *gorm.DB) error {
		res := tx.Where("id IN ?", req.IDs).Delete(&node.Project{})
		if res.Error != nil {
			return res.Error
		}
		rowsAffected = res.RowsAffected
		_ = tx.Exec("DELETE FROM user_projects WHERE project_id IN ?", req.IDs).Error
		return nil
	}); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete the project"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": int(rowsAffected), "action": "delete"})
}
