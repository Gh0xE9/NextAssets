package v1

import (
	"net/http"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SettingsHandler 系统配置接口（全部配置入库，前端可视化管理）
type SettingsHandler struct {
	db *gorm.DB
}

func NewSettingsHandler(db *gorm.DB) *SettingsHandler {
	return &SettingsHandler{db}
}

func (h *SettingsHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("", h.List)
	r.PUT("", h.Update)
}

// GET /settings → 全部配置（含默认值）
func (h *SettingsHandler) List(c *gin.Context) {
	c.JSON(http.StatusOK, node.GetSettings(h.db))
}

type updateSettingsReq struct {
	Settings map[string]string `json:"settings" binding:"required"`
}

// PUT /settings {"settings":{"cloud.secret_id":"...", ...}}
func (h *SettingsHandler) Update(c *gin.Context) {
	var req updateSettingsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "参数错误"})
		return
	}
	if err := node.SaveSettings(h.db, req.Settings); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "保存失败: " + err.Error()})
		return
	}
	c.JSON(http.StatusOK, node.GetSettings(h.db))
}
