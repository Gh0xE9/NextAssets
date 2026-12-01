package mcp

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"

	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

func (p *Platform) callAPI(ctx context.Context, method, path string, body any) (int, []byte, string, error) {
	var rdr io.Reader
	if body != nil && method != http.MethodGet && method != http.MethodHead && method != http.MethodDelete {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, "", err
		}
		rdr = bytes.NewReader(b)
	}
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	req := httptest.NewRequest(method, path, rdr)
	req = req.WithContext(ctx)
	if rdr != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	p.API.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes(), rec.Header().Get("Content-Type"), nil
}

func httpErrorMessage(raw []byte, code int) string {
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err == nil {
		if s, ok := m["error"].(string); ok && s != "" {
			return s
		}
		if s, ok := m["message"].(string); ok && s != "" {
			return s
		}
	}
	if len(bytes.TrimSpace(raw)) > 0 && len(raw) < 500 {
		return strings.TrimSpace(string(raw))
	}
	return fmt.Sprintf("HTTP %d", code)
}

func (p *Platform) toolFromAPI(ctx context.Context, method, path string, body any, allowToken bool) (*mcpsdk.CallToolResult, any, error) {
	code, raw, ctype, err := p.callAPI(ctx, method, path, body)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if code >= 400 {
		msg := httpErrorMessage(raw, code)
		return errResult(msg), map[string]any{"status": code, "error": msg}, nil
	}
	ct := strings.ToLower(ctype)
	if strings.Contains(ct, "application/json") || json.Valid(bytes.TrimSpace(raw)) {
		return nil, decodeAndSanitize(raw, allowToken), nil
	}
	if strings.Contains(ct, "text/") || strings.Contains(ct, "csv") || strings.Contains(ct, "json") {
		text := string(raw)
		if len(text) > 512*1024 {
			text = text[:512*1024] + "\n...truncated..."
		}
		return nil, map[string]any{"content_type": ctype, "text": text}, nil
	}
	return nil, map[string]any{
		"content_type": ctype,
		"bytes":        len(raw),
		"message":      "This endpoint returns a file. Use the console export or the HTTP API; the binary is not included in the MCP result.",
	}, nil
}

func errResult(msg string) *mcpsdk.CallToolResult {
	return &mcpsdk.CallToolResult{
		IsError: true,
		Content: []mcpsdk.Content{&mcpsdk.TextContent{Text: msg}},
	}
}

func ptrBool(v bool) *bool { return &v }

func roAnn(title string) *mcpsdk.ToolAnnotations {
	return &mcpsdk.ToolAnnotations{Title: title, ReadOnlyHint: true, OpenWorldHint: ptrBool(false)}
}

func wrAnn(title string, destructive bool) *mcpsdk.ToolAnnotations {
	return &mcpsdk.ToolAnnotations{
		Title:           title,
		DestructiveHint: ptrBool(destructive),
		OpenWorldHint:   ptrBool(false),
	}
}
