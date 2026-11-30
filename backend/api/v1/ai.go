package v1

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

// AIHandler AI 助手对话代理:读取 system_settings 中的 OpenAI 兼容配置,
// 将前端消息转发给 LLM 并以 SSE 流式返回。未启用时返回友好提示流。
type AIHandler struct {
	db *gorm.DB
}

func NewAIHandler(db *gorm.DB) *AIHandler {
	return &AIHandler{db: db}
}

func (h *AIHandler) RegisterRoutes(r gin.IRouter) {
	r.POST("/chat", h.Chat)
	r.POST("/chat/sessions", h.createSession)
	r.GET("/chat/sessions", h.listSessions)
	r.GET("/chat/sessions/:key", h.getSession)
}

func (h *AIHandler) createSession(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"session_key": fmt.Sprintf("local-%d", time.Now().UnixMilli()),
		"title":       "新会话",
		"scope":       "home",
	})
}

func (h *AIHandler) listSessions(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"items": []any{}})
}

func (h *AIHandler) getSession(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"session": gin.H{"session_key": c.Param("key")}, "messages": []any{}})
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatRequest struct {
	Messages []chatMessage `json:"messages"`
}

// Chat POST /api/ai/chat — SSE 流式代理
func (h *AIHandler) Chat(c *gin.Context) {
	c.Header("Content-Type", "text/event-stream")
	c.Header("Cache-Control", "no-cache")

	if node.GetSetting(h.db, "ai.enabled") != "true" {
		fmt.Fprintf(c.Writer, "data: %s\n\n", "AI 助手未启用:请在「系统设置 → AI 助手」中填写 API Base / API Key / 模型并开启开关。")
		fmt.Fprintf(c.Writer, "data: [DONE]\n\n")
		return
	}

	var req chatRequest
	if err := c.ShouldBindJSON(&req); err != nil || len(req.Messages) == 0 {
		fmt.Fprintf(c.Writer, "data: 请求格式错误\n\n")
		fmt.Fprintf(c.Writer, "data: [DONE]\n\n")
		return
	}

	base := strings.TrimRight(node.GetSetting(h.db, "ai.api_base"), "/")
	key := node.GetSetting(h.db, "ai.api_key")
	model := node.GetSetting(h.db, "ai.model")
	if base == "" || key == "" || model == "" {
		fmt.Fprintf(c.Writer, "data: AI 配置不完整:请检查 API Base / API Key / 模型。\n\n")
		fmt.Fprintf(c.Writer, "data: [DONE]\n\n")
		return
	}

	// 上游地址只允许 https(本机 localhost 可用 http),防止被当作内网请求代理
	if err := ValidateAIBase(base); err != nil {
		fmt.Fprintf(c.Writer, "data: %s\n\ndata: [DONE]\n\n", err.Error())
		return
	}
	if len(req.Messages) > 50 {
		req.Messages = req.Messages[len(req.Messages)-50:]
	}
	payload := fmt.Sprintf(`{"model":%q,"stream":true,"messages":[`, model)
	for i, m := range req.Messages {
		if i > 0 {
			payload += ","
		}
		role := m.Role
		if role != "system" && role != "assistant" {
			role = "user"
		}
		payload += fmt.Sprintf(`{"role":%q,"content":%s}`, role, mustJSON(m.Content))
	}
	payload += `]}`

	req2, err := http.NewRequestWithContext(c.Request.Context(), http.MethodPost, base+"/chat/completions", bytes.NewReader([]byte(payload)))
	if err != nil {
		fmt.Fprintf(c.Writer, "data: 构造上游请求失败\n\ndata: [DONE]\n\n")
		return
	}
	req2.Header.Set("Content-Type", "application/json")
	req2.Header.Set("Authorization", "Bearer "+key)

	client := &http.Client{Timeout: 120 * time.Second}
	resp, err := client.Do(req2)
	if err != nil {
		log.Printf("[ai] 调用上游失败: %v", err)
		fmt.Fprintf(c.Writer, "data: 调用 LLM 失败,请检查 API Base 是否可达\n\ndata: [DONE]\n\n")
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		log.Printf("[ai] 上游返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
		hint := ""
		switch resp.StatusCode {
		case http.StatusUnauthorized, http.StatusForbidden:
			hint = "(API Key 无效或无权限)"
		case http.StatusNotFound:
			hint = "(请检查 API Base 与模型名称)"
		case http.StatusTooManyRequests:
			hint = "(请求过于频繁或额度不足)"
		}
		fmt.Fprintf(c.Writer, "data: 上游返回 HTTP %d%s\n\ndata: [DONE]\n\n", resp.StatusCode, hint)
		return
	}

	// 透传上游 SSE:解析 OpenAI delta 格式,转发纯文本增量
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "[DONE]" {
			break
		}
		if delta := extractDelta(data); delta != "" {
			fmt.Fprintf(c.Writer, "data: %s\n\n", delta)
			c.Writer.Flush()
		}
	}
	fmt.Fprintf(c.Writer, "data: [DONE]\n\n")
}

// extractDelta 从 OpenAI chunk JSON 中取出 delta.content(轻量解析,避免引依赖)
func extractDelta(data string) string {
	// 找 "content":"..." 的值,转义处理足够对话场景使用
	key := `"content":"`
	i := strings.Index(data, key)
	if i < 0 {
		return ""
	}
	rest := data[i+len(key):]
	var b strings.Builder
	for j := 0; j < len(rest); j++ {
		ch := rest[j]
		if ch == '"' {
			break
		}
		if ch == '\\' && j+1 < len(rest) {
			j++
			switch rest[j] {
			case 'n':
				b.WriteByte('\n')
			case 't':
				b.WriteByte('\t')
			case 'r':
				b.WriteByte('\r')
			case '"':
				b.WriteByte('"')
			case '\\':
				b.WriteByte('\\')
			case 'u':
				if j+4 < len(rest) {
					var r rune
					fmt.Sscanf(rest[j+1:j+5], "%04x", &r)
					b.WriteRune(r)
					j += 4
				}
			}
			continue
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func mustJSON(s string) string {
	b := &strings.Builder{}
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return b.String()
}
