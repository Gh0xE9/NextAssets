package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	naMCP "github.com/Gh0xE9/NextAssets/backend/mcp"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// Handler serves /api/v1/ai/agent.
type Handler struct {
	DB       *gorm.DB
	Runner   *Runner
	Validate func(base string) error
}

// NewHandler wires the assistant to the shared MCP tool registry.
func NewHandler(db *gorm.DB, p *naMCP.Platform, validate func(string) error) *Handler {
	h := &Handler{DB: db, Validate: validate}
	h.Runner = &Runner{
		DB:       db,
		Registry: p.ToolsFor,
		Provider: h.provider,
		MaxSteps: 12,
		MaxStepsFunc: func() int {
			if n, err := strconv.Atoi(node.GetSetting(db, "ai.max_steps")); err == nil && n >= 1 && n <= 30 {
				return n
			}
			return 12
		},
	}
	return h
}

func (h *Handler) RegisterRoutes(r gin.IRouter) {
	r.GET("/status", h.status)
	r.POST("/test", h.test)
	r.GET("/sessions", h.listSessions)
	r.POST("/sessions", h.createSession)
	r.GET("/sessions/:key", h.getSession)
	r.DELETE("/sessions/:key", h.deleteSession)
	r.POST("/chat", h.chat)
	r.POST("/actions/:key", h.resolve)
	r.GET("/audit", h.listAudit)
}

func (h *Handler) config() (ProviderConfig, bool) {
	cfg := ProviderConfig{
		Kind:    node.GetSetting(h.DB, "ai.provider"),
		BaseURL: strings.TrimRight(node.GetSetting(h.DB, "ai.api_base"), "/"),
		APIKey:  node.GetSetting(h.DB, "ai.api_key"),
		Model:   node.GetSetting(h.DB, "ai.model"),
	}
	return cfg, cfg.BaseURL != "" && cfg.APIKey != "" && cfg.Model != ""
}

func (h *Handler) provider() (Provider, error) {
	if node.GetSetting(h.DB, "ai.enabled") != "true" {
		return nil, errors.New("ai_disabled")
	}
	cfg, ok := h.config()
	if !ok {
		return nil, errors.New("ai_not_configured")
	}
	if h.Validate != nil {
		if err := h.Validate(cfg.BaseURL); err != nil {
			return nil, err
		}
	}
	return NewProvider(cfg)
}

func (h *Handler) status(c *gin.Context) {
	u := auth.Current(c)
	cfg, configured := h.config()
	ts := h.Runner.tools(u)
	ro := 0
	for _, e := range ts.entries {
		if IsReadOnlyTool(e.Tool) {
			ro++
		}
	}
	kind := cfg.Kind
	if kind == "" {
		kind = "openai_compatible"
	}
	c.JSON(http.StatusOK, gin.H{
		"enabled":    node.GetSetting(h.DB, "ai.enabled") == "true",
		"configured": configured,
		"provider":   kind,
		"model":      cfg.Model,
		"role":       u.Role,
		"is_admin":   u.IsAdmin(),
		"can_write":  u.CanWrite(),
		"tools":      len(ts.entries),
		"read_tools": ro,
		"forms":      ts.forms,
	})
}

// test checks reachability and that the endpoint accepts a function-calling
// request. It sends a fixed probe and no platform data.
func (h *Handler) test(c *gin.Context) {
	if !auth.IsAdmin(c) {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can test the model connection", "code": "forbidden"})
		return
	}
	cfg, ok := h.config()
	if !ok {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "Save the API Base, API Key and model first"})
		return
	}
	if h.Validate != nil {
		if err := h.Validate(cfg.BaseURL); err != nil {
			c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
			return
		}
	}
	p, err := NewProvider(cfg)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 30*time.Second)
	defer cancel()
	start := time.Now()
	resp, err := p.Chat(ctx, ChatRequest{
		Messages: []Message{{Role: "user", Content: "Call the ping tool once."}},
		Tools:    []ToolDef{{Name: "ping", Description: "Connectivity probe.", Parameters: map[string]any{"type": "object", "properties": map[string]any{}}}},
	}, nil)
	if err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	msg := fmt.Sprintf("Connected in %d ms; function calling accepted", time.Since(start).Milliseconds())
	if len(resp.ToolCalls) == 0 {
		msg = fmt.Sprintf("Connected in %d ms; the model replied without calling the probe tool, so tool use may be unreliable with this model", time.Since(start).Milliseconds())
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": msg, "tool_call": len(resp.ToolCalls) > 0})
}

func (h *Handler) listSessions(c *gin.Context) {
	u := auth.Current(c)
	var items []Session
	h.DB.Where("user_id = ?", u.ID).Order("COALESCE(last_message_at, created_at) DESC").Limit(100).Find(&items)
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *Handler) createSession(c *gin.Context) {
	u := auth.Current(c)
	var req struct {
		Title string `json:"title"`
	}
	_ = c.ShouldBindJSON(&req)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "New chat"
	}
	s := Session{SessionKey: newKey("s-"), UserID: u.ID, Title: truncate(title, 50)}
	if err := h.DB.Create(&s).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create the chat"})
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *Handler) deleteSession(c *gin.Context) {
	u := auth.Current(c)
	key := c.Param("key")
	res := h.DB.Where("session_key = ? AND user_id = ?", key, u.ID).Delete(&Session{})
	if res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chat not found"})
		return
	}
	h.DB.Where("session_key = ?", key).Delete(&StoredMessage{})
	h.DB.Where("session_key = ? AND state = ?", key, "pending").Model(&Action{}).Update("state", "cancelled")
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}

// Item is the UI view of a conversation.
type Item struct {
	Kind    string    `json:"kind"` // user | assistant | step
	Content string    `json:"content,omitempty"`
	Step    *StepView `json:"step,omitempty"`
}

func (h *Handler) getSession(c *gin.Context) {
	u := auth.Current(c)
	var s Session
	if err := h.DB.Where("session_key = ? AND user_id = ?", c.Param("key"), u.ID).First(&s).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chat not found"})
		return
	}
	var rows []StoredMessage
	h.DB.Where("session_key = ?", s.SessionKey).Order("id ASC").Limit(2000).Find(&rows)
	var actions []Action
	h.DB.Where("session_key = ?", s.SessionKey).Find(&actions)
	byCall := map[string]*Action{}
	for i := range actions {
		byCall[actions[i].ToolCallID] = &actions[i]
	}
	t := &turnCtx{r: h.Runner, u: u, session: s.SessionKey, ts: h.Runner.tools(u)}
	items := []Item{}
	steps := map[string]*StepView{}
	for _, m := range rows {
		switch m.Role {
		case "user":
			items = append(items, Item{Kind: "user", Content: m.Content})
		case "assistant":
			if strings.TrimSpace(m.Content) != "" {
				items = append(items, Item{Kind: "assistant", Content: m.Content})
			}
			var calls []ToolCall
			if m.ToolCalls != "" {
				_ = json.Unmarshal([]byte(m.ToolCalls), &calls)
			}
			for _, call := range calls {
				var args map[string]any
				_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
				sv := &StepView{ID: call.ID, Tool: call.Function.Name, Args: ArgsSummary(args), Status: "running"}
				if e, ok := t.ts.entries[call.Function.Name]; ok {
					sv.Title = toolTitle(e.Tool)
					sv.ReadOnly = IsReadOnlyTool(e.Tool)
				}
				if a := byCall[call.ID]; a != nil && a.State == "pending" {
					sv.Status = "pending"
					var tool = t.ts.entries[a.ToolName].Tool
					sv.Action = t.actionView(a, tool)
				}
				steps[call.ID] = sv
				items = append(items, Item{Kind: "step", Step: sv})
			}
		case "tool":
			if sv := steps[m.ToolCallID]; sv != nil {
				sv.Status = m.Status
				var v any
				if json.Unmarshal([]byte(m.Content), &v) == nil {
					if mm, ok := v.(map[string]any); ok {
						if e, ok := mm["error"].(string); ok {
							sv.Result = truncate(e, 200)
							break
						}
					}
					sv.Result = summarize(v)
				}
			}
		}
	}
	pending := h.Runner.pendingCount(s.SessionKey) > 0
	c.JSON(http.StatusOK, gin.H{"session": s, "items": items, "pending": pending})
}

type sse struct {
	c  *gin.Context
	mu sync.Mutex
}

func newSSE(c *gin.Context) *sse {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")
	c.Status(http.StatusOK)
	return &sse{c: c}
}

func (s *sse) emit(e Event) {
	s.mu.Lock()
	defer s.mu.Unlock()
	b, _ := json.Marshal(e)
	_, _ = fmt.Fprintf(s.c.Writer, "data: %s\n\n", b)
	s.c.Writer.Flush()
}

func errorCode(err error) string {
	switch {
	case err == nil:
		return ""
	case errors.Is(err, context.Canceled):
		return "stopped"
	case err.Error() == "ai_disabled" || err.Error() == "ai_not_configured":
		return err.Error()
	}
	return err.Error()
}

func (h *Handler) chat(c *gin.Context) {
	u := auth.Current(c)
	var req struct {
		SessionKey string `json:"session_key"`
		Message    string `json:"message"`
		Lang       string `json:"lang"`
	}
	if err := c.ShouldBindJSON(&req); err != nil || strings.TrimSpace(req.Message) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Enter a message"})
		return
	}
	if len(req.Message) > 8000 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "The message is too long"})
		return
	}
	if req.SessionKey == "" {
		s := Session{SessionKey: newKey("s-"), UserID: u.ID, Title: "New chat"}
		if err := h.DB.Create(&s).Error; err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create the chat"})
			return
		}
		req.SessionKey = s.SessionKey
	}
	out := newSSE(c)
	out.emit(Event{Type: "session", Session: req.SessionKey})
	if err := h.Runner.Chat(c.Request.Context(), u, req.SessionKey, req.Message, req.Lang, out.emit); err != nil {
		out.emit(Event{Type: "error", Content: errorCode(err)})
	}
	out.emit(Event{Type: "done"})
}

func (h *Handler) resolve(c *gin.Context) {
	u := auth.Current(c)
	var req struct {
		Decision string            `json:"decision"`
		Values   map[string]string `json:"values"`
		Lang     string            `json:"lang"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid parameters"})
		return
	}
	var a Action
	if err := h.DB.Where("action_key = ? AND user_id = ?", c.Param("key"), u.ID).First(&a).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Card not found"})
		return
	}
	out := newSSE(c)
	err := h.Runner.Resolve(c.Request.Context(), u, a.ActionKey, req.Decision, req.Values, req.Lang, out.emit)
	for k := range req.Values {
		req.Values[k] = ""
	}
	if err != nil {
		out.emit(Event{Type: "error", Content: errorCode(err)})
	}
	out.emit(Event{Type: "done"})
}

func (h *Handler) listAudit(c *gin.Context) {
	u := auth.Current(c)
	if !u.IsAdmin() {
		c.JSON(http.StatusForbidden, gin.H{"error": "Only administrators can review the AI audit log", "code": "forbidden"})
		return
	}
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "50"))
	offset, _ := strconv.Atoi(c.DefaultQuery("offset", "0"))
	if limit <= 0 || limit > 500 {
		limit = 50
	}
	if offset < 0 {
		offset = 0
	}
	q := h.DB.Model(&Audit{})
	if s := strings.TrimSpace(c.Query("username")); s != "" {
		q = q.Where("username = ?", s)
	}
	if s := strings.TrimSpace(c.Query("tool")); s != "" {
		q = q.Where("tool = ?", s)
	}
	var total int64
	q.Count(&total)
	var items []Audit
	q.Order("id DESC").Limit(limit).Offset(offset).Find(&items)
	c.JSON(http.StatusOK, gin.H{"items": items, "total": total})
}
