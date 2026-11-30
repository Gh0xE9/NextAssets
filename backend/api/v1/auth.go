package v1

import (
	"errors"
	"net/http"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/gin-gonic/gin"
)

// AuthHandler login / session endpoints.
type AuthHandler struct {
	svc *auth.Service
}

func NewAuthHandler(svc *auth.Service) *AuthHandler { return &AuthHandler{svc: svc} }

func (h *AuthHandler) RegisterPublic(r gin.IRoutes) {
	r.POST("/login", h.Login)
	r.POST("/logout", h.Logout)
}

func (h *AuthHandler) RegisterPrivate(r gin.IRoutes) {
	r.GET("/me", h.Me)
	r.POST("/password", h.ChangePassword)
}

type loginReq struct {
	Username string `json:"username" binding:"required"`
	Password string `json:"password" binding:"required"`
}

func setSession(c *gin.Context, token string, exp time.Time) {
	secure := c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https"
	http.SetCookie(c.Writer, &http.Cookie{
		Name:     auth.CookieName,
		Value:    token,
		Path:     "/",
		Expires:  exp,
		MaxAge:   int(time.Until(exp).Seconds()),
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteStrictMode,
	})
}

// POST /api/v1/auth/login
func (h *AuthHandler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter the username and password"})
		return
	}
	token, exp, err := h.svc.Login(c.ClientIP(), req.Username, req.Password)
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, auth.ErrLocked) {
			status = http.StatusTooManyRequests
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	setSession(c, token, exp)
	c.JSON(http.StatusOK, gin.H{
		"username":             req.Username,
		"token":                token,
		"expires_at":           exp.Format(time.RFC3339),
		"must_change_password": h.svc.MustChangePassword(),
	})
}

// POST /api/v1/auth/logout
func (h *AuthHandler) Logout(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{Name: auth.CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	c.JSON(http.StatusOK, gin.H{"message": "Signed out"})
}

// GET /api/v1/auth/me
func (h *AuthHandler) Me(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"username":             c.GetString("username"),
		"must_change_password": h.svc.MustChangePassword(),
	})
}

type changePwReq struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

// POST /api/v1/auth/password
func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req changePwReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	token, exp, err := h.svc.ChangePassword(req.OldPassword, req.NewPassword)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	setSession(c, token, exp)
	c.JSON(http.StatusOK, gin.H{"message": "Password changed; other sessions have been signed out", "token": token, "expires_at": exp.Format(time.RFC3339)})
}
