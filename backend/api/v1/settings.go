package v1

import (
	"net/http"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// SettingsHandler 系统配置接口（全部配置入库，前端可视化管理）
//
// 密钥类配置(云 SecretId/SecretKey、AI Key)只写不读:GET 只返回掩码,
// PUT 时空值或未修改的掩码表示保留原值,显式清除需放进 clear 列表。
// auth.* 为登录模块保留键,此接口既不返回也不允许写入。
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

func reservedKey(k string) bool { return strings.HasPrefix(k, "auth.") }

// publicSettings 返回可展示的配置视图
func publicSettings(db *gorm.DB) map[string]string {
	all := node.GetSettings(db)
	out := make(map[string]string, len(all))
	for k, v := range all {
		if reservedKey(k) {
			continue
		}
		if node.SecretKeys[k] {
			v = node.MaskSecret(v)
		}
		out[k] = v
	}
	return out
}

// GET /settings → 全部配置（含默认值,密钥只返回掩码）
func (h *SettingsHandler) List(c *gin.Context) {
	c.JSON(http.StatusOK, publicSettings(h.db))
}

type updateSettingsReq struct {
	Settings map[string]string `json:"settings" binding:"required"`
	Clear    []string          `json:"clear"`
}

// PUT /settings {"settings":{"cloud.region":"...", ...}, "clear":["ai.api_key"]}
func (h *SettingsHandler) Update(c *gin.Context) {
	var req updateSettingsReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	kv := make(map[string]string, len(req.Settings))
	for k, v := range req.Settings {
		if reservedKey(k) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Reserved setting cannot be changed: " + k})
			return
		}
		v = strings.TrimSpace(v)
		if node.SecretKeys[k] && (v == "" || node.IsMasked(v)) {
			continue // 未修改
		}
		if msg := validateSetting(k, v); msg != "" {
			c.JSON(http.StatusBadRequest, gin.H{"error": msg})
			return
		}
		kv[k] = v
	}
	for _, k := range req.Clear {
		if node.SecretKeys[k] {
			kv[k] = ""
		}
	}
	if err := node.SaveSettings(h.db, kv); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Save failed"})
		return
	}
	c.JSON(http.StatusOK, publicSettings(h.db))
}
