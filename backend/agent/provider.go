package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"
)

// Message is one entry of the model transcript in OpenAI chat format.
// Secrets never appear here: user text is scrubbed before it is stored and
// tool results are redacted before they are appended.
type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Name       string     `json:"name,omitempty"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

// ToolDef is a function the model may call.
type ToolDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ChatRequest struct {
	Messages []Message
	Tools    []ToolDef
}

type ChatResponse struct {
	Content   string
	ToolCalls []ToolCall
}

// Provider is the model abstraction. Implementations stream text deltas via
// onDelta when the upstream supports streaming and return the full turn.
type Provider interface {
	Chat(ctx context.Context, req ChatRequest, onDelta func(string)) (ChatResponse, error)
}

// ProviderConfig is the platform-level model configuration.
type ProviderConfig struct {
	Kind    string // "openai_compatible" (OpenAI, DeepSeek, Ollama, vLLM, ... all speak this API)
	BaseURL string
	APIKey  string
	Model   string
}

// OpenAICompatible talks to any server implementing the OpenAI Chat
// Completions API with function calling ("tools"/"tool_calls").
type OpenAICompatible struct {
	Cfg    ProviderConfig
	Client *http.Client
}

func NewProvider(cfg ProviderConfig) (Provider, error) {
	switch strings.ToLower(strings.TrimSpace(cfg.Kind)) {
	case "", "openai_compatible", "openai", "deepseek", "ollama", "custom":
		return &OpenAICompatible{Cfg: cfg, Client: &http.Client{Timeout: 180 * time.Second}}, nil
	}
	return nil, fmt.Errorf("unsupported AI provider %q", cfg.Kind)
}

type wireTool struct {
	Type     string  `json:"type"`
	Function ToolDef `json:"function"`
}

// ProviderError carries the upstream HTTP status without the response body,
// which may echo request content.
type ProviderError struct{ Status int }

func (e *ProviderError) Error() string {
	hint := ""
	switch e.Status {
	case http.StatusUnauthorized, http.StatusForbidden:
		hint = " (the API key is invalid or lacks permission)"
	case http.StatusNotFound:
		hint = " (check the API Base and model name)"
	case http.StatusTooManyRequests:
		hint = " (rate limited or quota exhausted)"
	case http.StatusBadRequest:
		hint = " (the model may not support function calling)"
	}
	return fmt.Sprintf("the model API returned HTTP %d%s", e.Status, hint)
}

func (p *OpenAICompatible) Chat(ctx context.Context, req ChatRequest, onDelta func(string)) (ChatResponse, error) {
	body := map[string]any{
		"model":    p.Cfg.Model,
		"messages": req.Messages,
		"stream":   true,
	}
	if len(req.Tools) > 0 {
		tools := make([]wireTool, 0, len(req.Tools))
		for _, t := range req.Tools {
			tools = append(tools, wireTool{Type: "function", Function: t})
		}
		body["tools"] = tools
		body["tool_choice"] = "auto"
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return ChatResponse{}, err
	}
	hreq, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(p.Cfg.BaseURL, "/")+"/chat/completions", bytes.NewReader(payload))
	if err != nil {
		return ChatResponse{}, err
	}
	hreq.Header.Set("Content-Type", "application/json")
	hreq.Header.Set("Accept", "text/event-stream")
	if p.Cfg.APIKey != "" {
		hreq.Header.Set("Authorization", "Bearer "+p.Cfg.APIKey)
	}
	resp, err := p.Client.Do(hreq)
	if err != nil {
		if ctx.Err() != nil {
			return ChatResponse{}, ctx.Err()
		}
		return ChatResponse{}, errors.New("cannot reach the model API Base")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64*1024))
		return ChatResponse{}, &ProviderError{Status: resp.StatusCode}
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "application/json") {
		return decodeNonStream(resp.Body, onDelta)
	}
	return decodeStream(resp.Body, onDelta)
}

func decodeNonStream(r io.Reader, onDelta func(string)) (ChatResponse, error) {
	var out struct {
		Choices []struct {
			Message struct {
				Content   string     `json:"content"`
				ToolCalls []ToolCall `json:"tool_calls"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(io.LimitReader(r, 8<<20)).Decode(&out); err != nil {
		return ChatResponse{}, errors.New("the model API returned an unreadable response")
	}
	if len(out.Choices) == 0 {
		return ChatResponse{}, errors.New("the model API returned no choices")
	}
	m := out.Choices[0].Message
	if m.Content != "" && onDelta != nil {
		onDelta(m.Content)
	}
	for i := range m.ToolCalls {
		if m.ToolCalls[i].Type == "" {
			m.ToolCalls[i].Type = "function"
		}
	}
	return ChatResponse{Content: m.Content, ToolCalls: m.ToolCalls}, nil
}

func decodeStream(r io.Reader, onDelta func(string)) (ChatResponse, error) {
	type partial struct {
		id, name string
		args     strings.Builder
	}
	calls := map[int]*partial{}
	var text strings.Builder
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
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
					Content   string `json:"content"`
					ToolCalls []struct {
						Index    int    `json:"index"`
						ID       string `json:"id"`
						Function struct {
							Name      string `json:"name"`
							Arguments string `json:"arguments"`
						} `json:"function"`
					} `json:"tool_calls"`
				} `json:"delta"`
			} `json:"choices"`
		}
		if json.Unmarshal([]byte(data), &chunk) != nil || len(chunk.Choices) == 0 {
			continue
		}
		d := chunk.Choices[0].Delta
		if d.Content != "" {
			text.WriteString(d.Content)
			if onDelta != nil {
				onDelta(d.Content)
			}
		}
		for _, tc := range d.ToolCalls {
			p := calls[tc.Index]
			if p == nil {
				p = &partial{}
				calls[tc.Index] = p
			}
			if tc.ID != "" {
				p.id = tc.ID
			}
			if tc.Function.Name != "" {
				p.name += tc.Function.Name
			}
			p.args.WriteString(tc.Function.Arguments)
		}
	}
	if err := sc.Err(); err != nil {
		return ChatResponse{}, err
	}
	idx := make([]int, 0, len(calls))
	for i := range calls {
		idx = append(idx, i)
	}
	sort.Ints(idx)
	out := ChatResponse{Content: text.String()}
	for n, i := range idx {
		p := calls[i]
		id := p.id
		if id == "" {
			id = fmt.Sprintf("call_%d", n)
		}
		out.ToolCalls = append(out.ToolCalls, ToolCall{ID: id, Type: "function", Function: FunctionCall{Name: p.name, Arguments: p.args.String()}})
	}
	return out, nil
}
