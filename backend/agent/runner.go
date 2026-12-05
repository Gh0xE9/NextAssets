package agent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	naMCP "github.com/Gh0xE9/NextAssets/backend/mcp"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
)

// SecretInputTool is the assistant-only tool the model calls to ask the user
// for credentials through a masked card.
const SecretInputTool = "request_secret_input"

var (
	ErrBusy     = errors.New("the assistant is still working on this conversation")
	ErrNotFound = errors.New("not found")
)

// Event is one server-sent event to the chat UI.
type Event struct {
	Type    string      `json:"type"` // delta | step | action | notice | error | done | session
	Content string      `json:"content,omitempty"`
	Step    *StepView   `json:"step,omitempty"`
	Action  *ActionView `json:"action,omitempty"`
	Session string      `json:"session,omitempty"`
	// Reveal carries one-time values (such as a node enroll token) for the
	// user's screen only. It is never stored or sent to the model.
	Reveal map[string]string `json:"reveal,omitempty"`
}

type StepView struct {
	ID       string      `json:"id"`
	Tool     string      `json:"tool"`
	Title    string      `json:"title,omitempty"`
	Args     string      `json:"args,omitempty"`
	Status   string      `json:"status"` // running | ok | error | denied | pending | cancelled | configured
	Result   string      `json:"result,omitempty"`
	ReadOnly bool        `json:"read_only"`
	Action   *ActionView `json:"action,omitempty"`
}

type ActionView struct {
	ID      string      `json:"id"`
	Kind    string      `json:"kind"`
	Tool    string      `json:"tool"`
	Title   string      `json:"title,omitempty"`
	Reason  string      `json:"reason,omitempty"`
	Args    string      `json:"args,omitempty"`
	Targets []string    `json:"targets,omitempty"`
	State   string      `json:"state"`
	Form    *SecretForm `json:"form,omitempty"`
	Note    string      `json:"note,omitempty"`
}

// Runner executes the tool loop.
type Runner struct {
	DB *gorm.DB
	// Registry returns the RBAC-filtered shared tool registry for a user.
	Registry func(u *auth.User) []naMCP.ToolEntry
	// Provider returns the configured model provider.
	Provider     func() (Provider, error)
	MaxSteps     int
	MaxStepsFunc func() int

	mu    sync.Mutex
	locks map[string]bool
}

func (r *Runner) lock(key string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.locks == nil {
		r.locks = map[string]bool{}
	}
	if r.locks[key] {
		return false
	}
	r.locks[key] = true
	return true
}

func (r *Runner) unlock(key string) {
	r.mu.Lock()
	delete(r.locks, key)
	r.mu.Unlock()
}

type toolset struct {
	entries map[string]naMCP.ToolEntry
	defs    []ToolDef
	forms   []string
}

func (r *Runner) tools(u *auth.User) toolset {
	ts := toolset{entries: map[string]naMCP.ToolEntry{}}
	avail := map[string]bool{}
	for _, e := range r.Registry(u) {
		if excludedTools[e.Tool.Name] {
			continue
		}
		ts.entries[e.Tool.Name] = e
		avail[e.Tool.Name] = true
		desc := e.Tool.Description
		if g, _ := GateFor(e.Tool, map[string]any{}, ""); g == GateConfirm {
			desc += " The platform asks the user to confirm before this runs."
		}
		ts.defs = append(ts.defs, ToolDef{
			Name:        e.Tool.Name,
			Description: desc,
			Parameters:  map[string]any{"type": "object", "additionalProperties": true},
		})
	}
	sort.Slice(ts.defs, func(i, j int) bool { return ts.defs[i].Name < ts.defs[j].Name })
	ts.forms = formIDs(avail)
	if len(ts.forms) > 0 {
		ts.defs = append(ts.defs, ToolDef{
			Name: SecretInputTool,
			Description: "Ask the user for credentials through a secure masked form in the chat. Use this whenever a step needs a cloud SecretId/SecretKey, an AWS access key, a FOFA/Hunter/Quake key or a notification webhook. " +
				"The values are stored encrypted by the platform and never returned to you; you only receive status \"configured\" and non-secret details such as the new account id. " +
				"Never ask the user to paste secrets in chat. For cloud accounts you may pass params.name, params.region, params.instance_type, or params.account_id to update an existing account.",
			Parameters: map[string]any{
				"type": "object",
				"properties": map[string]any{
					"form":   map[string]any{"type": "string", "enum": ts.forms},
					"reason": map[string]any{"type": "string", "description": "One short sentence shown on the card explaining why it is needed."},
					"params": map[string]any{"type": "object", "additionalProperties": true},
				},
				"required": []string{"form"},
			},
		})
	}
	return ts
}

func langName(lang string) string {
	if strings.HasPrefix(strings.ToLower(lang), "en") {
		return "English"
	}
	if strings.HasPrefix(strings.ToLower(lang), "ko") {
		return "Korean"
	}
	return "Simplified Chinese"
}

func systemPrompt(u *auth.User, lang string) string {
	scope := "all projects"
	if u.Role == auth.RoleProject {
		scope = fmt.Sprintf("only projects %v", u.ProjectIDs())
	}
	return strings.Join([]string{
		"You are the NextAssets operations assistant inside the NextAssets asset-discovery console.",
		fmt.Sprintf("You act for the signed-in user %q (role %s, %s) by calling the provided tools. The tools are exactly what this user is allowed to do; if a tool is missing or returns forbidden, tell the user their account lacks that permission and do not look for a workaround.", u.Username, u.Role, scope),
		"Always reply in " + langName(lang) + ". Be concise. After acting, summarise what you did with the ids of created objects.",
		"Use tools to look things up instead of guessing; never invent results, ids or counts.",
		"Only scan targets the user explicitly gave in this conversation. Never add, guess, expand or substitute targets. If the user did not give a target, ask for it.",
		"When a step needs credentials (cloud SecretId/SecretKey, AWS access key, FOFA/Hunter/Quake key, notification webhook), call " + SecretInputTool + ". Never ask the user to type secrets in chat and never put secret values in tool arguments. Afterwards you only learn that the value is configured.",
		"Some actions (billable cloud provisioning or auto-scaling, deleting or terminating anything, user/role/settings changes, scans on targets the user did not state) show the user a confirmation card. Call the tool once and wait; if the user declines, do not retry it.",
		"This platform is for authorised asset inventory. Do not provide exploit code, attack payloads, or instructions for attacking systems.",
	}, "\n")
}

type turnCtx struct {
	r       *Runner
	ctx     context.Context
	u       *auth.User
	session string
	lang    string
	emit    func(Event)
	ts      toolset
}

// Chat stores a user message and runs the loop.
func (r *Runner) Chat(ctx context.Context, u *auth.User, sessionKey, text, lang string, emit func(Event)) error {
	if !r.lock(sessionKey) {
		return ErrBusy
	}
	defer r.unlock(sessionKey)
	var s Session
	if err := r.DB.Where("session_key = ? AND user_id = ?", sessionKey, u.ID).First(&s).Error; err != nil {
		return ErrNotFound
	}
	if r.pendingCount(sessionKey) > 0 {
		return errors.New("answer the pending card in this conversation first")
	}
	clean, changed := ScrubUserText(strings.TrimSpace(text))
	if changed {
		emit(Event{Type: "notice", Content: "secret_scrubbed"})
	}
	now := time.Now()
	r.DB.Create(&StoredMessage{SessionKey: sessionKey, Role: "user", Content: clean})
	updates := map[string]any{"last_message_at": now}
	if s.Title == "" || s.Title == "New chat" || s.Title == "新会话" {
		updates["title"] = truncate(strings.Join(strings.Fields(clean), " "), 30)
	}
	r.DB.Model(&Session{}).Where("id = ?", s.ID).Updates(updates)
	t := &turnCtx{r: r, ctx: ctx, u: u, session: sessionKey, lang: lang, emit: emit, ts: r.tools(u)}
	return t.loop()
}

// Resolve answers a pending action (confirm or secure input) and resumes the
// loop when nothing else is pending. values holds secret form input; it is
// passed straight to the registry tool and then dropped.
func (r *Runner) Resolve(ctx context.Context, u *auth.User, actionKey, decision string, values map[string]string, lang string, emit func(Event)) error {
	var a Action
	if err := r.DB.Where("action_key = ? AND user_id = ?", actionKey, u.ID).First(&a).Error; err != nil {
		return ErrNotFound
	}
	if !r.lock(a.SessionKey) {
		return ErrBusy
	}
	defer r.unlock(a.SessionKey)
	if err := r.DB.Where("id = ?", a.ID).First(&a).Error; err != nil || a.State != "pending" {
		return errors.New("this card was already answered")
	}
	t := &turnCtx{r: r, ctx: ctx, u: u, session: a.SessionKey, lang: lang, emit: emit, ts: r.tools(u)}
	var args map[string]any
	_ = json.Unmarshal([]byte(a.Args), &args)
	if args == nil {
		args = map[string]any{}
	}
	now := time.Now()
	switch {
	case a.Kind == "confirm" && decision == "approve":
		r.DB.Model(&Action{}).Where("id = ?", a.ID).Updates(map[string]any{"state": "approved", "resolved_at": now})
		entry, ok := t.ts.entries[a.ToolName]
		if !ok {
			t.storeTool(a.ToolCallID, a.ToolName, "denied", `{"error":"This tool is not available for your account."}`)
			t.audit(a.ToolName, args, "confirm", "approved", "denied", "tool not available for this role", 0)
		} else {
			t.execute(a.ToolCallID, entry, args, "confirm", "approved")
		}
	case a.Kind == "confirm":
		r.DB.Model(&Action{}).Where("id = ?", a.ID).Updates(map[string]any{"state": "rejected", "resolved_at": now})
		t.storeTool(a.ToolCallID, a.ToolName, "cancelled", `{"status":"cancelled_by_user","message":"The user declined this action. Do not retry it."}`)
		t.audit(a.ToolName, args, "confirm", "rejected", "cancelled", "user declined", 0)
		emit(Event{Type: "step", Step: &StepView{ID: a.ToolCallID, Tool: a.ToolName, Args: ArgsSummary(args), Status: "cancelled"}})
	case a.Kind == "secret" && decision == "submit":
		if err := t.submitSecret(&a, args, values); err != nil {
			return err
		}
	case a.Kind == "secret":
		r.DB.Model(&Action{}).Where("id = ?", a.ID).Updates(map[string]any{"state": "cancelled", "resolved_at": now})
		t.storeTool(a.ToolCallID, SecretInputTool, "cancelled", `{"status":"cancelled_by_user","message":"The user closed the form without entering credentials."}`)
		t.audit(SecretInputTool, args, "secret", "cancelled", "cancelled", "user cancelled", 0)
		emit(Event{Type: "step", Step: &StepView{ID: a.ToolCallID, Tool: SecretInputTool, Args: ArgsSummary(args), Status: "cancelled"}})
	default:
		return errors.New("invalid decision")
	}
	return t.loop()
}

func (t *turnCtx) submitSecret(a *Action, args map[string]any, values map[string]string) error {
	form := SecretForms[a.Form]
	if form == nil {
		return errors.New("unknown form")
	}
	for _, f := range form.Fields {
		if f.Required && strings.TrimSpace(values[f.Key]) == "" {
			return fmt.Errorf("missing field %s", f.Key)
		}
	}
	params, _ := args["params"].(map[string]any)
	if params == nil {
		params = map[string]any{}
	}
	allowed := map[string]bool{}
	for _, p := range form.Params {
		allowed[p] = true
	}
	for k := range params {
		if !allowed[k] {
			delete(params, k)
		}
	}
	toolName, toolArgs, err := form.build(params, values)
	if err != nil {
		return err
	}
	entry, ok := t.ts.entries[toolName]
	if !ok {
		return errors.New("your account cannot store these credentials")
	}
	start := time.Now()
	out, isErr, errText := t.call(entry, toolArgs)
	// Drop raw values as soon as the write returned.
	for k := range values {
		values[k] = ""
	}
	for k := range toolArgs {
		if naMCP.IsSecretKey(k) {
			toolArgs[k] = ""
		}
	}
	if s, ok := toolArgs["settings"].(map[string]any); ok {
		for k := range s {
			s[k] = map[string]any{"configured": true}
		}
	}
	redactedArgs := RedactArgs(toolArgs)
	if isErr {
		// Keep the card open so the user can correct the input.
		t.audit(toolName, redactedArgs, "secret", "submitted", "error", errText, time.Since(start).Milliseconds())
		return fmt.Errorf("%s", errText)
	}
	now := time.Now()
	t.r.DB.Model(&Action{}).Where("id = ?", a.ID).Updates(map[string]any{"state": "submitted", "resolved_at": now})
	safe, _ := RedactResult(out)
	result := map[string]any{"status": "configured", "form": form.ID, "stored_via": toolName}
	if m, ok := safe.(map[string]any); ok {
		for _, k := range []string{"id", "name", "provider", "region", "configured"} {
			if v, ok := m[k]; ok {
				result[k] = v
			}
		}
	}
	b, _ := json.Marshal(result)
	t.storeTool(a.ToolCallID, SecretInputTool, "configured", string(b))
	t.audit(toolName, redactedArgs, "secret", "submitted", "ok", "configured", time.Since(start).Milliseconds())
	t.emit(Event{Type: "step", Step: &StepView{ID: a.ToolCallID, Tool: SecretInputTool, Args: ArgsSummary(args), Status: "configured", Result: string(b)}})
	return nil
}

func (r *Runner) pendingCount(sessionKey string) int64 {
	var n int64
	r.DB.Model(&Action{}).Where("session_key = ? AND state = ?", sessionKey, "pending").Count(&n)
	return n
}

func (t *turnCtx) userText() string {
	var rows []StoredMessage
	t.r.DB.Where("session_key = ? AND role = ?", t.session, "user").Order("id ASC").Find(&rows)
	var b strings.Builder
	for _, m := range rows {
		b.WriteString(m.Content)
		b.WriteString("\n")
	}
	return b.String()
}

func (t *turnCtx) transcript() []Message {
	var rows []StoredMessage
	t.r.DB.Where("session_key = ?", t.session).Order("id ASC").Find(&rows)
	if len(rows) > 80 {
		rows = rows[len(rows)-80:]
	}
	for len(rows) > 0 && rows[0].Role == "tool" {
		rows = rows[1:]
	}
	msgs := []Message{{Role: "system", Content: systemPrompt(t.u, t.lang)}}
	for _, m := range rows {
		msg := Message{Role: m.Role, Content: m.Content, ToolCallID: m.ToolCallID}
		if m.Role == "tool" {
			msg.Name = m.ToolName
		}
		if m.ToolCalls != "" {
			_ = json.Unmarshal([]byte(m.ToolCalls), &msg.ToolCalls)
		}
		msgs = append(msgs, msg)
	}
	return msgs
}

func (t *turnCtx) loop() error {
	maxSteps := t.r.MaxSteps
	if t.r.MaxStepsFunc != nil {
		if n := t.r.MaxStepsFunc(); n > 0 {
			maxSteps = n
		}
	}
	if maxSteps <= 0 {
		maxSteps = 12
	}
	prov, err := t.r.Provider()
	if err != nil {
		return err
	}
	for step := 0; step < maxSteps; step++ {
		if t.r.pendingCount(t.session) > 0 {
			return nil
		}
		if err := t.ctx.Err(); err != nil {
			return err
		}
		var streamed strings.Builder
		resp, err := prov.Chat(t.ctx, ChatRequest{Messages: t.transcript(), Tools: t.ts.defs}, func(d string) {
			streamed.WriteString(d)
			t.emit(Event{Type: "delta", Content: d})
		})
		if err != nil {
			if partial := streamed.String(); partial != "" {
				t.r.DB.Create(&StoredMessage{SessionKey: t.session, Role: "assistant", Content: partial})
			}
			return err
		}
		calls := resp.ToolCalls
		var tc string
		if len(calls) > 0 {
			b, _ := json.Marshal(calls)
			tc = string(b)
		}
		t.r.DB.Create(&StoredMessage{SessionKey: t.session, Role: "assistant", Content: resp.Content, ToolCalls: tc})
		if len(calls) == 0 {
			return nil
		}
		if resp.Content != "" {
			t.emit(Event{Type: "delta", Content: "\n\n"})
		}
		for _, call := range calls {
			t.handleCall(call)
		}
	}
	t.emit(Event{Type: "notice", Content: "max_steps"})
	return nil
}

func (t *turnCtx) handleCall(call ToolCall) {
	name := call.Function.Name
	args := map[string]any{}
	if s := strings.TrimSpace(call.Function.Arguments); s != "" && s != "null" {
		if err := json.Unmarshal([]byte(s), &args); err != nil {
			t.storeTool(call.ID, name, "error", `{"error":"Arguments must be a JSON object."}`)
			t.emit(Event{Type: "step", Step: &StepView{ID: call.ID, Tool: name, Status: "error", Result: "invalid arguments"}})
			return
		}
	}
	if name == SecretInputTool {
		t.requestSecret(call, args)
		return
	}
	entry, ok := t.ts.entries[name]
	if !ok {
		// Read-only and project accounts never receive mutate tools in their
		// registry, so a call to one lands here and is refused.
		t.storeTool(call.ID, name, "denied", `{"error":"forbidden: this tool is not available for your account role."}`)
		t.audit(name, args, "none", "blocked", "denied", "tool not available for this role", 0)
		t.emit(Event{Type: "step", Step: &StepView{ID: call.ID, Tool: name, Args: ArgsSummary(args), Status: "denied", Result: "not permitted for this account"}})
		return
	}
	if keys := SecretArgKeys(args); len(keys) > 0 {
		msg := fmt.Sprintf(`{"error":"Secret values are not accepted in tool arguments (%s). Call %s so the user can enter them in a secure form."}`, strings.Join(keys, ", "), SecretInputTool)
		t.storeTool(call.ID, name, "denied", msg)
		t.audit(name, args, "none", "blocked", "denied", "secret values in model arguments", 0)
		t.emit(Event{Type: "step", Step: &StepView{ID: call.ID, Tool: name, Args: ArgsSummary(args), Status: "denied", Result: "secret values refused"}})
		return
	}
	gate, reason := GateFor(entry.Tool, args, t.userText())
	if gate == GateConfirm {
		a := Action{ActionKey: newKey("a-"), SessionKey: t.session, UserID: t.u.ID, Kind: "confirm", ToolCallID: call.ID, ToolName: name, Args: mustJSON(args), Reason: reason, State: "pending"}
		t.r.DB.Create(&a)
		t.audit(name, args, "confirm", "awaiting", "pending", "waiting for user confirmation", 0)
		av := t.actionView(&a, entry.Tool)
		t.emit(Event{Type: "step", Step: &StepView{ID: call.ID, Tool: name, Title: toolTitle(entry.Tool), Args: ArgsSummary(args), Status: "pending", Action: av}})
		return
	}
	t.execute(call.ID, entry, args, "none", "auto")
}

func (t *turnCtx) requestSecret(call ToolCall, args map[string]any) {
	formID, _ := args["form"].(string)
	ok := false
	for _, id := range t.ts.forms {
		if id == formID {
			ok = true
		}
	}
	if !ok {
		t.storeTool(call.ID, SecretInputTool, "denied", `{"error":"Unknown form or not permitted for this account."}`)
		t.audit(SecretInputTool, args, "secret", "blocked", "denied", "form not available", 0)
		t.emit(Event{Type: "step", Step: &StepView{ID: call.ID, Tool: SecretInputTool, Args: ArgsSummary(args), Status: "denied"}})
		return
	}
	if keys := SecretArgKeys(args); len(keys) > 0 {
		t.storeTool(call.ID, SecretInputTool, "denied", `{"error":"Do not pass secret values; the user types them into the form."}`)
		t.audit(SecretInputTool, args, "secret", "blocked", "denied", "secret values in model arguments", 0)
		t.emit(Event{Type: "step", Step: &StepView{ID: call.ID, Tool: SecretInputTool, Status: "denied"}})
		return
	}
	a := Action{ActionKey: newKey("a-"), SessionKey: t.session, UserID: t.u.ID, Kind: "secret", ToolCallID: call.ID, ToolName: SecretInputTool, Args: mustJSON(args), Form: formID, State: "pending"}
	t.r.DB.Create(&a)
	t.audit(SecretInputTool, args, "secret", "awaiting", "pending", "waiting for secure input", 0)
	t.emit(Event{Type: "step", Step: &StepView{ID: call.ID, Tool: SecretInputTool, Args: ArgsSummary(args), Status: "pending", Action: t.actionView(&a, nil)}})
}

func (t *turnCtx) actionView(a *Action, tool *mcpsdk.Tool) *ActionView {
	var args map[string]any
	_ = json.Unmarshal([]byte(a.Args), &args)
	av := &ActionView{ID: a.ActionKey, Kind: a.Kind, Tool: a.ToolName, Reason: a.Reason, Args: ArgsSummary(args), State: a.State}
	if tool != nil {
		av.Title = toolTitle(tool)
	}
	if a.Reason == "unstated_targets" {
		av.Targets = TargetsNotStated(args, t.userText())
	}
	if a.Kind == "secret" {
		av.Form = SecretForms[a.Form]
		if s, ok := args["reason"].(string); ok {
			av.Note = truncate(s, 200)
		}
	}
	return av
}

func toolTitle(t *mcpsdk.Tool) string {
	if t != nil && t.Annotations != nil && t.Annotations.Title != "" {
		return t.Annotations.Title
	}
	if t != nil {
		return t.Name
	}
	return ""
}

// call runs a registry tool as the user. It returns the raw (unredacted)
// output for the caller to redact.
func (t *turnCtx) call(entry naMCP.ToolEntry, args map[string]any) (out any, isErr bool, errText string) {
	ctx := auth.WithUser(t.ctx, t.u)
	if t.ctx.Err() != nil {
		// Finish a confirmed write even if the browser went away.
		ctx = auth.WithUser(context.Background(), t.u)
	}
	defer func() {
		if rec := recover(); rec != nil {
			log.Printf("[ai-agent] tool %s panicked", entry.Tool.Name)
			out, isErr, errText = nil, true, "internal error"
		}
	}()
	res, o, err := entry.Handler(ctx, nil, args)
	if err != nil {
		return nil, true, err.Error()
	}
	if res != nil && res.IsError {
		var parts []string
		for _, c := range res.Content {
			if tc, ok := c.(*mcpsdk.TextContent); ok {
				parts = append(parts, tc.Text)
			}
		}
		msg := strings.Join(parts, " ")
		if msg == "" {
			msg = "tool failed"
		}
		return o, true, msg
	}
	return o, false, ""
}

func (t *turnCtx) execute(callID string, entry naMCP.ToolEntry, args map[string]any, gate, decision string) {
	name := entry.Tool.Name
	t.emit(Event{Type: "step", Step: &StepView{ID: callID, Tool: name, Title: toolTitle(entry.Tool), Args: ArgsSummary(args), Status: "running", ReadOnly: IsReadOnlyTool(entry.Tool)}})
	start := time.Now()
	out, isErr, errText := t.call(entry, args)
	dur := time.Since(start).Milliseconds()
	if isErr {
		status := "error"
		low := strings.ToLower(errText)
		if strings.Contains(low, "forbidden") || strings.Contains(low, "read-only") || strings.Contains(low, "only administrators") || strings.Contains(low, "permission") {
			status = "denied"
		}
		b, _ := json.Marshal(map[string]any{"error": errText})
		t.storeTool(callID, name, status, string(b))
		t.audit(name, args, gate, decision, status, errText, dur)
		t.emit(Event{Type: "step", Step: &StepView{ID: callID, Tool: name, Title: toolTitle(entry.Tool), Args: ArgsSummary(args), Status: status, Result: truncate(errText, 200), ReadOnly: IsReadOnlyTool(entry.Tool)}})
		return
	}
	safe, reveal := RedactResult(out)
	b, _ := json.Marshal(safe)
	content := string(b)
	if len(content) > 16000 {
		content = content[:16000] + `..."(truncated)"`
	}
	t.storeTool(callID, name, "ok", content)
	t.audit(name, args, gate, decision, "ok", summarize(safe), dur)
	ev := Event{Type: "step", Step: &StepView{ID: callID, Tool: name, Title: toolTitle(entry.Tool), Args: ArgsSummary(args), Status: "ok", Result: summarize(safe), ReadOnly: IsReadOnlyTool(entry.Tool)}}
	if len(reveal) > 0 {
		ev.Reveal = reveal
	}
	t.emit(ev)
}

func summarize(v any) string {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range []string{"list", "items", "data", "records"} {
			if l, ok := x[k].([]any); ok {
				return fmt.Sprintf("%d item(s)", len(l))
			}
		}
		if id, ok := x["id"]; ok {
			return fmt.Sprintf("id=%v", id)
		}
		if m, ok := x["message"].(string); ok {
			return truncate(m, 120)
		}
		return "ok"
	case []any:
		return fmt.Sprintf("%d item(s)", len(x))
	}
	return "ok"
}

func (t *turnCtx) storeTool(callID, name, status, content string) {
	t.r.DB.Create(&StoredMessage{SessionKey: t.session, Role: "tool", Content: content, ToolCallID: callID, ToolName: name, Status: status})
}

func (t *turnCtx) audit(tool string, args map[string]any, gate, decision, status, result string, dur int64) {
	t.r.DB.Create(&Audit{
		UserID: t.u.ID, Username: t.u.Username, Role: t.u.Role, SessionKey: t.session, Tool: tool,
		Args: mustJSON(RedactArgs(args)), Gate: gate, Decision: decision, Status: status,
		Result: truncate(result, 500), DurationMs: dur,
	})
}

func mustJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return "{}"
	}
	return string(b)
}
