package v1

import (
	"net/http"
	"strconv"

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
	r.PATCH("/:id", h.Update)
	r.DELETE("/:id", h.Delete)
}

// List 项目列表（最新优先，附带任务数）
func (h *ProjectHandler) List(c *gin.Context) {
	var projects []node.Project
	if err := h.db.Order("id DESC").Find(&projects).Error; err != nil {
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

// Create 创建项目（名称唯一）
func (h *ProjectHandler) Create(c *gin.Context) {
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

// Update 更新项目
func (h *ProjectHandler) Update(c *gin.Context) {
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

// Delete 删除项目（其下任务保留 project_id 原值，无级联/置空）
func (h *ProjectHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	res := h.db.Delete(&node.Project{}, id)
	if res.Error != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete the project"})
		return
	}
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Project not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}
