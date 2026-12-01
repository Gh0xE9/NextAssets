package mcp

import (
	"encoding/json"
	"net"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/mcptoken"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

const (
	serverName    = "nextassets"
	serverVersion = "0.0.1"
	// Path is the Streamable HTTP endpoint on the platform (same port as the UI).
	Path = "/mcp"
)

const instructions = "NextAssets MCP server. Every tool call is authenticated as the token owner and uses the same RBAC as the console (admin, readonly, project). Read-only tokens can only list or get data and export when the console already allows it; they cannot create, update, delete, start scans, or change settings or users. Project-only tokens are limited to their assigned projects. Tool results never include platform secrets, passwords, cloud keys, vendor API keys, or raw access tokens after they have been issued."

// Platform hosts the official MCP server and dispatches tools through the
// existing HTTP API so authorization stays in the API middleware and handlers.
type Platform struct {
	Auth   *auth.Service
	Tokens *mcptoken.Service
	API    http.Handler
}

// Handler returns the Streamable HTTP endpoint as specified by the MCP spec.
// Clients send JSON-RPC on POST with Authorization: Bearer <mcp-token>.
func (p *Platform) Handler() http.Handler {
	inner := mcpsdk.NewStreamableHTTPHandler(func(r *http.Request) *mcpsdk.Server {
		u := auth.UserFromContext(r.Context())
		if u == nil {
			return p.emptyServer()
		}
		return p.NewServer(u)
	}, &mcpsdk.StreamableHTTPOptions{
		Stateless:    true,
		JSONResponse: true,
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !OriginAllowed(r) {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"jsonrpc": "2.0",
				"error":   map[string]any{"code": -32000, "message": "Origin not allowed"},
			})
			return
		}
		u, err := p.authenticate(r)
		if err != nil {
			w.Header().Set("WWW-Authenticate", `Bearer realm="NextAssets MCP"`)
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": err.Error(), "code": "unauthenticated"})
			return
		}
		r = r.WithContext(auth.WithUser(r.Context(), u))
		inner.ServeHTTP(w, r)
	})
}

func (p *Platform) emptyServer() *mcpsdk.Server {
	return mcpsdk.NewServer(&mcpsdk.Implementation{Name: serverName, Title: "NextAssets", Version: serverVersion}, nil)
}

func (p *Platform) NewServer(u *auth.User) *mcpsdk.Server {
	s := mcpsdk.NewServer(&mcpsdk.Implementation{
		Name:        serverName,
		Title:       "NextAssets",
		Description: "Official NextAssets platform MCP server",
		Version:     serverVersion,
	}, &mcpsdk.ServerOptions{Instructions: instructions})
	p.registerTools(s, u)
	return s
}

func (p *Platform) authenticate(r *http.Request) (*auth.User, error) {
	h := r.Header.Get("Authorization")
	tok, ok := strings.CutPrefix(h, "Bearer ")
	if !ok {
		tok, ok = strings.CutPrefix(h, "bearer ")
	}
	tok = strings.TrimSpace(tok)
	if !ok || tok == "" {
		return nil, mcptoken.ErrInvalidToken
	}
	u, _, err := p.Tokens.Verify(tok)
	return u, err
}

// OriginAllowed implements the Streamable HTTP DNS-rebinding check: a missing
// Origin is allowed (typical desktop MCP clients); a present Origin must match
// the request host, a loopback origin, or NEXTASSETS_MCP_ALLOWED_ORIGINS.
func OriginAllowed(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" {
		return false
	}
	reqHost := r.Host
	if host, _, err := net.SplitHostPort(reqHost); err == nil {
		reqHost = host
	}
	origHost := u.Host
	if host, _, err := net.SplitHostPort(origHost); err == nil {
		origHost = host
	}
	if strings.EqualFold(origHost, reqHost) {
		return true
	}
	if isLoopbackHost(origHost) {
		return true
	}
	for _, allowed := range allowedOrigins() {
		if strings.EqualFold(allowed, origin) || strings.EqualFold(allowed, u.Host) || strings.EqualFold(allowed, origHost) {
			return true
		}
	}
	return false
}

func isLoopbackHost(host string) bool {
	h := strings.Trim(host, "[]")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	ip := net.ParseIP(h)
	return ip != nil && ip.IsLoopback()
}

func allowedOrigins() []string {
	v := strings.TrimSpace(os.Getenv("NEXTASSETS_MCP_ALLOWED_ORIGINS"))
	if v == "" {
		return nil
	}
	var out []string
	for _, p := range strings.Split(v, ",") {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}
