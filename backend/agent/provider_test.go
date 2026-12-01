package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenAICompatibleStreamsTextAndToolCalls(t *testing.T) {
	var gotAuth string
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "text/event-stream")
		for _, c := range []string{
			`{"choices":[{"delta":{"content":"Hel"}}]}`,
			`{"choices":[{"delta":{"content":"lo"}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"id":"call_a","function":{"name":"list_","arguments":""}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"name":"projects","arguments":"{\"pa"}}]}}]}`,
			`{"choices":[{"delta":{"tool_calls":[{"index":0,"function":{"arguments":"ge\":1}"}}]}}]}`,
		} {
			fmt.Fprintf(w, "data: %s\n\n", c)
		}
		fmt.Fprint(w, "data: [DONE]\n\n")
	}))
	defer srv.Close()
	p, _ := NewProvider(ProviderConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	var deltas []string
	resp, err := p.Chat(context.Background(), ChatRequest{Messages: []Message{{Role: "user", Content: "hi"}}, Tools: []ToolDef{{Name: "list_projects", Parameters: map[string]any{"type": "object"}}}}, func(d string) { deltas = append(deltas, d) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(deltas, "") != "Hello" || resp.Content != "Hello" {
		t.Fatalf("deltas %v content %q", deltas, resp.Content)
	}
	if len(resp.ToolCalls) != 1 || resp.ToolCalls[0].ID != "call_a" || resp.ToolCalls[0].Function.Name != "list_projects" || resp.ToolCalls[0].Function.Arguments != `{"page":1}` {
		t.Fatalf("tool calls %+v", resp.ToolCalls)
	}
	if gotAuth != "Bearer k" || gotBody["stream"] != true || gotBody["tools"] == nil {
		t.Fatalf("request auth=%q body=%v", gotAuth, gotBody)
	}
}

func TestProviderErrorHidesBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(401)
		fmt.Fprint(w, `{"error":"bad key sk-secret-echo"}`)
	}))
	defer srv.Close()
	p, _ := NewProvider(ProviderConfig{BaseURL: srv.URL, APIKey: "k", Model: "m"})
	_, err := p.Chat(context.Background(), ChatRequest{Messages: []Message{{Role: "user", Content: "hi"}}}, nil)
	if err == nil || strings.Contains(err.Error(), "sk-secret-echo") || !strings.Contains(err.Error(), "401") {
		t.Fatalf("err = %v", err)
	}
}
