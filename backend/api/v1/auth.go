package v1

import (
	"errors"
	"net/http"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/gin-gonic/gin"
)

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

func (h *AuthHandler) Login(c *gin.Context) {
	var req loginReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter the username and password"})
		return
	}
	token, exp, user, err := h.svc.Login(c.ClientIP(), req.Username, req.Password)
	if err != nil {
		status := http.StatusUnauthorized
		if errors.Is(err, auth.ErrLocked) {
			status = http.StatusTooManyRequests
		}
		if errors.Is(err, auth.ErrDisabled) {
			status = http.StatusForbidden
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	setSession(c, token, exp)
	body := auth.SessionView(user)
	body["token"] = token
	body["expires_at"] = exp.Format(time.RFC3339)
	c.JSON(http.StatusOK, body)
}

func (h *AuthHandler) Logout(c *gin.Context) {
	http.SetCookie(c.Writer, &http.Cookie{Name: auth.CookieName, Value: "", Path: "/", MaxAge: -1, HttpOnly: true, SameSite: http.SameSiteStrictMode})
	c.JSON(http.StatusOK, gin.H{"message": "Signed out"})
}

func (h *AuthHandler) Me(c *gin.Context) {
	u := auth.Current(c)
	if u == nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": "Not signed in", "code": "unauthenticated"})
		return
	}
	c.JSON(http.StatusOK, auth.SessionView(u))
}

type changePwReq struct {
	OldPassword string `json:"old_password" binding:"required"`
	NewPassword string `json:"new_password" binding:"required"`
}

func (h *AuthHandler) ChangePassword(c *gin.Context) {
	var req changePwReq
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	token, exp, err := h.svc.ChangePassword(auth.CurrentID(c), req.OldPassword, req.NewPassword)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	setSession(c, token, exp)
	c.JSON(http.StatusOK, gin.H{"message": "Password changed; other sessions have been signed out", "token": token, "expires_at": exp.Format(time.RFC3339)})
}
