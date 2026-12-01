package v1

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/fingerprint"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// FingerprintHandler serves the user-maintained fingerprint library.
type FingerprintHandler struct {
	db *gorm.DB
}

func NewFingerprintHandler(db *gorm.DB) *FingerprintHandler {
	_ = fingerprint.Ensure(db)
	return &FingerprintHandler{db: db}
}

func (h *FingerprintHandler) RegisterRoutes(r gin.IRouter) {
	r.GET("/fingerprints", h.List)
	r.POST("/fingerprints", h.Create)
	r.POST("/fingerprints/import", h.Import)
	r.POST("/fingerprints/test", h.Test)
	r.PUT("/fingerprints/:id", h.Update)
	r.PUT("/fingerprints/:id/enabled", h.SetEnabled)
	r.DELETE("/fingerprints/:id", h.Delete)
}

func (h *FingerprintHandler) List(c *gin.Context) {
	var enabled *bool
	if s := strings.TrimSpace(c.Query("enabled")); s != "" {
		v := s == "true" || s == "1"
		enabled = &v
	}
	rows, err := fingerprint.List(h.db, c.Query("q"), c.Query("category"), enabled)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list fingerprint rules"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": len(rows)})
}

func (h *FingerprintHandler) Create(c *gin.Context) {
	var req fingerprint.Rule
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	row, err := fingerprint.Create(h.db, req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *FingerprintHandler) Update(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	var req fingerprint.Rule
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	row, err := fingerprint.Update(h.db, uint(id), req)
	if err != nil {
		status := http.StatusBadRequest
		if err == gorm.ErrRecordNotFound {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, row)
}

func (h *FingerprintHandler) SetEnabled(c *gin.Context) {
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
	if err := fingerprint.SetEnabled(h.db, uint(id), req.Enabled); err != nil {
		status := http.StatusBadRequest
		if err == gorm.ErrRecordNotFound {
			status = http.StatusNotFound
		}
		c.JSON(status, gin.H{"error": "Rule not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "enabled": req.Enabled})
}

func (h *FingerprintHandler) Delete(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil || id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ID"})
		return
	}
	if err := fingerprint.Delete(h.db, uint(id)); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Delete failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Import accepts a YAML list or JSON array of rules pasted in the console.
func (h *FingerprintHandler) Import(c *gin.Context) {
	var req struct {
		Text string `json:"text"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Text) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Paste rule YAML or JSON in the text field"})
		return
	}
	created, errs, err := fingerprint.Import(h.db, req.Text)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"created": created, "errors": errs})
}

// Test runs the enabled rules against a pasted response offline.
func (h *FingerprintHandler) Test(c *gin.Context) {
	var req fingerprint.TestRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	hits, err := fingerprint.TestAll(h.db, req)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Test failed"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"matches": hits, "total": len(hits)})
}
