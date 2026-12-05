package middleware

import (
	"log"
	"net/http"
	"net/url"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/gin-gonic/gin"
)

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
		if u := auth.UserFromContext(c.Request.Context()); u != nil && u.Enabled {
			auth.SetContext(c, u, &auth.Claims{Username: u.Username, UserID: u.ID, Role: u.Role, Version: u.TokenVersion})
			c.Next()
			return
		}
		tok, fromCookie := tokenFromRequest(c)
		if tok == "" {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "Not signed in", "code": "unauthenticated"})
			return
		}
		claims, user, err := svc.Verify(tok)
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": err.Error(), "code": "unauthenticated"})
			return
		}
		if fromCookie && c.Request.Method != http.MethodGet && c.Request.Method != http.MethodHead && !sameOrigin(c) {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "Cross-site request rejected"})
			return
		}
		auth.SetContext(c, user, claims)
		c.Next()
	}
}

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
		log.Printf("[audit] user=%v role=%s ip=%s %s %s -> %d", user, c.GetString("role"), c.ClientIP(), c.Request.Method, c.Request.URL.Path, c.Writer.Status())
	}
}

// Authorize enforces role rules after Auth. Read-only accounts cannot
// mutate; project-only accounts cannot manage the platform; only
// administrators manage users, settings and nodes.
func Authorize() gin.HandlerFunc {
	return func(c *gin.Context) {
		u := auth.Current(c)
		if u == nil {
			c.Next()
			return
		}
		path := c.FullPath()
		if path == "" {
			path = c.Request.URL.Path
		}
		method := c.Request.Method

		// Every signed-in user, including read-only, may manage their own
		// MCP / personal access tokens. Handlers are scoped to the caller.
		if strings.HasPrefix(path, "/api/v1/mcp/tokens") {
			c.Next()
			return
		}

		if strings.HasPrefix(path, "/api/v1/users") || strings.HasPrefix(path, "/api/users") {
			if !u.IsAdmin() {
				forbid(c, "Only administrators can manage users")
				return
			}
			c.Next()
			return
		}

		if isAdminWritePath(path, method) && !u.IsAdmin() {
			forbid(c, "Only administrators can change platform settings, nodes or cloud resources")
			return
		}

		if isMutating(method, path) && !u.CanWrite() {
			forbid(c, "This account is read-only")
			return
		}
		c.Next()
	}
}

func isMutating(method, path string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	// Query/export/report endpoints use POST but do not change state.
	switch path {
	case "/api/v1/assets/query", "/api/v1/assets/export",
		"/api/v1/auth/password", "/api/v1/auth/logout",
		"/api/v1/passive/count", "/api/v1/passive/parse-targets",
		"/api/v1/passive/assets/targets",
		// The assistant endpoints only relay chat; every tool call inside is
		// authorized again as the same user by the shared tool registry.
		"/api/v1/ai/agent/chat", "/api/v1/ai/agent/actions/:key",
		"/api/v1/ai/agent/sessions", "/api/v1/ai/agent/sessions/:key",
		"/api/v1/ai/chat", "/api/v1/ai/chat/sessions", "/api/v1/ai/chat/sessions/:key":
		return false
	}
	if strings.HasSuffix(path, "/export") || strings.HasSuffix(path, "/report") || strings.HasSuffix(path, "/query") {
		return false
	}
	return true
}

func isAdminWritePath(path, method string) bool {
	if method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions {
		return false
	}
	prefixes := []string{
		"/api/v1/settings",
		"/api/v1/cloud",
		"/api/v1/autoscale",
		"/api/v1/nodes",
		"/api/v1/fingerprints",
		"/api/v1/nuclei",
		"/api/v1/notify/test",
		"/api/v1/ai/test",
		"/api/ai/test",
		"/api/v1/ai/agent/test",
		"/api/v1/watch/run",
		"/api/v1/dashboard/cache/clear",
	}
	for _, p := range prefixes {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

func forbid(c *gin.Context, msg string) {
	c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": msg, "code": "forbidden"})
}
