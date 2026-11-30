package middleware

import (
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/gin-gonic/gin"
)

// tokenFromRequest reads "Authorization: Bearer <jwt>" or the session cookie.
func tokenFromRequest(c *gin.Context) (string, bool) {
	if h := c.GetHeader("Authorization"); h != "" {
		if t, ok := strings.CutPrefix(h, "Bearer "); ok {
			return strings.TrimSpace(t), false
		}
	}
	if ck, err := c.Cookie(auth.CookieName); err == nil && ck != "" {
		return ck, true
	}
	return "", false
}

// sameOrigin rejects cookie-authenticated writes coming from another site
// (defence in depth on top of SameSite=Strict).
func sameOrigin(c *gin.Context) bool {
	origin := c.GetHeader("Origin")
	if origin == "" {
		origin = c.GetHeader("Referer")
	}
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return strings.EqualFold(u.Host, c.Request.Host)
}

// Auth protects every route it is attached to. Paths in public are skipped.
func Auth(svc *auth.Service, public ...string) gin.HandlerFunc {
	skip := map[string]bool{}
	for _, p := range public {
		skip[p] = true
	}
	return func(c *gin.Context) {
		if skip[c.FullPath()] || skip[c.Request.URL.Path] {
			c.Next()
			return
		}
		tok, fromCookie := tokenFromRequest(c)
		if tok == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Not signed in", "code": "unauthenticated"})
			return
		}
		claims, err := svc.Verify(tok)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error(), "code": "unauthenticated"})
			return
		}
		if fromCookie && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && !sameOrigin(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Cross-site request rejected"})
			return
		}
		c.Set("username", claims.Username)
		c.Next()
	}
}

// Audit logs every state-changing API call with the acting user.
func Audit() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Next()
		switch c.Request.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
			return
		}
		user, _ := c.Get("username")
		if user == nil {
			user = "-"
		}
		log.Printf("[audit] user=%v ip=%s %s %s -> %d", user, c.ClientIP(), c.Request.Method, c.Request.URL.Path, c.Writer.Status())
	}
}
