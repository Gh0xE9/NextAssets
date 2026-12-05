package v1

import (
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type NodesHandler struct {
	db *gorm.DB
}

func NewNodesHandler(db *gorm.DB) *NodesHandler {
	return &NodesHandler{db}
}

func (h *NodesHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("", h.List)
	r.POST("", h.Create)
	r.POST("/batch", h.Batch)
	r.GET("/:id", h.Get)
	r.PUT("/:id", h.Update)
	r.DELETE("/:id", h.Delete)
	r.GET("/:id/tasks", h.Tasks)
	r.POST("/:id/revoke", h.Revoke)
	r.POST("/:id/enable", h.Enable)
	r.POST("/:id/disable", h.Disable)
}

type nodeView struct {
	node.ScannerNode
	Enabled        bool  `json:"enabled"`
	TotalTasks     int64 `json:"total_tasks"`
	CompletedTasks int64 `json:"completed_tasks"`
	FailedTasks    int64 `json:"failed_tasks"`
}

func (h *NodesHandler) withStats(nodes []node.ScannerNode) []nodeView {
	type row struct {
		NodeID uint
		Status string
		N      int64
	}
	var rows []row
	h.db.Model(&node.ScanTask{}).Select("node_id, status, count(*) as n").Where("node_id IS NOT NULL").Group("node_id, status").Scan(&rows)
	stats := map[uint]*nodeView{}
	out := make([]nodeView, len(nodes))
	for i, n := range nodes {
		out[i] = nodeView{ScannerNode: n, Enabled: n.DisabledAt == nil}
		stats[n.ID] = &out[i]
	}
	for _, r := range rows {
		v := stats[r.NodeID]
		if v == nil {
			continue
		}
		v.TotalTasks += r.N
		switch r.Status {
		case "completed":
			v.CompletedTasks += r.N
		case "failed":
			v.FailedTasks += r.N
		}
	}
	return out
}

func (h *NodesHandler) List(c *gin.Context) {
	var nodes []node.ScannerNode
	q := h.db.Order("id ASC")
	include := strings.EqualFold(c.Query("include_archived"), "1") || strings.EqualFold(c.Query("include_archived"), "true")
	if !include {
		q = q.Where("archived_at IS NULL")
	}
	if err := q.Find(&nodes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to query nodes"})
		return
	}
	c.JSON(http.StatusOK, h.withStats(nodes))
}

func (h *NodesHandler) Get(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var n node.ScannerNode
	if err := h.db.First(&n, id).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return
	}
	c.JSON(http.StatusOK, h.withStats([]node.ScannerNode{n})[0])
}

type createNodeReq struct {
	Name   string `json:"name" binding:"required"`
	Region string `json:"region"`
	Remark string `json:"remark"`
}

func connectInfo(db *gorm.DB, n *node.ScannerNode, token string) gin.H {
	info := gin.H{
		"id":            n.ID,
		"name":          n.Name,
		"region":        n.Region,
		"token":         token,
		"nats_url":      node.GetSetting(db, "platform.public_nats_url"),
		"scanner_image": node.GetSetting(db, "scanner.image"),
	}
	if node.PerNodeNATS() {

		info["nats_auth"] = "node"
		info["nats_user"] = node.NodeNATSUser(n.ID)
	} else {
		info["nats_auth"] = "token"
		info["nats_token"] = os.Getenv("NEXTASSETS_NATS_TOKEN")
	}
	return info
}

func validNodeName(name string) bool {
	name = strings.TrimSpace(name)
	return name != "" && len([]rune(name)) <= 100
}

func (h *NodesHandler) Create(c *gin.Context) {
	var req createNodeReq
	if err := c.ShouldBindJSON(&req); err != nil || !validNodeName(req.Name) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a node name (up to 100 characters)"})
		return
	}
	token, hash, err := node.NewNodeToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate the token"})
		return
	}
	n := node.ScannerNode{Name: strings.TrimSpace(req.Name), Region: strings.TrimSpace(req.Region), Remark: req.Remark, Token: hash, Status: "unknown"}
	if err := h.db.Create(&n).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create the node"})
		return
	}
	c.JSON(http.StatusOK, connectInfo(h.db, &n, token))
}

type updateNodeReq struct {
	Name   *string `json:"name"`
	Region *string `json:"region"`
	Remark *string `json:"remark"`
}

func (h *NodesHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var req updateNodeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if !validNodeName(*req.Name) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "The node name is required and must be at most 100 characters"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Region != nil {
		updates["region"] = strings.TrimSpace(*req.Region)
	}
	if req.Remark != nil {
		updates["remark"] = *req.Remark
	}
	if len(updates) == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Nothing to update"})
		return
	}
	res := h.db.Model(&node.ScannerNode{}).Where("id = ?", id).Updates(updates)
	if res.Error != nil || res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return
	}
	h.Get(c)
}

func (h *NodesHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var running int64
	h.db.Model(&node.ScanTask{}).Where("node_id = ? AND status IN ?", id, []string{"pending", "dispatched", "running"}).Count(&running)
	force := c.Query("force") == "1"
	if running > 0 && !force {
		c.JSON(http.StatusConflict, gin.H{"error": "This node still has unfinished tasks; cancel them, wait for them to finish, or force-delete to requeue them"})
		return
	}
	requeued := 0
	if running > 0 && force {
		requeued = node.ForceRequeueNodeTasks(h.db, []uint{uint(id)}, "node force-deleted")
	}
	if err := h.db.Delete(&node.ScannerNode{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete the node"})
		return
	}
	node.InvalidateNodeKey(uint(id))
	kicked := node.KickNodeConnections(uint(id))
	c.JSON(http.StatusOK, gin.H{"message": "Deleted", "nats_kicked": kicked, "requeued": requeued, "forced": force})
}

func (h *NodesHandler) Tasks(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var tasks []node.ScanTask
	if err := auth.ScopeProjects(h.db.Model(&node.ScanTask{}), c, "project_id").Where("node_id = ?", id).Order("id DESC").Limit(200).Find(&tasks).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to query tasks"})
		return
	}
	c.JSON(http.StatusOK, tasks)
}

func (h *NodesHandler) Revoke(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	token, hash, err := node.NewNodeToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to generate the token"})
		return
	}
	res := h.db.Model(&node.ScannerNode{}).Where("id = ?", id).Updates(map[string]any{"token": hash, "status": "offline", "updated_at": time.Now()})
	if res.Error != nil || res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return
	}
	node.InvalidateNodeKey(uint(id))
	node.KickNodeConnections(uint(id))
	var n node.ScannerNode
	h.db.First(&n, id)
	c.JSON(http.StatusOK, connectInfo(h.db, &n, token))
}

func (h *NodesHandler) Batch(c *gin.Context) {
	var req struct {
		Action string `json:"action"`
		IDs    []uint `json:"ids"`
		Force  bool   `json:"force"`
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
	ok, failed, requeued := 0, 0, 0
	errors := []string{}
	var forcedIDs []uint
	for _, id := range req.IDs {
		var running int64
		h.db.Model(&node.ScanTask{}).Where("node_id = ? AND status IN ?", id, []string{"pending", "dispatched", "running"}).Count(&running)
		if running > 0 && !req.Force {
			failed++
			if len(errors) < 5 {
				errors = append(errors, "node still has unfinished tasks")
			}
			continue
		}
		if running > 0 && req.Force {
			requeued += node.ForceRequeueNodeTasks(h.db, []uint{id}, "node force-deleted")
		}
		res := h.db.Delete(&node.ScannerNode{}, id)
		if res.Error != nil || res.RowsAffected == 0 {
			failed++
			continue
		}
		node.InvalidateNodeKey(id)
		node.KickNodeConnections(id)
		ok++
	}
	_ = forcedIDs
	c.JSON(http.StatusOK, gin.H{"ok": ok, "failed": failed, "requeued": requeued, "forced": req.Force, "errors": errors, "action": "delete"})
}

func (h *NodesHandler) Enable(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	n, err := node.EnableNode(h.db, uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
		return
	}
	usable, _ := node.CountEligible(h.db)
	c.JSON(http.StatusOK, gin.H{"ok": true, "enabled": true, "id": n.ID, "usable_nodes": usable, "node": h.withStats([]node.ScannerNode{*n})[0]})
}

func (h *NodesHandler) Disable(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var before int64
	h.db.Model(&node.ScanTask{}).Where("node_id = ? AND status IN ?", id, []string{"dispatched", "running"}).Count(&before)
	n, requeued, err := node.DisableNode(h.db, uint(id))
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			c.JSON(http.StatusNotFound, gin.H{"error": "Node not found"})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	usable, _ := node.CountEligible(h.db)
	out := gin.H{
		"ok": true, "enabled": false, "id": n.ID, "usable_nodes": usable,
		"requeued": requeued, "in_flight": before,
		"node": h.withStats([]node.ScannerNode{*n})[0],
	}
	if usable == 0 {
		out["warning"] = "No eligible scanner nodes remain; new scans will stay queued until a node is enabled or comes online"
	}
	c.JSON(http.StatusOK, out)
}
