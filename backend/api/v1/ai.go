package v1

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AIChatSession AI 对话会话
type AIChatSession struct {
	ID            uint       `json:"id" gorm:"primaryKey"`
	SessionKey    string     `json:"session_key" gorm:"size:64;uniqueIndex"`
	Title         string     `json:"title" gorm:"size:100"`
	Scope         string     `json:"scope" gorm:"size:32;index"`
	LastMessageAt *time.Time `json:"last_message_at"`
	CreatedAt     time.Time  `json:"created_at"`
}

// AIChatMessage AI 对话消息
type AIChatMessage struct {
	ID         uint      `json:"id" gorm:"primaryKey"`
	SessionKey string    `json:"-" gorm:"size:64;index"`
	Role       string    `json:"role" gorm:"size:16"`
	Content    string    `json:"content" gorm:"type:text"`
	CreatedAt  time.Time `json:"created_at"`
}

// AIHandler AI 助手对话代理:读取 system_settings 中的 OpenAI 兼容配置,
// 将前端消息转发给 LLM 并以 SSE 流式返回;会话与消息持久化到数据库。
type AIHandler struct {
	db *gorm.DB
}

func NewAIHandler(db *gorm.DB) *AIHandler {
	if err := db.AutoMigrate(&AIChatSession{}, &AIChatMessage{}); err != nil {
		log.Printf("[ai] failed to migrate session tables: %v", err)
	}
	return &AIHandler{db: db}
}

func (h *AIHandler) RegisterRoutes(r gin.IRouter) {
	r.GET("/status", h.status)
	r.POST("/test", h.test)
	r.POST("/chat", h.Chat)
	r.POST("/chat/sessions", h.createSession)
	r.GET("/chat/sessions", h.listSessions)
	r.GET("/chat/sessions/:key", h.getSession)
	r.DELETE("/chat/sessions/:key", h.deleteSession)
}

const aiSystemPrompt = "You are the assistant of the NextAssets asset discovery platform. Reply in the same language the user writes in, concisely and accurately." +
	"You help users understand assets, ports, service fingerprints and risk findings, plan scan targets and parameters, and explain platform features." +
	"Only discuss assets the user is authorized to manage; never provide exploit code, attack payloads or ways to bypass protections."

// status AI 是否可用(前端用来提示配置)
func (h *AIHandler) status(c *gin.Context) {
	enabled := node.GetSetting(h.db, "ai.enabled") == "true"
	configured := node.GetSetting(h.db, "ai.api_key") != "" && node.GetSetting(h.db, "ai.model") != "" && node.GetSetting(h.db, "ai.api_base") != ""
	c.JSON(http.StatusOK, gin.H{"enabled": enabled, "configured": configured, "model": node.GetSetting(h.db, "ai.model")})
}

// test 用当前配置发一个最小请求,验证 API Base / Key / 模型是否可用
func (h *AIHandler) test(c *gin.Context) {
	base := strings.TrimRight(node.GetSetting(h.db, "ai.api_base"), "/")
	key := node.GetSetting(h.db, "ai.api_key")
	model := node.GetSetting(h.db, "ai.model")
	if base == "" || key == "" || model == "" {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "Save the API Base, API Key and model first"})
		return
	}
	if err := ValidateAIBase(base); err != nil {
		c.JSON(http.StatusOK, gin.H{"success": false, "message": err.Error()})
		return
	}
	payload, _ := json.Marshal(gin.H{"model": model, "max_tokens": 1, "messages": []chatMessage{{Role: "user", Content: "ping"}}})
	req, _ := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+key)
	start := time.Now()
	resp, err := (&http.Client{Timeout: 20 * time.Second}).Do(req)
	if err != nil {
		log.Printf("[ai] connection test failed: %v", err)
		c.JSON(http.StatusOK, gin.H{"success": false, "message": "Cannot reach the API Base"})
		return
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
	if resp.StatusCode != http.StatusOK {
		msg := fmt.Sprintf("The API returned HTTP %d", resp.StatusCode)
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			msg += "; the API key is invalid or lacks permission"
		case http.StatusNotFound:
			msg += "; check the API Base and model name"
		}
		c.JSON(http.StatusOK, gin.H{"success": false, "message": msg})
		return
	}
	c.JSON(http.StatusOK, gin.H{"success": true, "message": fmt.Sprintf("Connected in %d ms", time.Since(start).Milliseconds())})
}

func newSessionKey() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "s-" + hex.EncodeToString(b)
}

func (h *AIHandler) createSession(c *gin.Context) {
	var req struct {
		Title string `json:"title"`
		Scope string `json:"scope"`
	}
	_ = c.ShouldBindJSON(&req)
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = "New chat"
	}
	scope := strings.TrimSpace(req.Scope)
	if scope == "" {
		scope = "home"
	}
	s := AIChatSession{SessionKey: newSessionKey(), Title: truncateRunes(title, 50), Scope: truncateRunes(scope, 32)}
	if err := h.db.Create(&s).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to create the chat"})
		return
	}
	c.JSON(http.StatusOK, s)
}

func (h *AIHandler) listSessions(c *gin.Context) {
	scope := c.DefaultQuery("scope", "home")
	var items []AIChatSession
	h.db.Where("scope = ?", scope).Order("COALESCE(last_message_at, created_at) DESC").Limit(50).Find(&items)
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (h *AIHandler) getSession(c *gin.Context) {
	var s AIChatSession
	if err := h.db.Where("session_key = ?", c.Param("key")).First(&s).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chat not found"})
		return
	}
	var msgs []AIChatMessage
	h.db.Where("session_key = ?", s.SessionKey).Order("id ASC").Limit(500).Find(&msgs)
	c.JSON(http.StatusOK, gin.H{"session": s, "messages": msgs})
}

func (h *AIHandler) deleteSession(c *gin.Context) {
	key := c.Param("key")
	h.db.Where("session_key = ?", key).Delete(&AIChatMessage{})
	if res := h.db.Where("session_key = ?", key).Delete(&AIChatSession{}); res.RowsAffected == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "Chat not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "Deleted"})
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	SessionKey string        `json:"session_key"`
	Messages   []chatMessage `json:"messages"`
}

// sseWrite 以 JSON 形式输出一个增量,避免内容中的换行破坏 SSE 帧
func sseWrite(c *gin.Context, content string) {
	b, _ := json.Marshal(gin.H{"content": content})
	fmt.Fprintf(c.Writer, "data: %s\n\n", b)
	c.Writer.Flush()
}

func sseDone(c *gin.Context) {
	fmt.Fprint(c.Writer, "data: [DONE]\n\n")
	c.Writer.Flush()
}

// Chat POST /api/ai/chat — SSE 流式代理
func (h *AIHandler) Chat(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")
	c.Header("X-Accel-Buffering", "no")

	var req chatRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Messages) == 0 {
		sseWrite(c, "Malformed request")
		sseDone(c)
		return
	}
	// 只保留非空消息,丢弃前端占位的空 assistant 消息
	msgs := make([]chatMessage, 0, len(req.Messages))
	for _, m := range req.Messages {
		if strings.TrimSpace(m.Content) == "" {
			continue
		}
		if m.Role != "assistant" {
			m.Role = "user" // 不接受前端传入 system 消息
		}
		msgs = append(msgs, m)
	}
	if len(msgs) == 0 {
		sseWrite(c, "Enter a message")
		sseDone(c)
		return
	}
	if len(msgs) > 40 {
		msgs = msgs[len(msgs)-40:]
	}
	last := msgs[len(msgs)-1]

	reply := h.complete(c, msgs)
	h.persist(req.SessionKey, last, reply)
	sseDone(c)
}

// complete 调用上游并把增量写给前端,返回完整回复(用于持久化)
func (h *AIHandler) complete(c *gin.Context, msgs []chatMessage) string {
	if node.GetSetting(h.db, "ai.enabled") != "true" {
		text := "The AI assistant is disabled. Fill in the API Base, API Key and model under System Settings > AI Assistant and turn it on."
		sseWrite(c, text)
		return text
	}
	base := strings.TrimRight(node.GetSetting(h.db, "ai.api_base"), "/")
	key := node.GetSetting(h.db, "ai.api_key")
	model := node.GetSetting(h.db, "ai.model")
	if base == "" || key == "" || model == "" {
		text := "The AI configuration is incomplete. Check the API Base, API Key and model."
		sseWrite(c, text)
		return text
	}
	// 上游地址只允许 https(本机 localhost 可用 http),防止被当作内网请求代理
	if err := ValidateAIBase(base); err != nil {
		sseWrite(c, err.Error())
		return err.Error()
	}

	upstream := []chatMessage{{Role: "system", Content: aiSystemPrompt}}
	upstream = append(upstream, msgs...)
	payload, _ := json.Marshal(gin.H{"model": model, "stream": true, "messages": upstream})

	req2, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, base+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		sseWrite(c, "Failed to build the upstream request")
		return ""
	}
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+key)

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req2)
	if err != nil {
		log.Printf("[ai] upstream call failed: %v", err)
		sseWrite(c, "Model call failed; check that the API Base is reachable")
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("[ai] upstream returned %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		hint := ""
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			hint = " (the API key is invalid or lacks permission)"
		case http.StatusNotFound:
			hint = " (check the API Base and model name)"
		case http.StatusTooManyRequests:
			hint = " (rate limited or quota exhausted)"
		}
		sseWrite(c, fmt.Sprintf("The model API returned HTTP %d%s", resp.StatusCode, hint))
		return ""
	}

	var full strings.Builder
	sc := bufio.NewScanner(resp.Body)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil || len(chunk.Choices) == 0 {
			continue
		}
		if d := chunk.Choices[0].Delta.Content; d != "" {
			full.WriteString(d)
			sseWrite(c, d)
		}
	}
	return full.String()
}

// persist 保存本轮的用户消息与回复;会话标题取第一条用户消息
func (h *AIHandler) persist(key string, user chatMessage, reply string) {
	if key == "" {
		return
	}
	var s AIChatSession
	if err := h.db.Where("session_key = ?", key).First(&s).Error; err != nil {
		return
	}
	now := time.Now()
	rows := []AIChatMessage{{SessionKey: key, Role: "user", Content: user.Content}}
	if strings.TrimSpace(reply) != "" {
		rows = append(rows, AIChatMessage{SessionKey: key, Role: "assistant", Content: reply})
	}
	h.db.Create(&rows)
	updates := map[string]any{"last_message_at": now}
	if s.Title == "" || s.Title == "New chat" {
		updates["title"] = truncateRunes(strings.Join(strings.Fields(user.Content), " "), 30)
	}
	h.db.Model(&AIChatSession{}).Where("id = ?", s.ID).Updates(updates)
}

func truncateRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	r := []rune(s)
	return string(r[:n])
}
