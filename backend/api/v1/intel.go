package v1

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/intel"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// IntelHandler serves enterprise-intel lookups (ICP filings, equity structure).
type IntelHandler struct {
	svc *intel.Service
}

func NewIntelHandler(db *gorm.DB) *IntelHandler {
	_ = intel.Ensure(db)
	return &IntelHandler{svc: intel.NewService(db)}
}

func (h *IntelHandler) RegisterRoutes(r gin.IRouter) {
	r.GET("/status", h.Status)
	r.POST("/icp", h.ICP)
	r.POST("/equity", h.Equity)
	r.GET("/history", h.History)
	r.DELETE("/history", h.ClearHistory)
	r.POST("/test", h.Test)
}

func intelActor(c *gin.Context) intel.Actor {
	var a intel.Actor
	if u := auth.Current(c); u != nil {
		a = intel.Actor{ID: u.ID, Username: u.Username}
	}
	return a
}

// intelError maps service errors to responses without leaking credentials.
func intelError(c *gin.Context, err error) {
	if err == nil {
		return
	}
	var pe *intel.ProviderError
	switch {
	case errors.Is(err, intel.ErrNotConfigured):
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enterprise intel credentials are not configured (Settings → Enterprise intel)", "code": "not_configured"})
	case errors.Is(err, intel.ErrUnsupported):
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "code": "unsupported"})
	case errors.As(err, &pe):
		c.JSON(http.StatusBadGateway, gin.H{"error": err.Error(), "code": "vendor_error"})
	default:
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
	}
}

func (h *IntelHandler) Status(c *gin.Context) {
	c.JSON(http.StatusOK, h.svc.Status())
}

func (h *IntelHandler) ICP(c *gin.Context) {
	var req struct {
		Keyword string `json:"keyword"`
		Refresh bool   `json:"refresh"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	res, err := h.svc.ICP(c.Request.Context(), req.Keyword, req.Refresh, intelActor(c))
	if err != nil {
		intelError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *IntelHandler) Equity(c *gin.Context) {
	var req struct {
		Company string `json:"company"`
		Level   int    `json:"level"`
		Refresh bool   `json:"refresh"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	res, err := h.svc.Equity(c.Request.Context(), req.Company, req.Level, req.Refresh, intelActor(c))
	if err != nil {
		intelError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}

func (h *IntelHandler) History(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	rows, total, err := h.svc.History(limit, offset)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list queries"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": rows, "total": total})
}

func (h *IntelHandler) ClearHistory(c *gin.Context) {
	if !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can clear the query history"})
		return
	}
	if err := h.svc.ClearHistory(); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to clear the query history"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

// Test validates the stored credentials of one provider. It is admin-only
// because it makes an outbound call with the platform's paid keys.
func (h *IntelHandler) Test(c *gin.Context) {
	if !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can test enterprise intel credentials"})
		return
	}
	var req struct {
		Provider string `json:"provider"`
	}
	_ = c.ShouldBindJSON(&req)
	res, err := h.svc.Test(c.Request.Context(), req.Provider)
	if err != nil {
		intelError(c, err)
		return
	}
	c.JSON(http.StatusOK, res)
}
