package v1

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strconv"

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
	r.DELETE("/:id", h.Delete)
	r.GET("/:id/tasks", h.Tasks)
	r.POST("/:id/revoke", h.Revoke)
}

func randomToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// List 节点列表
func (h *NodesHandler) List(c *gin.Context) {
	var nodes []node.ScannerNode
	if err := h.db.Order("id ASC").Find(&nodes).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询节点失败"})
		return
	}
	c.JSON(http.StatusOK, nodes)
}

type createNodeReq struct {
	Name   string `json:"name" binding:"required"`
	Region string `json:"region"`
}

// Create 创建节点，token 只在响应中返回一次
func (h *NodesHandler) Create(c *gin.Context) {
	var req createNodeReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	token, err := randomToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成token失败"})
		return
	}
	n := node.ScannerNode{Name: req.Name, Region: req.Region, Token: token, Status: "unknown"}
	if err := h.db.Create(&n).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "创建节点失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"id":     n.ID,
		"name":   n.Name,
		"region": n.Region,
		"token":  token, // 仅此一次返回
	})
}

// Delete 删除节点
func (h *NodesHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if err := h.db.Delete(&node.ScannerNode{}, id).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "删除节点失败"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "删除成功"})
}

// Tasks 节点下的任务列表
func (h *NodesHandler) Tasks(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	var tasks []node.ScanTask
	if err := h.db.Where("node_id = ?", id).Order("id DESC").Find(&tasks).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "查询任务失败"})
		return
	}
	c.JSON(http.StatusOK, tasks)
}

// Revoke 重新生成节点 token（旧 token 失效）
func (h *NodesHandler) Revoke(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	token, err := randomToken()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "生成token失败"})
		return
	}
	res := h.db.Model(&node.ScannerNode{}).Where("id = ?", id).Update("token", token)
	if res.Error != nil || res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "节点不存在"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"token": token}) // 仅此一次返回
}
