package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	data "github.com/Gh0xE9/NextAssets/backend/db"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type TasksHandler struct {
	db  *gorm.DB
	pub *node.Publisher
}

func NewTasksHandler(db *gorm.DB, pub *node.Publisher) *TasksHandler {
	return &TasksHandler{db: db, pub: pub}
}

func (h *TasksHandler) RegisterRoutes(r gin.IRoutes) {
	r.POST("", h.Create)
	r.GET("", h.List)
	r.POST("/batch", h.Batch)
	r.GET("/:id", h.Get)
	r.POST("/:id/cancel", h.Cancel)
	r.DELETE("/:id", h.Delete)
	r.POST("/:id/pause", h.control(func(id uint) (*node.ScanTask, error) { return h.pub.PauseTask(id) }))
	r.POST("/:id/resume", h.control(func(id uint) (*node.ScanTask, error) { return h.pub.ResumeTask(id, "manual") }))
	r.POST("/:id/retry", h.control(func(id uint) (*node.ScanTask, error) { return h.pub.ResumeTask(id, "manual") }))
}

func (h *TasksHandler) control(fn func(uint) (*node.ScanTask, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
			return
		}
		var existing node.ScanTask
		if err := h.db.First(&existing, id).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
			return
		}
		if !taskVisible(c, &existing) {
			return
		}
		task, err := fn(uint(id))
		if err != nil {
			code := http.StatusBadRequest
			if task == nil && err.Error() == "Task not found" {
				code = http.StatusNotFound
			}
			c.JSON(code, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, task)
	}
}

func (h *TasksHandler) Create(c *gin.Context) {
	var req node.TaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: targets is required"})
		return
	}
	if req.ProjectID != nil && !auth.CanAccessProject(c, *req.ProjectID) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this project"})
		return
	}
	if u := auth.Current(c); u != nil && u.Role == auth.RoleProject && req.ProjectID == nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Select a project this account can access"})
		return
	}

	if req.Slice {
		tasks, err := h.pub.CreateTaskSliced(&req)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusOK, gin.H{"tasks": tasks, "count": len(tasks)})
		return
	}
	task, err := h.pub.CreateTask(&req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

func (h *TasksHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}

	buildQuery := func() *gorm.DB {
		q := auth.ScopeProjects(h.db.Model(&node.ScanTask{}), c, "project_id")
		if st := strings.TrimSpace(c.Query("status")); st != "" {
			q = q.Where("status = ?", st)
		}
		if ps := c.Query("project_id"); ps != "" {
			var ids []uint
			for _, part := range strings.Split(ps, ",") {
				part = strings.TrimSpace(part)
				if part == "" {
					continue
				}
				pid, err := strconv.ParseUint(part, 10, 64)
				if err != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: invalid project_id"})
					return nil
				}
				ids = append(ids, uint(pid))
			}
			if len(ids) == 1 {
				q = q.Where("project_id = ?", ids[0])
			} else if len(ids) > 1 {
				q = q.Where("project_id IN ?", ids)
			}
		}
		return q
	}
	countQuery := buildQuery()
	if countQuery == nil {
		return
	}
	var total int64
	countQuery.Count(&total)
	findQuery := buildQuery()
	if findQuery == nil {
		return
	}
	var tasks []node.ScanTask
	if err := findQuery.Order("id DESC").Offset(offset).Limit(limit).Find(&tasks).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to query tasks"})
		return
	}

	nodeIDs := make(map[uint]bool)
	for _, t := range tasks {
		if t.NodeID != nil {
			nodeIDs[*t.NodeID] = true
		}
	}
	names := map[uint]string{}
	if len(nodeIDs) > 0 {
		ids := make([]uint, 0, len(nodeIDs))
		for id := range nodeIDs {
			ids = append(ids, id)
		}
		var nodes []node.ScannerNode
		if err := h.db.Where("id IN ?", ids).Find(&nodes).Error; err == nil {
			for _, n := range nodes {
				names[n.ID] = n.Name
			}
		}
	}

	projectIDs := make(map[uint]bool)
	for _, t := range tasks {
		if t.ProjectID != nil {
			projectIDs[*t.ProjectID] = true
		}
	}
	projectNames := map[uint]string{}
	if len(projectIDs) > 0 {
		ids := make([]uint, 0, len(projectIDs))
		for id := range projectIDs {
			ids = append(ids, id)
		}
		var projects []node.Project
		if err := h.db.Where("id IN ?", ids).Find(&projects).Error; err == nil {
			for _, p := range projects {
				projectNames[p.ID] = p.Name
			}
		}
	}
	type taskWithNode struct {
		node.ScanTask
		NodeName    string `json:"node_name"`
		ProjectName string `json:"project_name"`
	}
	out := make([]taskWithNode, 0, len(tasks))
	for _, t := range tasks {
		out = append(out, taskWithNode{ScanTask: t, NodeName: names[deref(t.NodeID)], ProjectName: projectNames[deref(t.ProjectID)]})
	}
	c.JSON(http.StatusOK, gin.H{"total": total, "items": out})
}

func (h *TasksHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var task node.ScanTask
	if err := h.db.First(&task, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	if !taskVisible(c, &task) {
		return
	}

	var logs []string
	key := fmt.Sprintf("scanlog:%d", id)
	ctx := context.Background()
	var logCount int64
	h.db.Model(&node.ScanTaskLog{}).Where("task_id = ?", id).Count(&logCount)
	if logCount > 0 {

		var rows []node.ScanTaskLog
		var offset int64 = 0
		if logCount > 500 {
			offset = logCount - 500
		}
		h.db.Where("task_id = ?", id).Order("id ASC").Offset(int(offset)).Limit(500).Find(&rows)
		for _, r := range rows {
			logs = append(logs, extractLogMessage(r.Line))
		}
	} else if res, err := data.RedisClient().LRange(ctx, key, -200, -1).Result(); err == nil {
		logs = res
	}

	nodeName, projectName := "", ""
	if task.NodeID != nil {
		var n node.ScannerNode
		if err := h.db.Select("name").First(&n, *task.NodeID).Error; err == nil {
			nodeName = n.Name
		}
	}
	if task.ProjectID != nil {
		var p node.Project
		if err := h.db.Select("name").First(&p, *task.ProjectID).Error; err == nil {
			projectName = p.Name
		}
	}
	out := struct {
		node.ScanTask
		NodeName    string `json:"node_name"`
		ProjectName string `json:"project_name"`
	}{ScanTask: task, NodeName: nodeName, ProjectName: projectName}
	c.JSON(http.StatusOK, gin.H{"task": out, "logs": logs})
}

func extractLogMessage(line string) string {
	var wrapper struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(line), &wrapper) == nil && wrapper.Message != "" {
		return wrapper.Message
	}
	return line
}

func (h *TasksHandler) Cancel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var existing node.ScanTask
	if err := h.db.First(&existing, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	if !taskVisible(c, &existing) {
		return
	}
	task, err := h.pub.CancelTask(uint(id))
	if err != nil {
		code := http.StatusBadRequest
		if task == nil && err.Error() == "Task not found" {
			code = http.StatusNotFound
		} else if task == nil {
			code = http.StatusInternalServerError
		}
		c.JSON(code, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, task)
}

func deref(p *uint) uint {
	if p == nil {
		return 0
	}
	return *p
}

func (h *TasksHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var existing node.ScanTask
	if err := h.db.First(&existing, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return
	}
	if !taskVisible(c, &existing) {
		return
	}
	if err := h.pub.DeleteTask(uint(id)); err != nil {
		code := http.StatusBadRequest
		if err.Error() == "Task not found" {
			code = http.StatusNotFound
		} else {
			code = http.StatusInternalServerError
		}
		c.JSON(code, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted", "id": uint(id)})
}

func (h *TasksHandler) Batch(c *gin.Context) {
	var req struct {
		Action string `json:"action"`
		IDs    []uint `json:"ids"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || len(req.IDs) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "ids is required"})
		return
	}
	if len(req.IDs) > 200 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "at most 200 ids per request"})
		return
	}
	switch req.Action {
	case "cancel", "pause", "resume", "retry", "delete":
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown action"})
		return
	}
	ok, failed := 0, 0
	errors := []string{}
	for _, id := range req.IDs {
		var existing node.ScanTask
		if err := h.db.First(&existing, id).Error; err != nil {
			failed++
			continue
		}
		if !taskAccessible(c, &existing) {
			failed++
			if len(errors) < 5 {
				errors = append(errors, "access denied")
			}
			continue
		}
		var err error
		switch req.Action {
		case "cancel":
			_, err = h.pub.CancelTask(id)
		case "pause":
			_, err = h.pub.PauseTask(id)
		case "resume", "retry":
			_, err = h.pub.ResumeTask(id, "manual")
		case "delete":
			err = h.pub.DeleteTask(id)
		default:
			c.JSON(http.StatusBadRequest, gin.H{"error": "Unknown action"})
			return
		}
		if err != nil {
			failed++
			if len(errors) < 5 {
				errors = append(errors, err.Error())
			}
			continue
		}
		ok++
	}
	c.JSON(http.StatusOK, gin.H{"ok": ok, "failed": failed, "errors": errors, "action": req.Action})
}

func taskAccessible(c *gin.Context, task *node.ScanTask) bool {
	if task == nil {
		return false
	}
	if task.ProjectID != nil {
		return auth.CanAccessProject(c, *task.ProjectID)
	}
	u := auth.Current(c)
	return u == nil || u.Role != auth.RoleProject
}

func taskVisible(c *gin.Context, task *node.ScanTask) bool {
	if task == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Task not found"})
		return false
	}
	if !taskAccessible(c, task) {
		c.JSON(http.StatusForbidden, gin.H{"error": "You do not have access to this task"})
		return false
	}
	return true
}
