package mcp_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	v1 "github.com/Gh0xE9/NextAssets/backend/api/v1"
	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	"github.com/Gh0xE9/NextAssets/backend/biz/mcptoken"
	"github.com/Gh0xE9/NextAssets/backend/biz/node"
	naMCP "github.com/Gh0xE9/NextAssets/backend/mcp"
	"github.com/Gh0xE9/NextAssets/backend/middleware"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

func testDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	if err := db.AutoMigrate(&auth.User{}, &auth.UserProject{}, &mcptoken.Token{}, &node.Project{}, &node.SystemSetting{}, &node.ScanTask{}, &node.ScannerNode{}); err != nil {
		t.Fatal(err)
	}
	return db
}

type fixture struct {
	db       *gorm.DB
	auth     *auth.Service
	tokens   *mcptoken.Service
	server   *httptest.Server
	admin    *auth.User
	ro       *auth.User
	po       *auth.User
	adminTok string
	roTok    string
	poTok    string
	projA    node.Project
	projB    node.Project
}

func setup(t *testing.T) *fixture {
	t.Helper()
	gin.SetMode(gin.TestMode)
	t.Setenv("NEXTASSETS_JWT_SECRET", "test-jwt-secret-32-characters-min!")
	t.Setenv("NEXTASSETS_ADMIN_USER", "bootstrap")
	t.Setenv("NEXTASSETS_ADMIN_PASSWORD", "bootstrap-pass-1")
	db := testDB(t)
	authSvc, err := auth.Init(db)
	if err != nil {
		t.Fatal(err)
	}
	projA := node.Project{Name: "alpha", Description: "A"}
	projB := node.Project{Name: "beta", Description: "B"}
	if err := db.Create(&projA).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&projB).Error; err != nil {
		t.Fatal(err)
	}
	admin, err := authSvc.CreateUser(auth.CreateUserInput{Username: "admin", Password: "admin-pass-1", Role: auth.RoleAdmin, Enabled: true, DisplayName: "Administrator"})
	if err != nil {
		t.Fatal(err)
	}
	ro, err := authSvc.CreateUser(auth.CreateUserInput{Username: "viewer", Password: "viewer-pass-1", Role: auth.RoleReadOnly, Enabled: true})
	if err != nil {
		t.Fatal(err)
	}
	po, err := authSvc.CreateUser(auth.CreateUserInput{Username: "alice", Password: "alice-pass-1", Role: auth.RoleProject, Enabled: true, ProjectIDs: []uint{projA.ID}})
	if err != nil {
		t.Fatal(err)
	}

	if err := node.SaveSettings(db, map[string]string{
		"scan.default_threads":  "200",
		"cloud.secret_id":       "AKIDtencenttest000000",
		"cloud.secret_key":      "tencent-secret-value",
		"aws.access_key_id":     "AKIATESTONLY00000000",
		"aws.secret_access_key": "wJalc/aws-secret-fixture",
		"ai.api_key":            "sk-fixture-openai-key",
		"recon.fofa_key":        "fofa-key-fixture",
	}); err != nil {
		t.Fatal(err)
	}

	tokenSvc, err := mcptoken.Init(db)
	if err != nil {
		t.Fatal(err)
	}

	r := gin.New()
	r.Use(gin.Recovery())
	authHandler := v1.NewAuthHandler(authSvc)
	authHandler.RegisterPublic(r.Group("/api/v1/auth"))
	apiAuth := middleware.Auth(authSvc, "/api/v1/auth/login", "/api/v1/auth/logout")
	api := r.Group("/api/v1", apiAuth, middleware.Authorize(), middleware.Audit())
	authHandler.RegisterPrivate(api.Group("/auth"))
	v1.NewProjectHandler(db).RegisterRoutes(api.Group("/projects"))
	v1.NewSettingsHandler(db).RegisterRoutes(api.Group("/settings"))
	v1.NewUsersHandler(authSvc).RegisterRoutes(api.Group("/users"))
	v1.NewMCPTokenHandler(tokenSvc).RegisterRoutes(api.Group("/mcp/tokens"))
	v1.NewNodesHandler(db).RegisterRoutes(api.Group("/nodes"))
	platform := &naMCP.Platform{Auth: authSvc, Tokens: tokenSvc, API: r}
	r.Any("/mcp", gin.WrapH(platform.Handler()))

	ts := httptest.NewServer(r)
	t.Cleanup(ts.Close)

	mustTok := func(uid uint) string {
		c, err := tokenSvc.Create(uid, mcptoken.CreateInput{Name: "test"})
		if err != nil {
			t.Fatal(err)
		}
		return c.Token
	}
	return &fixture{
		db: db, auth: authSvc, tokens: tokenSvc, server: ts,
		admin: admin, ro: ro, po: po,
		adminTok: mustTok(admin.ID), roTok: mustTok(ro.ID), poTok: mustTok(po.ID),
		projA: projA, projB: projB,
	}
}

type bearerRT struct {
	base  http.RoundTripper
	token string
}

func (b bearerRT) RoundTrip(req *http.Request) (*http.Response, error) {
	r := req.Clone(req.Context())
	r.Header.Set("Authorization", "Bearer "+b.token)
	base := b.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}

func (f *fixture) session(t *testing.T, token string) *mcpsdk.ClientSession {
	t.Helper()
	client := mcpsdk.NewClient(&mcpsdk.Implementation{Name: "nextassets-test", Version: "1"}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	t.Cleanup(cancel)
	sess, err := client.Connect(ctx, &mcpsdk.StreamableClientTransport{
		Endpoint:             f.server.URL + "/mcp",
		HTTPClient:           &http.Client{Transport: bearerRT{token: token}},
		DisableStandaloneSSE: true,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sess.Close() })
	return sess
}

func callTool(t *testing.T, sess *mcpsdk.ClientSession, name string, args map[string]any) (any, bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if args == nil {
		args = map[string]any{}
	}
	res, err := sess.CallTool(ctx, &mcpsdk.CallToolParams{Name: name, Arguments: args})
	if err != nil {
		t.Fatalf("%s protocol error: %v", name, err)
	}
	if res.StructuredContent != nil {
		return res.StructuredContent, res.IsError
	}
	for _, c := range res.Content {
		if tc, ok := c.(*mcpsdk.TextContent); ok {
			var v any
			if json.Unmarshal([]byte(tc.Text), &v) == nil {
				return v, res.IsError
			}
			return tc.Text, res.IsError
		}
	}
	return nil, res.IsError
}

func toolNames(t *testing.T, sess *mcpsdk.ClientSession) map[string]bool {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	res, err := sess.ListTools(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]bool{}
	for _, tool := range res.Tools {
		out[tool.Name] = true
	}
	return out
}

func TestUnauthenticatedMCPRejected(t *testing.T) {
	f := setup(t)
	req, _ := http.NewRequest(http.MethodPost, f.server.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("status %d body %s", resp.StatusCode, body)
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("WWW-Authenticate")), "bearer") {
		t.Fatalf("missing WWW-Authenticate: %s", resp.Header.Get("WWW-Authenticate"))
	}
}

func TestAdminWhoamiAndCreateProject(t *testing.T) {
	f := setup(t)
	sess := f.session(t, f.adminTok)
	out, isErr := callTool(t, sess, "whoami", nil)
	if isErr {
		t.Fatalf("whoami error: %v", out)
	}
	m := asMap(out)
	if m["username"] != "admin" || m["role"] != "admin" || m["can_write"] != true {
		t.Fatalf("whoami: %v", out)
	}
	created, isErr := callTool(t, sess, "create_project", map[string]any{"name": "gamma", "description": "via mcp"})
	if isErr {
		t.Fatalf("admin should create a project: %v", created)
	}
	cm := asMap(created)
	if cm["name"] != "gamma" {
		t.Fatalf("create_project: %v", created)
	}
}

func TestReadOnlyCannotMutate(t *testing.T) {
	f := setup(t)
	sess := f.session(t, f.roTok)
	names := toolNames(t, sess)
	if names["create_project"] || names["create_task"] || names["provision_cloud_nodes"] || names["delete_node"] || names["delete_task"] {
		t.Fatalf("read-only must not see mutate tools: %v", names)
	}
	if !names["whoami"] || !names["list_projects"] || !names["get_settings"] {
		t.Fatalf("read-only should see read tools: %v", names)
	}
	_, isErr := callTool(t, sess, "list_projects", nil)
	if isErr {
		t.Fatal("read-only should list projects")
	}
	// An MCP token is not a console session JWT, so the HTTP API must not accept it.
	req, _ := http.NewRequest(http.MethodPost, f.server.URL+"/api/v1/projects", strings.NewReader(`{"name":"blocked"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+f.roTok)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusOK {
		t.Fatal("read-only MCP token must not create projects on the HTTP API either (token is not a session JWT)")
	}
}

func TestProjectOnlyCannotAccessOtherProject(t *testing.T) {
	f := setup(t)
	sess := f.session(t, f.poTok)
	out, isErr := callTool(t, sess, "list_projects", nil)
	if isErr {
		t.Fatalf("list_projects: %v", out)
	}
	m := asMap(out)
	list, _ := m["list"].([]any)
	if len(list) != 1 {
		t.Fatalf("project-only should see 1 project, got %v", out)
	}
	row := asMap(list[0])
	if uintFromTest(row["id"]) != f.projA.ID || row["name"] != "alpha" {
		t.Fatalf("unexpected project list: %v", out)
	}
	hidden, isErr := callTool(t, sess, "get_project", map[string]any{"id": f.projB.ID})
	if !isErr {
		t.Fatalf("project-only must not get another project: %v", hidden)
	}
}

func TestGetSettingsRedactsSecrets(t *testing.T) {
	f := setup(t)
	sess := f.session(t, f.adminTok)
	out, isErr := callTool(t, sess, "get_settings", nil)
	if isErr {
		t.Fatalf("get_settings: %v", out)
	}
	raw, _ := json.Marshal(out)
	s := string(raw)
	for _, sec := range []string{
		"AKIDtencenttest000000", "tencent-secret-value", "AKIATESTONLY00000000",
		"wJalc/aws-secret-fixture", "sk-fixture-openai-key", "fofa-key-fixture",
	} {
		if strings.Contains(s, sec) {
			t.Fatalf("secret %q leaked: %s", sec, s)
		}
	}
}

func TestRevokeTokenStopsAccess(t *testing.T) {
	f := setup(t)
	created, err := f.tokens.Create(f.admin.ID, mcptoken.CreateInput{Name: "temp"})
	if err != nil {
		t.Fatal(err)
	}
	sess := f.session(t, created.Token)
	if _, isErr := callTool(t, sess, "whoami", nil); isErr {
		t.Fatal("token should work before revoke")
	}
	if err := f.tokens.Revoke(f.admin.ID, created.ID); err != nil {
		t.Fatal(err)
	}
	req, _ := http.NewRequest(http.MethodPost, f.server.URL+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25","capabilities":{},"clientInfo":{"name":"t","version":"1"}}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Authorization", "Bearer "+created.Token)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("revoked token status %d", resp.StatusCode)
	}
}

func asMap(v any) map[string]any {
	switch t := v.(type) {
	case map[string]any:
		return t
	default:
		b, _ := json.Marshal(v)
		var m map[string]any
		_ = json.Unmarshal(b, &m)
		return m
	}
}

func uintFromTest(v any) uint {
	switch t := v.(type) {
	case float64:
		return uint(t)
	case int:
		return uint(t)
	case uint:
		return t
	case json.Number:
		n, _ := t.Int64()
		return uint(n)
	default:
		return 0
	}
}

func TestMain(m *testing.M) {
	os.Exit(m.Run())
}
