package mcp

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

// RunStdio proxies newline-delimited JSON-RPC from stdin to the platform
// Streamable HTTP endpoint and writes responses to stdout. Logs go to stderr
// only. Returns a process exit code.
func RunStdio() int {
	base := strings.TrimSpace(os.Getenv("NEXTASSETS_URL"))
	token := strings.TrimSpace(os.Getenv("NEXTASSETS_MCP_TOKEN"))
	if base == "" || token == "" {
		fmt.Fprintln(os.Stderr, "nextassets-mcp: NEXTASSETS_URL and NEXTASSETS_MCP_TOKEN are required")
		return 2
	}
	endpoint := mcpEndpoint(base)
	client := &http.Client{Timeout: 120 * time.Second}
	in := bufio.NewReader(os.Stdin)
	for {
		line, err := in.ReadBytes('\n')
		if len(bytes.TrimSpace(line)) > 0 {
			if err := proxyLine(client, endpoint, token, bytes.TrimSpace(line), os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "nextassets-mcp:", err)
			}
		}
		if err == io.EOF {
			return 0
		}
		if err != nil {
			fmt.Fprintln(os.Stderr, "nextassets-mcp:", err)
			return 1
		}
	}
}

func mcpEndpoint(base string) string {
	b := strings.TrimRight(base, "/")
	if strings.HasSuffix(strings.ToLower(b), "/mcp") {
		return b
	}
	return b + Path
}

func proxyLine(client *http.Client, endpoint, token string, line []byte, stdout io.Writer) error {
	req, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(line))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+token)
	var parsed map[string]any
	if err := json.Unmarshal(line, &parsed); err == nil {
		if pv, ok := parsed["params"].(map[string]any); ok {
			if v, ok := pv["protocolVersion"].(string); ok && v != "" {
				req.Header.Set("MCP-Protocol-Version", v)
			}
		}
	}
	resp, err := client.Do(req)
	if err != nil {
		return writeRPCError(stdout, parsed, err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return writeRPCError(stdout, parsed, err.Error())
	}
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ct, "text/event-stream") {
		return writeSSE(stdout, body)
	}
	if resp.StatusCode == http.StatusAccepted && len(bytes.TrimSpace(body)) == 0 {
		return nil
	}
	if len(bytes.TrimSpace(body)) == 0 {
		if resp.StatusCode >= 400 {
			return writeRPCError(stdout, parsed, fmt.Sprintf("HTTP %d", resp.StatusCode))
		}
		return nil
	}
	_, err = stdout.Write(append(bytes.TrimSpace(body), '\n'))
	return err
}

func writeSSE(stdout io.Writer, body []byte) error {
	for _, block := range bytes.Split(body, []byte("\n\n")) {
		for _, line := range bytes.Split(block, []byte("\n")) {
			line = bytes.TrimRight(line, "\r")
			if data, ok := bytes.CutPrefix(line, []byte("data:")); ok {
				data = bytes.TrimSpace(data)
				if len(data) == 0 || bytes.Equal(data, []byte("[DONE]")) {
					continue
				}
				if _, err := stdout.Write(append(data, '\n')); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

func writeRPCError(stdout io.Writer, parsed map[string]any, msg string) error {
	out := map[string]any{
		"jsonrpc": "2.0",
		"error":   map[string]any{"code": -32000, "message": msg},
	}
	if parsed != nil {
		if id, ok := parsed["id"]; ok {
			out["id"] = id
		}
	}
	b, err := json.Marshal(out)
	if err != nil {
		return err
	}
	_, err = stdout.Write(append(b, '\n'))
	return err
}
