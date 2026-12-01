package v1

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/mcptoken"
	"github.com/gin-gonic/gin"
)

type MCPTokenHandler struct {
	tokens *mcptoken.Service
}

func NewMCPTokenHandler(tokens *mcptoken.Service) *MCPTokenHandler {
	return &MCPTokenHandler{tokens: tokens}
}

func (h *MCPTokenHandler) RegisterRoutes(r gin.IRoutes) {
	r.GET("", h.List)
	r.POST("", h.Create)
	r.DELETE("/:id", h.Revoke)
}

func (h *MCPTokenHandler) List(c *gin.Context) {
	u := auth.Current(c)
	if u == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not signed in", "code": "unauthenticated"})
		return
	}
	items, err := h.tokens.List(u.ID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list tokens"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"items": items, "total": len(items)})
}

type createMCPTokenReq struct {
	Name          string `json:"name"`
	ExpiresInDays int    `json:"expires_in_days"`
}

func (h *MCPTokenHandler) Create(c *gin.Context) {
	u := auth.Current(c)
	if u == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not signed in", "code": "unauthenticated"})
		return
	}
	var req createMCPTokenReq
	_ = c.ShouldBindJSON(&req)
	created, err := h.tokens.Create(u.ID, mcptoken.CreateInput{Name: req.Name, ExpiresInDays: req.ExpiresInDays})
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// Raw token is returned once here and is never written to logs.
	c.JSON(http.StatusOK, created)
}

func (h *MCPTokenHandler) Revoke(c *gin.Context) {
	u := auth.Current(c)
	if u == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not signed in", "code": "unauthenticated"})
		return
	}
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	if err := h.tokens.Revoke(u.ID, uint(id)); err != nil {
		if errors.Is(err, mcptoken.ErrNotFound) {
			c.JSON(http.StatusNotFound, gin.H{"error": "Token not found"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to revoke the token"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Revoked"})
}
