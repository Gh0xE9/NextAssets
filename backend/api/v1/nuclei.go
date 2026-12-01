package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/nuclei"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// NucleiHandler serves the Nuclei template library. The templates are carried
// in scan-task payloads and executed by the nuclei engine on scanner nodes.
type NucleiHandler struct {
	db *gorm.DB
}

func NewNucleiHandler(db *gorm.DB) *NucleiHandler {
	_ = nuclei.Ensure(db)
	return &NucleiHandler{db: db}
}

func (h *NucleiHandler) RegisterRoutes(r gin.IRouter) {
	r.GET("/nuclei/templates", h.List)
	r.POST("/nuclei/templates/import", h.Import)
	r.PUT("/nuclei/templates/:id/enabled", h.SetEnabled)
	r.DELETE("/nuclei/templates/:id", h.Delete)
	r.GET("/nuclei/status", h.Status)
}

func (h *NucleiHandler) List(c *gin.Context) {
	var enabled *bool
	if s := strings.TrimSpace(c.Query("enabled")); s != "" {
		v := s == "true" || s == "1"
		enabled = &v
	}
	rows, err := nuclei.List(h.db, c.Query("q"), c.Query("severity"), enabled)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list templates"})
		return
	}
	type tplRow struct {
		nuclei.Template
		Size int `json:"size"`
	}
	out := make([]tplRow, 0, len(rows))
	counts := map[string]int64{}
	for _, r := range rows {
		out = append(out, tplRow{Template: r, Size: len(r.Raw)})
		if r.Enabled {
			counts[r.Severity]++
		}
	}
	c.JSON(http.StatusOK, gin.H{"items": out, "total": len(rows), "enabled_by_severity": counts})
}

// Import accepts Nuclei YAML; multiple documents separated by --- are imported
// in one call.
func (h *NucleiHandler) Import(c *gin.Context) {
	var req struct {
		Text string `json:"text"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Paste Nuclei template YAML in the text field"})
		return
	}
	created, warns, err := nuclei.Import(h.db, req.Text)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "warnings": warns})
		return
	}
	c.JSON(http.StatusOK, gin.H{"created": created, "warnings": warns})
}

func (h *NucleiHandler) SetEnabled(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if err := nuclei.SetEnabled(h.db, uint(id), req.Enabled); err != nil {
		status := http.StatusBadRequest
		if err == gorm.ErrRecordNotFound {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": "Template not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "enabled": req.Enabled})
}

func (h *NucleiHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	if err := nuclei.Delete(h.db, uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Delete failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Status reports how many templates are enabled so the task wizard can show it.
func (h *NucleiHandler) Status(c *gin.Context) {
	var total, enabled int64
	h.db.Model(&nuclei.Template{}).Count(&total)
	h.db.Model(&nuclei.Template{}).Where("enabled = ?", true).Count(&enabled)
	c.JSON(http.StatusOK, gin.H{"total": total, "enabled": enabled, "bundle_cap_bytes": nuclei.MaxBundleBytes})
}
