package v1

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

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
	r.GET("/:id", h.Get)
	r.POST("/:id/cancel", h.Cancel)
	r.POST("/:id/pause", h.control(func(id uint) (*node.ScanTask, error) { return h.pub.PauseTask(id) }))
	r.POST("/:id/resume", h.control(func(id uint) (*node.ScanTask, error) { return h.pub.ResumeTask(id, "manual") }))
	r.POST("/:id/retry", h.control(func(id uint) (*node.ScanTask, error) { return h.pub.ResumeTask(id, "manual") }))
}

// control 暂停 / 恢复 / 重试的公共处理
func (h *TasksHandler) control(fn func(uint) (*node.ScanTask, error)) gin.HandlerFunc {
	return func(c *gin.Context) {
		id, err := strconv.ParseUint(c.Param("id"), 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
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

// Create 创建并下发扫描任务
func (h *TasksHandler) Create(c *gin.Context) {
	var req node.TaskRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: targets is required"})
		return
	}
	// slice=true:目标切片轮询分配给所有在线节点,多引擎并行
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

// List 任务列表（最新优先，带节点名）
func (h *TasksHandler) List(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	// Count 与 Find 必须用独立的查询链,复用同一链会导致条件/语句污染(GORM session 复用问题)
	buildQuery := func() *gorm.DB {
		q := h.db.Model(&node.ScanTask{})
		if ps := c.Query("project_id"); ps != "" {
			pid, err := strconv.ParseUint(ps, 10, 64)
			if err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters: invalid project_id"})
				return nil
			}
			q = q.Where("project_id = ?", pid)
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
	// 附加节点名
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
	// 附加项目名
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

// Get 任务详情（含 redis scanlog:<id> 最近 200 行日志）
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
	// 日志以数据库为准(全量持久化),Redis 仅作实时尾读补充
	var logs []string
	key := fmt.Sprintf("scanlog:%d", id)
	ctx := context.Background()
	var logCount int64
	h.db.Model(&node.ScanTaskLog{}).Where("task_id = ?", id).Count(&logCount)
	if logCount > 0 {
		// 时间正序返回(最新在底部,配合前端自动滚动);最多取最近 500 行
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
	// 与列表保持一致:附带节点名与项目名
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

// extractLogMessage 从信封 JSON 中提取纯文本消息(非 JSON 行原样返回)
func extractLogMessage(line string) string {
	var wrapper struct {
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(line), &wrapper) == nil && wrapper.Message != "" {
		return wrapper.Message
	}
	return line
}

// Cancel 取消任务
func (h *TasksHandler) Cancel(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	task, err := h.pub.CancelTask(uint(id))
	if err != nil {
		if task == nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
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
