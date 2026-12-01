package agent

import (
	"encoding/json"
	"regexp"
	"sort"
	"strings"

	naMCP "github.com/Gh0xE9/NextAssets/backend/mcp"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ---------------------------------------------------------------------------
// Confirmation gate
//
// This is the auditable rule for which assistant tool calls run directly and
// which wait for an explicit confirm card in the chat. The order matters:
//
//  1. excludedTools are never offered to the model at all.
//  2. confirmTools always need confirmation (billable, destructive, or
//     user/role/platform-setting changes), whatever their annotations say.
//  3. Any tool annotated destructive, or whose name starts with delete_,
//     batch_, terminate_, revoke_ or contains "disable", needs confirmation.
//     This catches tools added later that are not listed explicitly.
//  4. Scan-starting tools need confirmation when a target in the arguments
//     was not written by the user in this conversation (the model must not
//     invent targets).
//  5. Everything else (reads and low-risk writes such as creating a project,
//     a scan task on user-supplied targets, a template or a schedule) runs
//     directly.
// ---------------------------------------------------------------------------

// Gate is the decision for one tool call.
type Gate string

const (
	GateNone    Gate = "none"
	GateConfirm Gate = "confirm"
	GateSecret  Gate = "secret"
)

// confirmTools maps tool name to the reason category shown on the card.
var confirmTools = map[string]string{
	// Billable: creates or keeps paid cloud resources.
	"provision_cloud_nodes":   "billable",
	"update_autoscale_policy": "billable",
	// Destructive.
	"terminate_cloud_nodes": "destructive",
	"delete_task":           "destructive",
	"batch_tasks":           "destructive",
	"delete_project":        "destructive",
	"batch_projects":        "destructive",
	"delete_asset":          "destructive",
	"batch_assets":          "destructive",
	"delete_node":           "destructive",
	"batch_nodes":           "destructive",
	"revoke_node":           "destructive",
	"disable_node":          "destructive",
	"delete_cloud_account":  "destructive",
	"delete_template":       "destructive",
	"delete_schedule":       "destructive",
	"delete_passive_job":    "destructive",
	// Users, roles and platform-wide configuration.
	"create_user":          "privilege",
	"update_user":          "privilege",
	"delete_user":          "privilege",
	"update_settings":      "settings",
	"update_cloud_account": "settings",
}

// excludedTools are hidden from the assistant. Personal MCP tokens are
// managed only in Settings > MCP so a raw token never passes through a chat.
var excludedTools = map[string]bool{
	"create_mcp_token": true,
	"revoke_mcp_token": true,
}

// scanTools start network probing; their targets are checked against what
// the user actually wrote.
var scanTools = map[string]bool{
	"create_task":           true,
	"create_schedule":       true,
	"update_schedule":       true,
	"dispatch_passive_scan": true,
}

// GateFor returns the gate and reason category for a tool call. userText is
// everything the user wrote in this conversation.
func GateFor(t *mcpsdk.Tool, args map[string]any, userText string) (Gate, string) {
	name := t.Name
	if r, ok := confirmTools[name]; ok {
		return GateConfirm, r
	}
	if t.Annotations != nil && t.Annotations.DestructiveHint != nil && *t.Annotations.DestructiveHint {
		return GateConfirm, "destructive"
	}
	for _, p := range []string{"delete_", "batch_", "terminate_", "revoke_"} {
		if strings.HasPrefix(name, p) {
			return GateConfirm, "destructive"
		}
	}
	if strings.Contains(name, "disable") || (strings.Contains(name, "node") && strings.Contains(name, "enable") && args["enabled"] == false) {
		return GateConfirm, "destructive"
	}
	if scanTools[name] {
		if missing := TargetsNotStated(args, userText); len(missing) > 0 {
			return GateConfirm, "unstated_targets"
		}
	}
	return GateNone, ""
}

// IsReadOnlyTool reports whether the registry marks a tool read-only.
func IsReadOnlyTool(t *mcpsdk.Tool) bool {
	return t.Annotations != nil && t.Annotations.ReadOnlyHint
}

// TargetsNotStated returns targets from scan arguments that do not appear in
// the user's own messages.
func TargetsNotStated(args map[string]any, userText string) []string {
	hay := strings.ToLower(userText)
	var missing []string
	for _, t := range extractTargets(args) {
		n := strings.ToLower(strings.TrimSpace(t))
		if n == "" {
			continue
		}
		if strings.Contains(hay, n) {
			continue
		}
		// Accept a bare host when the user wrote it with a scheme or path,
		// and the reverse.
		bare := strings.TrimPrefix(strings.TrimPrefix(n, "https://"), "http://")
		bare = strings.TrimRight(bare, "/")
		if bare != "" && strings.Contains(hay, bare) {
			continue
		}
		missing = append(missing, t)
	}
	return missing
}

func extractTargets(args map[string]any) []string {
	var out []string
	var walk func(v any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			for _, part := range strings.FieldsFunc(x, func(r rune) bool { return r == '\n' || r == ',' || r == ' ' || r == ';' }) {
				out = append(out, part)
			}
		case []any:
			for _, i := range x {
				walk(i)
			}
		}
	}
	for _, k := range []string{"targets", "target", "hosts", "host", "domains", "ips"} {
		if v, ok := args[k]; ok {
			walk(v)
		}
	}
	if p, ok := args["params"].(map[string]any); ok {
		for _, t := range extractTargets(p) {
			out = append(out, t)
		}
	}
	return out
}

// ---------------------------------------------------------------------------
// Secrets
// ---------------------------------------------------------------------------

// SecretArgKeys returns argument keys that carry a raw secret value. The
// model must never author secrets; they only enter through the secure-input
// card, which is handled on the backend.
func SecretArgKeys(args any) []string {
	var keys []string
	var walk func(prefix string, v any)
	walk = func(prefix string, v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				if naMCP.IsSecretKey(k) {
					if s, ok := val.(string); ok && strings.TrimSpace(s) != "" && !strings.HasPrefix(s, "********") {
						keys = append(keys, prefix+k)
						continue
					}
				}
				walk(prefix+k+".", val)
			}
		case []any:
			for _, i := range x {
				walk(prefix, i)
			}
		}
	}
	walk("", args)
	sort.Strings(keys)
	return keys
}

// RedactArgs returns a copy of args safe for audit, UI and logs.
func RedactArgs(args map[string]any) map[string]any {
	out, _ := naMCP.SanitizeJSON(args, false).(map[string]any)
	if out == nil {
		out = map[string]any{}
	}
	return out
}

// ArgsSummary is a short single-line JSON of redacted args.
func ArgsSummary(args map[string]any) string {
	b, _ := json.Marshal(RedactArgs(args))
	s := string(b)
	if s == "{}" || s == "null" {
		return ""
	}
	return truncate(s, 240)
}

// RedactResult sanitizes a tool result for the model transcript. Values under
// secret keys become {configured: bool}; the raw values are also removed from
// any other string in the result (for example a one-time token embedded in a
// docker command). reveal holds the raw one-time values for the user's screen
// only; it is never stored or sent to the model.
func RedactResult(out any) (safe any, reveal map[string]string) {
	reveal = map[string]string{}
	var collect func(v any)
	collect = func(v any) {
		switch x := v.(type) {
		case map[string]any:
			for k, val := range x {
				if s, ok := val.(string); ok && s != "" && (naMCP.IsSecretKey(k) || strings.EqualFold(k, "token") || strings.HasSuffix(strings.ToLower(k), "_token")) {
					reveal[k] = s
					continue
				}
				collect(val)
			}
		case []any:
			for _, i := range x {
				collect(i)
			}
		}
	}
	collect(out)
	safe = naMCP.SanitizeJSON(out, false)
	if len(reveal) > 0 {
		vals := make([]string, 0, len(reveal))
		for _, v := range reveal {
			if len(v) >= 6 {
				vals = append(vals, v)
			}
		}
		var scrub func(v any) any
		scrub = func(v any) any {
			switch x := v.(type) {
			case map[string]any:
				m := make(map[string]any, len(x))
				for k, val := range x {
					if strings.HasSuffix(strings.ToLower(k), "_token") {
						m[k] = map[string]any{"configured": true}
						continue
					}
					m[k] = scrub(val)
				}
				return m
			case []any:
				a := make([]any, len(x))
				for i, val := range x {
					a[i] = scrub(val)
				}
				return a
			case string:
				for _, s := range vals {
					x = strings.ReplaceAll(x, s, "[redacted]")
				}
				return x
			}
			return v
		}
		safe = scrub(safe)
	}
	return safe, reveal
}

var secretPatterns = []*regexp.Regexp{
	regexp.MustCompile(`AKID[0-9A-Za-z]{10,}`),
	regexp.MustCompile(`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`),
	regexp.MustCompile(`\bsk-[A-Za-z0-9_\-]{16,}`),
	regexp.MustCompile(`https?://\S*(?:access_token=|/hook/|webhook/send\?key=)\S*`),
	regexp.MustCompile(`(?i)((?:secret[_ ]?(?:key|id)|api[_ ]?key|access[_ ]?key(?:[_ ]?id)?|token|password|passwd|密码|密钥|口令)\s*[:=：]\s*)\S{6,}`),
}

// ScrubUserText removes things that look like credentials from a chat
// message before it is stored or sent to the model provider. It returns the
// scrubbed text and whether anything was removed.
func ScrubUserText(s string) (string, bool) {
	changed := false
	for i, re := range secretPatterns {
		if !re.MatchString(s) {
			continue
		}
		changed = true
		if i == len(secretPatterns)-1 {
			s = re.ReplaceAllString(s, "${1}[REDACTED]")
		} else {
			s = re.ReplaceAllString(s, "[REDACTED]")
		}
	}
	return s, changed
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n]) + "…"
}
