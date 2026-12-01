package agent_test

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/Gh0xE9/NextAssets/backend/agent"
	v1 "github.com/Gh0xE9/NextAssets/backend/api/v1"
	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/cloudaccount"
	"github.com/Gh0xE9/NextAssets/backend/biz/mcptoken"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	naMCP "github.com/Gh0xE9/NextAssets/backend/mcp"
	"github.com/Gh0xE9/NextAssets/backend/middleware"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

// fakeProvider replays scripted turns and records every request so tests can
// assert what the model provider would have received.
type fakeProvider struct {
	mu     sync.Mutex
	script []agent.ChatResponse
	seen   [][]agent.Message
	tools  [][]agent.ToolDef
}

func (f *fakeProvider) Chat(_ context.Context, req agent.ChatRequest, onDelta func(string)) (agent.ChatResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := make([]agent.Message, len(req.Messages))
	copy(cp, req.Messages)
	f.seen = append(f.seen, cp)
	f.tools = append(f.tools, req.Tools)
	if len(f.script) == 0 {
		if onDelta != nil {
			onDelta("done")
		}
		return agent.ChatResponse{Content: "done"}, nil
	}
	r := f.script[0]
	f.script = f.script[1:]
	if r.Content != "" && onDelta != nil {
		onDelta(r.Content)
	}
	return r, nil
}

func (f *fakeProvider) allText() string {
	b, _ := json.Marshal(f.seen)
	return string(b)
}

func call(id, name string, args map[string]any) agent.ChatResponse {
	b, _ := json.Marshal(args)
	return agent.ChatResponse{ToolCalls: []agent.ToolCall{{ID: id, Type: "function", Function: agent.FunctionCall{Name: name, Arguments: string(b)}}}}
}

type fx struct {
	db    *gorm.DB
	run   *agent.Runner
	fake  *fakeProvider
	admin *auth.User
	ro    *auth.User
	po    *auth.User
	projA node.Project
}

func setup(t *testing.T) *fx {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv("NEXTASSETS_JWT_SECRET", "test-jwt-secret-32-characters-min!")
	t.Setenv("NEXTASSETS_ADMIN_USER", "bootstrap")
	t.Setenv("NEXTASSETS_ADMIN_PASSWORD", "bootstrap-pass-1")
	t.Setenv("NEXTASSETS_SECRET_KEY", "unit-test-master-key")
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&auth.User{}, &auth.UserProject{}, &mcptoken.Token{}, &node.Project{}, &node.SystemSetting{}, &node.ScanTask{}, &node.ScannerNode{}); err != nil {
		t.Fatal(err)
	}
	if err := cloudaccount.Ensure(db); err != nil {
		t.Fatal(err)
	}
	if err := agent.Ensure(db); err != nil {
		t.Fatal(err)
	}
	authSvc, err := auth.Init(db)
	if err != nil {
		t.Fatal(err)
	}
	projA := node.Project{Name: "alpha"}
	projB := node.Project{Name: "beta"}
	db.Create(&projA)
	db.Create(&projB)
	mk := func(name, role string, pids []uint) *auth.User {
		u, err := authSvc.CreateUser(auth.CreateUserInput{Username: name, Password: name + "-pass-1", Role: role, Enabled: true, ProjectIDs: pids})
		if err != nil {
			t.Fatal(err)
		}
		return u
	}
	admin := mk("admin", auth.RoleAdmin, nil)
	ro := mk("viewer", auth.RoleReadOnly, nil)
	po := mk("alice", auth.RoleProject, []uint{projA.ID})
	tokenSvc, _ := mcptoken.Init(db)

	r := gin.New()
	apiAuth := middleware.Auth(authSvc, "/api/v1/auth/login")
	api := r.Group("/api/v1", apiAuth, middleware.Authorize())
	v1.NewProjectHandler(db).RegisterRoutes(api.Group("/projects"))
	v1.NewSettingsHandler(db).RegisterRoutes(api.Group("/settings"))
	v1.NewUsersHandler(authSvc).RegisterRoutes(api.Group("/users"))
	v1.NewNodesHandler(db).RegisterRoutes(api.Group("/nodes"))
	v1.NewCloudHandler(db).RegisterRoutes(api.Group("/cloud"))
	platform := &naMCP.Platform{Auth: authSvc, Tokens: tokenSvc, API: r}

	fake := &fakeProvider{}
	run := &agent.Runner{DB: db, Registry: platform.ToolsFor, Provider: func() (agent.Provider, error) { return fake, nil }, MaxSteps: 8}
	return &fx{db: db, run: run, fake: fake, admin: admin, ro: ro, po: po, projA: projA}
}

func (f *fx) session(t *testing.T, u *auth.User) string {
	s := agent.Session{SessionKey: "s-" + u.Username + "-" + t.Name(), UserID: u.ID, Title: "New chat"}
	if err := f.db.Create(&s).Error; err != nil {
		t.Fatal(err)
	}
	return s.SessionKey
}

type events struct{ list []agent.Event }

func (e *events) emit(ev agent.Event) { e.list = append(e.list, ev) }

func (e *events) actions() []*agent.ActionView {
	var out []*agent.ActionView
	for _, ev := range e.list {
		if ev.Step != nil && ev.Step.Action != nil {
			out = append(out, ev.Step.Action)
		}
	}
	return out
}

func (e *events) stepStatus(tool string) string {
	s := ""
	for _, ev := range e.list {
		if ev.Step != nil && ev.Step.Tool == tool {
			s = ev.Step.Status
		}
	}
	return s
}

func audits(t *testing.T, db *gorm.DB) []agent.Audit {
	var rows []agent.Audit
	db.Order("id ASC").Find(&rows)
	return rows
}

func TestReadToolRunsDirectlyAndIsAudited(t *testing.T) {
	f := setup(t)
	f.fake.script = []agent.ChatResponse{call("c1", "list_projects", nil), {Content: "You have 2 projects."}}
	key := f.session(t, f.admin)
	ev := &events{}
	if err := f.run.Chat(context.Background(), f.admin, key, "列出我的项目", "zh", ev.emit); err != nil {
		t.Fatal(err)
	}
	if got := ev.stepStatus("list_projects"); got != "ok" {
		t.Fatalf("list_projects status = %q", got)
	}
	// The tool result went back to the model on the second call.
	if len(f.fake.seen) != 2 {
		t.Fatalf("model calls = %d", len(f.fake.seen))
	}
	last := f.fake.seen[1][len(f.fake.seen[1])-1]
	if last.Role != "tool" || !strings.Contains(last.Content, "alpha") {
		t.Fatalf("tool result not passed to model: %+v", last)
	}
	rows := audits(t, f.db)
	if len(rows) != 1 || rows[0].Tool != "list_projects" || rows[0].Status != "ok" || rows[0].Username != "admin" || rows[0].Decision != "auto" {
		t.Fatalf("audit rows = %+v", rows)
	}
}

func TestBillableToolWaitsForConfirm(t *testing.T) {
	f := setup(t)
	f.fake.script = []agent.ChatResponse{call("c1", "provision_cloud_nodes", map[string]any{"count": 2}), {Content: "Cancelled."}}
	key := f.session(t, f.admin)
	ev := &events{}
	if err := f.run.Chat(context.Background(), f.admin, key, "帮我接入腾讯云并下发 2 台节点", "zh", ev.emit); err != nil {
		t.Fatal(err)
	}
	acts := ev.actions()
	if len(acts) != 1 || acts[0].Kind != "confirm" || acts[0].Reason != "billable" || acts[0].Tool != "provision_cloud_nodes" {
		t.Fatalf("expected one billable confirm card, got %+v", acts)
	}
	// The loop paused: only one model call so far and no tool result yet.
	if len(f.fake.seen) != 1 {
		t.Fatalf("loop did not pause, model calls = %d", len(f.fake.seen))
	}
	// A new chat message is refused while the card is open.
	if err := f.run.Chat(context.Background(), f.admin, key, "继续", "zh", (&events{}).emit); err == nil {
		t.Fatal("chat should be blocked while a card is pending")
	}
	ev2 := &events{}
	if err := f.run.Resolve(context.Background(), f.admin, acts[0].ID, "reject", nil, "zh", ev2.emit); err != nil {
		t.Fatal(err)
	}
	if ev2.stepStatus("provision_cloud_nodes") != "cancelled" {
		t.Fatalf("expected cancelled step, got %+v", ev2.list)
	}
	if !strings.Contains(f.fake.allText(), "cancelled_by_user") {
		t.Fatal("model was not told the user declined")
	}
	var a agent.Action
	f.db.Where("action_key = ?", acts[0].ID).First(&a)
	if a.State != "rejected" {
		t.Fatalf("action state = %s", a.State)
	}
	rows := audits(t, f.db)
	if len(rows) != 2 || rows[0].Status != "pending" || rows[1].Decision != "rejected" {
		t.Fatalf("audit = %+v", rows)
	}
	for _, r := range rows {
		if r.Status == "ok" {
			t.Fatal("billable tool must not have run")
		}
	}
}

func TestSecretInputStoresEncryptedAndModelSeesConfigured(t *testing.T) {
	f := setup(t)
	f.fake.script = []agent.ChatResponse{
		call("c1", agent.SecretInputTool, map[string]any{"form": "tencent_cloud_account", "reason": "Needed to provision nodes", "params": map[string]any{"name": "tc-main", "region": "ap-guangzhou"}}),
		{Content: "Tencent Cloud account saved."},
	}
	key := f.session(t, f.admin)
	ev := &events{}
	if err := f.run.Chat(context.Background(), f.admin, key, "帮我接入腾讯云", "zh", ev.emit); err != nil {
		t.Fatal(err)
	}
	acts := ev.actions()
	if len(acts) != 1 || acts[0].Kind != "secret" || acts[0].Form == nil || acts[0].Form.ID != "tencent_cloud_account" {
		t.Fatalf("expected secure-input card, got %+v", acts)
	}
	const sid, skey = "AKIDunitTestFakeSecretId0001", "unit-test-fake-secret-key-0001"
	ev2 := &events{}
	if err := f.run.Resolve(context.Background(), f.admin, acts[0].ID, "submit", map[string]string{"secret_id": sid, "secret_key": skey}, "zh", ev2.emit); err != nil {
		t.Fatal(err)
	}
	// Stored through the cloud-account path, encrypted at rest.
	var acct cloudaccount.Account
	if err := f.db.Where("name = ?", "tc-main").First(&acct).Error; err != nil {
		t.Fatal(err)
	}
	if strings.Contains(acct.SecretID, sid) || strings.Contains(acct.SecretKey, skey) || !strings.HasPrefix(acct.SecretKey, "enc:") {
		t.Fatalf("secret not encrypted at rest: %q", acct.SecretKey[:8])
	}
	gotID, gotKey := acct.Secrets()
	if gotID != sid || gotKey != skey {
		t.Fatal("stored secret does not decrypt to the submitted value")
	}
	// The model transcript only ever saw "configured".
	all := f.fake.allText()
	if strings.Contains(all, sid) || strings.Contains(all, skey) {
		t.Fatal("raw secret reached the model provider")
	}
	if !strings.Contains(all, `\"status\":\"configured\"`) {
		t.Fatalf("model did not receive configured status: %s", all)
	}
	// Nothing persisted or audited contains the raw values.
	for _, tbl := range []any{&[]agent.StoredMessage{}, &[]agent.Action{}, &[]agent.Audit{}} {
		f.db.Find(tbl)
		b, _ := json.Marshal(tbl)
		if strings.Contains(string(b), sid) || strings.Contains(string(b), skey) {
			t.Fatalf("raw secret persisted in %T", tbl)
		}
	}
	for _, e := range append(ev.list, ev2.list...) {
		b, _ := json.Marshal(e)
		if strings.Contains(string(b), sid) || strings.Contains(string(b), skey) {
			t.Fatal("raw secret echoed to the UI stream")
		}
	}
	rows := audits(t, f.db)
	last := rows[len(rows)-1]
	if last.Tool != "create_cloud_account" || last.Gate != "secret" || last.Status != "ok" {
		t.Fatalf("audit = %+v", last)
	}
}

func TestSecretsInModelArgumentsAreRefused(t *testing.T) {
	f := setup(t)
	f.fake.script = []agent.ChatResponse{call("c1", "create_cloud_account", map[string]any{"provider": "tencent", "name": "x", "secret_id": "AKIDmodelInventedValue01", "secret_key": "model-invented-secret"})}
	key := f.session(t, f.admin)
	ev := &events{}
	if err := f.run.Chat(context.Background(), f.admin, key, "add an account", "en", ev.emit); err != nil {
		t.Fatal(err)
	}
	if ev.stepStatus("create_cloud_account") != "denied" {
		t.Fatalf("expected denied, got %+v", ev.list)
	}
	var n int64
	f.db.Model(&cloudaccount.Account{}).Count(&n)
	if n != 0 {
		t.Fatal("account must not be created from model-authored secrets")
	}
	b, _ := json.Marshal(audits(t, f.db))
	if strings.Contains(string(b), "model-invented-secret") {
		t.Fatal("audit stored the raw secret")
	}
}

func TestReadOnlyUserCannotMutate(t *testing.T) {
	f := setup(t)
	f.fake.script = []agent.ChatResponse{
		call("c1", "delete_project", map[string]any{"id": f.projA.ID}),
		call("c2", "create_project", map[string]any{"name": "sneaky"}),
		call("c3", "provision_cloud_nodes", map[string]any{"count": 1}),
	}
	key := f.session(t, f.ro)
	ev := &events{}
	if err := f.run.Chat(context.Background(), f.ro, key, "delete project alpha", "en", ev.emit); err != nil {
		t.Fatal(err)
	}
	for _, tool := range []string{"delete_project", "create_project", "provision_cloud_nodes"} {
		if ev.stepStatus(tool) != "denied" {
			t.Fatalf("%s should be denied for read-only, got %q", tool, ev.stepStatus(tool))
		}
	}
	if len(ev.actions()) != 0 {
		t.Fatal("read-only user must not even get a confirm card for mutate tools")
	}
	var n int64
	f.db.Model(&node.Project{}).Count(&n)
	if n != 2 {
		t.Fatalf("projects changed: %d", n)
	}
	// The model was only offered read tools (plus none of the secret forms).
	for _, d := range f.fake.tools[0] {
		if strings.HasPrefix(d.Name, "delete_") || strings.HasPrefix(d.Name, "create_") || d.Name == agent.SecretInputTool {
			t.Fatalf("read-only registry offered %s", d.Name)
		}
	}
	rows := audits(t, f.db)
	if len(rows) != 3 {
		t.Fatalf("audit rows = %d", len(rows))
	}
	for _, r := range rows {
		if r.Status != "denied" || r.Username != "viewer" {
			t.Fatalf("audit = %+v", r)
		}
	}
}

func TestProjectUserStaysScoped(t *testing.T) {
	f := setup(t)
	f.fake.script = []agent.ChatResponse{call("c1", "list_projects", nil)}
	key := f.session(t, f.po)
	ev := &events{}
	if err := f.run.Chat(context.Background(), f.po, key, "list my projects", "en", ev.emit); err != nil {
		t.Fatal(err)
	}
	all := f.fake.allText()
	if !strings.Contains(all, "alpha") || strings.Contains(all, "beta") {
		t.Fatal("project-only user saw projects outside their scope")
	}
}

func TestUnstatedScanTargetNeedsConfirm(t *testing.T) {
	tool := &struct{}{}
	_ = tool
	f := setup(t)
	reg := map[string]bool{}
	for _, e := range f.run.Registry(f.admin) {
		reg[e.Tool.Name] = true
		if e.Tool.Name != "create_task" {
			continue
		}
		g, r := agent.GateFor(e.Tool, map[string]any{"targets": []any{"http://172.21.0.7"}}, "对 http://172.21.0.7 创建扫描任务")
		if g != agent.GateNone {
			t.Fatalf("stated target should run directly, got %s %s", g, r)
		}
		g, r = agent.GateFor(e.Tool, map[string]any{"targets": []any{"172.21.0.7", "10.0.0.0/8"}}, "对 http://172.21.0.7 创建扫描任务")
		if g != agent.GateConfirm || r != "unstated_targets" {
			t.Fatalf("invented target must need confirm, got %s %s", g, r)
		}
	}
	if !reg["create_task"] {
		t.Fatal("create_task missing from registry")
	}
}

func TestScrubUserText(t *testing.T) {
	in := "my key is SecretKey=abcdEFGH1234567890 and id AKIDabcdefghijklmnop1234"
	out, changed := agent.ScrubUserText(in)
	if !changed || strings.Contains(out, "abcdEFGH1234567890") || strings.Contains(out, "AKIDabcdefghijklmnop1234") {
		t.Fatalf("not scrubbed: %s", out)
	}
	f := setup(t)
	key := f.session(t, f.admin)
	if err := f.run.Chat(context.Background(), f.admin, key, in, "en", (&events{}).emit); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(f.fake.allText(), "abcdEFGH1234567890") {
		t.Fatal("secret typed in chat reached the model")
	}
}

func TestConfirmGateRules(t *testing.T) {
	f := setup(t)
	want := map[string]agent.Gate{
		"list_projects": agent.GateNone, "create_project": agent.GateNone,
		"provision_cloud_nodes": agent.GateConfirm, "update_autoscale_policy": agent.GateConfirm,
		"terminate_cloud_nodes": agent.GateConfirm, "delete_task": agent.GateConfirm,
		"delete_project": agent.GateConfirm, "delete_asset": agent.GateConfirm,
		"delete_node": agent.GateConfirm, "create_user": agent.GateConfirm,
		"update_user": agent.GateConfirm, "delete_user": agent.GateConfirm,
		"update_settings": agent.GateConfirm,
		"disable_node":    agent.GateConfirm, "enable_node": agent.GateNone,
		"list_vulns": agent.GateNone,
	}
	seen := 0
	for _, e := range f.run.Registry(f.admin) {
		w, ok := want[e.Tool.Name]
		if !ok {
			continue
		}
		seen++
		if g, _ := agent.GateFor(e.Tool, map[string]any{}, ""); g != w {
			t.Errorf("%s gate = %s, want %s", e.Tool.Name, g, w)
		}
	}
	if seen != len(want) {
		t.Fatalf("checked %d of %d tools", seen, len(want))
	}
}
