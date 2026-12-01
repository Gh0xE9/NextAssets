package v1

import (
	"net/http"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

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

func publicSettings(db *gorm.DB) map[string]string {
	all := node.GetSettings(db)
	out := make(map[string]string, len(all))
	for k, v := range all {
		if reservedKey(k) {
			continue
		}
		if node.SecretKeys[k] {
			v = node.MaskSecret(v)
			// The model API key is never echoed, not even its last characters.
			if k == "ai.api_key" && v != "" {
				v = "********"
			}
		}
		out[k] = v
	}
	return out
}

func (h *SettingsHandler) List(c *gin.Context) {
	c.JSON(http.StatusOK, publicSettings(h.db))
}

type updateSettingsReq struct {
	Settings map[string]string `json:"settings" binding:"required"`
	Clear    []string          `json:"clear"`
}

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
			continue 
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
