package mcp

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/Gh0xE9/NextAssets/backend/biz/auth"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
)

// ToolHandler is the in-process signature shared by the MCP server and the
// in-product AI assistant. The request argument is unused by every handler
// and may be nil when called in-process.
type ToolHandler = mcpsdk.ToolHandlerFor[map[string]any, any]

// ToolEntry is one tool in the shared registry.
type ToolEntry struct {
	Tool    *mcpsdk.Tool
	Handler ToolHandler
}

func (p *Platform) registerTools(s *mcpsdk.Server, u *auth.User) {
	for _, e := range p.ToolsFor(u) {
		mcpsdk.AddTool(s, e.Tool, e.Handler)
	}
}

// ToolsFor returns the tools visible to u after RBAC filtering. It is the
// single tool registry used by the MCP endpoint, the stdio bridge and the
// in-product AI assistant, so role checks and secret redaction live in one
// place. Handlers must be called with a context carrying auth.WithUser(u).
func (p *Platform) ToolsFor(u *auth.User) []ToolEntry {
	var out []ToolEntry
	add := func(readOnly, adminOnly, write bool, t *mcpsdk.Tool, fn func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error)) {
		if adminOnly && !u.IsAdmin() {
			return
		}
		if write && !u.CanWrite() {
			return
		}
		if !readOnly && !write && !u.CanWrite() && !strings.HasPrefix(t.Name, "create_mcp_token") && !strings.HasPrefix(t.Name, "revoke_mcp_token") {
			return
		}
		out = append(out, ToolEntry{Tool: t, Handler: fn})
	}

	// Identity
	add(true, false, false, &mcpsdk.Tool{
		Name: "whoami", Description: "Return the authenticated user, role, permissions, and assigned project IDs.",
		Annotations: roAnn("Who am I"),
	}, p.whoami)

	// Projects
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_projects", Description: "List projects visible to the current user.",
		Annotations: roAnn("List projects"),
	}, p.getPath("/api/v1/projects", nil))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_project", Description: "Get one project by id if the current user can access it.",
		Annotations: roAnn("Get project"),
	}, p.getProject)
	add(false, true, true, &mcpsdk.Tool{
		Name: "create_project", Description: "Create a project. Administrator only. Requires name.",
		Annotations: wrAnn("Create project", false),
	}, p.postPath("/api/v1/projects", "name"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "update_project", Description: "Update a project name or description. Administrator only. Requires id.",
		Annotations: wrAnn("Update project", false),
	}, p.patchID("/api/v1/projects"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "delete_project", Description: "Delete a project by id. Administrator only.",
		Annotations: wrAnn("Delete project", true),
	}, p.deleteID("/api/v1/projects"))

	// Assets
	add(true, false, false, &mcpsdk.Tool{
		Name: "search_assets", Description: "Search or list assets. Optional query, page, and size (POST /api/v1/assets/query).",
		Annotations: roAnn("Search assets"),
	}, p.searchAssets)
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_asset", Description: "Get a single asset by numeric id.",
		Annotations: roAnn("Get asset"),
	}, p.getID("/api/v1/assets"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "export_assets", Description: "Export assets matching a query as allowed by the console (CSV/JSON). Optional query and format.",
		Annotations: roAnn("Export assets"),
	}, p.exportAssets)
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_asset_findings", Description: "Get findings for an asset. kind is one of: vulns, sensitive, api, js, fingerprints, directory, spider, cors, sourcemap, changes, snapshots, screenshot.",
		Annotations: roAnn("Get asset findings"),
	}, p.assetFindings)
	add(false, false, true, &mcpsdk.Tool{
		Name: "update_asset", Description: "Update fields on an asset by id.",
		Annotations: wrAnn("Update asset", false),
	}, p.putID("/api/v1/assets"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "delete_asset", Description: "Delete an asset by id.",
		Annotations: wrAnn("Delete asset", true),
	}, p.deleteID("/api/v1/assets"))

	// Tasks
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_tasks", Description: "List scan tasks. Optional project_id, status, limit, and offset.",
		Annotations: roAnn("List scan tasks"),
	}, p.listTasks)
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_task", Description: "Get a scan task by id, including engine options and status.",
		Annotations: roAnn("Get scan task"),
	}, p.getID("/api/v1/scan-tasks"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "create_task", Description: "Create a scan task. Requires targets (array of hosts or CIDRs you are authorized to test). Optional name, project_id, engine (nextassets or fscan), engines (array, e.g. [\"nextassets\",\"fscan\"] to run both), ports, threads, timeout_sec, screenshot, dir_scan, crawl, brute, poc (bundled fscan POC checks only), tags, slice, node_id, node_ids, and fscan_opts.",
		Annotations: wrAnn("Create scan task", false),
	}, p.createTask)
	add(false, false, true, &mcpsdk.Tool{
		Name: "control_task", Description: "Control a scan task. action is one of: pause, resume, cancel, retry. Requires id.",
		Annotations: wrAnn("Control scan task", false),
	}, p.controlTask)
	add(false, false, true, &mcpsdk.Tool{
		Name: "delete_task", Description: "Delete a dispatched scan task by id. In-progress tasks are cancelled first. This removes the task record only, not assets in the inventory.",
		Annotations: wrAnn("Delete scan task", true),
	}, p.deleteID("/api/v1/scan-tasks"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "batch_tasks", Description: "Batch-control scan tasks. Requires action (pause, resume, cancel, retry, or delete) and ids (array).",
		Annotations: wrAnn("Batch scan tasks", true),
	}, p.batchTasks)
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_task_assets", Description: "List assets discovered by a scan task. Requires task id.",
		Annotations: roAnn("List task assets"),
	}, p.getNamedID("/api/v1/scan-tasks/%d/assets", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_task_vulns", Description: "List vulnerabilities reported for a scan task. Requires task id.",
		Annotations: roAnn("List task vulnerabilities"),
	}, p.getNamedID("/api/v1/scan-tasks/%d/vulns", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_project_assets", Description: "List assets in a project. Requires project id.",
		Annotations: roAnn("List project assets"),
	}, p.getNamedID("/api/v1/projects/%d/assets", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_project_vulns", Description: "List vulnerabilities in a project. Requires project id.",
		Annotations: roAnn("List project vulnerabilities"),
	}, p.getNamedID("/api/v1/projects/%d/vulns", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_project_stats", Description: "Get asset and finding counts for a project. Requires project id.",
		Annotations: roAnn("Get project stats"),
	}, p.getNamedID("/api/v1/projects/%d/stats", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_vulns", Description: "List vulnerabilities across assets the current user can access. Optional q, risk, status, project_id, task_id, asset_id, service, from, to, sort, order, page, and page_size. Results are the corroborated, deduplicated store; payloads are never returned.",
		Annotations: roAnn("List vulnerabilities"),
	}, p.getPath("/api/v1/vulns", []string{"q", "risk", "status", "project_id", "task_id", "asset_id", "service", "from", "to", "sort", "order", "page", "page_size"}))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_vuln", Description: "Get one vulnerability and the assets it is linked to. Requires id. Payloads are never returned.",
		Annotations: roAnn("Get vulnerability"),
	}, p.getID("/api/v1/vulns"))

	// Nodes (writes are admin-only via API middleware)
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_nodes", Description: "List scanner nodes and their status.",
		Annotations: roAnn("List nodes"),
	}, p.getPath("/api/v1/nodes", nil))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_node", Description: "Get a scanner node by id. Connection secrets are never returned after creation.",
		Annotations: roAnn("Get node"),
	}, p.getID("/api/v1/nodes"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "create_node", Description: "Create a scanner node record and return one-time connect information. Administrator only. The node enroll token is shown only in this result. The shared NATS token is never returned.",
		Annotations: wrAnn("Create node", false),
	}, p.createNode)
	add(false, true, true, &mcpsdk.Tool{
		Name: "update_node", Description: "Update a scanner node name, region, or remark. Administrator only. Requires id.",
		Annotations: wrAnn("Update node", false),
	}, p.putID("/api/v1/nodes"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "delete_node", Description: "Delete a scanner node. Administrator only. Requires id. Set force=true to requeue unfinished tasks and force-delete.",
		Annotations: wrAnn("Delete node", true),
	}, p.deleteNode)
	add(false, true, true, &mcpsdk.Tool{
		Name: "batch_nodes", Description: "Batch-delete scanner nodes. Administrator only. Requires ids. Set force=true to requeue unfinished tasks and force-delete.",
		Annotations: wrAnn("Batch delete nodes", true),
	}, p.batchNodes)
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_node_tasks", Description: "List recent tasks assigned to a scanner node. Requires id.",
		Annotations: roAnn("List node tasks"),
	}, p.getNamedID("/api/v1/nodes/%d/tasks", "id"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "revoke_node", Description: "Revoke and rotate a scanner node's enroll token. Administrator only. Requires id. The new token is shown only in this result. NATS tokens are never returned.",
		Annotations: wrAnn("Revoke node token", true),
	}, p.revokeNode)
	add(false, true, true, &mcpsdk.Tool{
		Name: "enable_node", Description: "Enable a scanner node so it can receive new scan work again. Administrator only. Requires id. In-flight work is not changed.",
		Annotations: wrAnn("Enable node", false),
	}, p.enableNode)
	add(false, true, true, &mcpsdk.Tool{
		Name: "disable_node", Description: "Disable a scanner node so it is not assigned new scan work. Administrator only. Requires id. Dispatched or running tasks on that node are left to finish; pending work is returned to the queue. Warns if no eligible nodes remain.",
		Annotations: wrAnn("Disable node", true),
	}, p.disableNode)

	// Templates
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_templates", Description: "List scan templates available to the current user.",
		Annotations: roAnn("List scan templates"),
	}, p.getPath("/api/v1/templates", nil))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_template", Description: "Get a scan template by id.",
		Annotations: roAnn("Get scan template"),
	}, p.getID("/api/v1/templates"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "create_template", Description: "Create a scan template. Requires name; optional engine and scan parameters.",
		Annotations: wrAnn("Create scan template", false),
	}, p.postPath("/api/v1/templates", "name"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "update_template", Description: "Update a scan template. Requires id.",
		Annotations: wrAnn("Update scan template", false),
	}, p.putID("/api/v1/templates"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "delete_template", Description: "Delete a scan template. Requires id.",
		Annotations: wrAnn("Delete scan template", true),
	}, p.deleteID("/api/v1/templates"))

	// Schedules
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_schedules", Description: "List scan schedules visible to the current user.",
		Annotations: roAnn("List schedules"),
	}, p.getPath("/api/v1/schedules", nil))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_schedule", Description: "Get a scan schedule by id.",
		Annotations: roAnn("Get schedule"),
	}, p.getID("/api/v1/schedules"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "create_schedule", Description: "Create a scan schedule (interval or cron) using an existing template or inline parameters.",
		Annotations: wrAnn("Create schedule", false),
	}, p.postPath("/api/v1/schedules"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "update_schedule", Description: "Update a scan schedule. Requires id.",
		Annotations: wrAnn("Update schedule", false),
	}, p.putID("/api/v1/schedules"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "delete_schedule", Description: "Delete a scan schedule. Requires id.",
		Annotations: wrAnn("Delete schedule", true),
	}, p.deleteID("/api/v1/schedules"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "enable_schedule", Description: "Enable or disable a schedule. Requires id; optional enabled (default true).",
		Annotations: wrAnn("Enable schedule", false),
	}, p.enableSchedule)
	add(false, false, true, &mcpsdk.Tool{
		Name: "run_schedule", Description: "Run a schedule immediately. Requires id.",
		Annotations: wrAnn("Run schedule now", false),
	}, p.postNamedID("/api/v1/schedules/%d/run", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_schedule_runs", Description: "List recent runs of a schedule. Requires id.",
		Annotations: roAnn("List schedule runs"),
	}, p.getNamedID("/api/v1/schedules/%d/runs", "id"))

	// Changes, monitor, notify, watch, overview
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_changes", Description: "List asset change events. Optional project_id, asset_id, task_id, type, page, page_size.",
		Annotations: roAnn("List asset changes"),
	}, p.getPath("/api/v1/changes", []string{"project_id", "asset_id", "task_id", "type", "page", "page_size"}))
	add(true, false, false, &mcpsdk.Tool{
		Name: "compare_diffs", Description: "Compare two scans by task ID. Requires from_task and to_task.",
		Annotations: roAnn("Compare asset diffs"),
	}, p.getPath("/api/v1/diffs", []string{"from_task", "to_task"}))
	add(true, false, false, &mcpsdk.Tool{
		Name: "suggest_diffs", Description: "Suggest snapshot or task pairs that can be compared.",
		Annotations: roAnn("Suggest diffs"),
	}, p.getPath("/api/v1/diffs/suggest", []string{"project_id"}))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_monitor", Description: "Get the project monitoring configuration. Requires project id.",
		Annotations: roAnn("Get monitor"),
	}, p.getNamedID("/api/v1/projects/%d/monitor", "id"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "update_monitor", Description: "Update project monitoring configuration. Requires project id.",
		Annotations: wrAnn("Update monitor", false),
	}, p.putNamedID("/api/v1/projects/%d/monitor", "id"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "run_monitor", Description: "Run project monitoring now. Requires project id.",
		Annotations: wrAnn("Run monitor", false),
	}, p.postNamedID("/api/v1/projects/%d/monitor/run", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_notify_channels", Description: "List notification channels and whether each is configured. Channel secrets are never returned.",
		Annotations: roAnn("List notify channels"),
	}, p.getPath("/api/v1/notify/channels", nil))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_watch", Description: "Get exposure-monitoring configuration.",
		Annotations: roAnn("Get watch config"),
	}, p.getPath("/api/v1/watch", nil))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_watch_findings", Description: "List exposure-monitoring findings (certificate expiry and watched ports). Optional kind (cert|port) and open (true|false).",
		Annotations: roAnn("List watch findings"),
	}, p.getPath("/api/v1/watch/findings", []string{"kind", "open"}))
	add(false, false, true, &mcpsdk.Tool{
		Name: "run_watch", Description: "Run exposure monitoring now.",
		Annotations: wrAnn("Run watch", false),
	}, p.postPath("/api/v1/watch/run"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_overview", Description: "Get the home overview totals for the current user.",
		Annotations: roAnn("Get overview"),
	}, p.getPath("/api/v1/dashboard/overview", nil))

	// Passive mapping
	add(true, false, false, &mcpsdk.Tool{
		Name: "passive_count", Description: "Request match counts for FOFA, Hunter, or Quake queries. Pass platforms: [{platform: 'fofa'|'hunter'|'quake', query: '...'}]. Does not return vendor API keys.",
		Annotations: roAnn("Passive mapping count"),
	}, p.postPath("/api/v1/passive/count"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "passive_pull", Description: "Pull a limited number of passive-mapping results into local storage. Pass platforms: [{platform, query}], size, and optional project_id.",
		Annotations: wrAnn("Passive mapping pull", false),
	}, p.postPath("/api/v1/passive/pull"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_passive_jobs", Description: "List passive-mapping jobs.",
		Annotations: roAnn("List passive jobs"),
	}, p.getPath("/api/v1/passive/jobs", []string{"limit", "offset"}))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_passive_job", Description: "Get a passive-mapping job by id.",
		Annotations: roAnn("Get passive job"),
	}, p.getNamedID("/api/v1/passive/jobs/%d", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_passive_assets", Description: "List assets stored for a passive-mapping job. Requires job id.",
		Annotations: roAnn("List passive assets"),
	}, p.getNamedID("/api/v1/passive/jobs/%d/assets", "id"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "dispatch_passive_scan", Description: "Dispatch a scan from a passive-mapping job. Requires job id and the same fields the console sends (for example project_id).",
		Annotations: wrAnn("Dispatch passive scan", false),
	}, p.postNamedID("/api/v1/passive/jobs/%d/scan", "id"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "delete_passive_job", Description: "Delete a passive-mapping job. Requires id.",
		Annotations: wrAnn("Delete passive job", true),
	}, p.deleteNamedID("/api/v1/passive/jobs/%d", "id"))

	// Settings and users (admin writes). get_settings is visible to all roles like the console GET.
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_settings", Description: "Get platform settings. Secret values are never returned; secret keys become {configured: true|false}.",
		Annotations: roAnn("Get settings"),
	}, p.getSettings)
	add(false, true, true, &mcpsdk.Tool{
		Name: "update_settings", Description: "Update platform settings. Administrator only. Pass a settings object; leave secret fields empty to keep the stored value. Results are redacted.",
		Annotations: wrAnn("Update settings", false),
	}, p.updateSettings)
	add(true, true, false, &mcpsdk.Tool{
		Name: "list_users", Description: "List console users. Administrator only. Passwords are never returned.",
		Annotations: roAnn("List users"),
	}, p.getPath("/api/v1/users", nil))
	add(false, true, true, &mcpsdk.Tool{
		Name: "create_user", Description: "Create a console user. Administrator only. Requires username, password, and role (admin, readonly, or project). Project users need project_ids.",
		Annotations: wrAnn("Create user", false),
	}, p.postPath("/api/v1/users", "username", "password", "role"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "update_user", Description: "Update a console user. Administrator only. Requires id. The last administrator cannot be locked out.",
		Annotations: wrAnn("Update user", false),
	}, p.putID("/api/v1/users"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "delete_user", Description: "Delete a console user. Administrator only. Requires id. The last administrator cannot be deleted.",
		Annotations: wrAnn("Delete user", true),
	}, p.deleteID("/api/v1/users"))
	add(true, true, false, &mcpsdk.Tool{
		Name: "list_cloud_accounts", Description: "List Tencent Cloud and AWS accounts. Secret keys are never returned; the API only reports whether a key is configured. Optional provider filter.",
		Annotations: roAnn("List cloud accounts"),
	}, p.getPath("/api/v1/cloud/accounts", []string{"provider"}))
	add(false, true, true, &mcpsdk.Tool{
		Name: "create_cloud_account", Description: "Create a Tencent Cloud or AWS account (provider, name, secret_id, secret_key, region or regions, instance_type, and optional network fields). Administrator only. Secrets are stored encrypted and never echoed.",
		Annotations: wrAnn("Create cloud account", false),
	}, p.postPath("/api/v1/cloud/accounts", "name"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "update_cloud_account", Description: "Update a cloud account. Administrator only. Requires id. Leave secret fields empty to keep the stored value. Secrets are never echoed.",
		Annotations: wrAnn("Update cloud account", false),
	}, p.putID("/api/v1/cloud/accounts"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "delete_cloud_account", Description: "Delete a cloud account. Administrator only. Requires id. Does not terminate running instances.",
		Annotations: wrAnn("Delete cloud account", true),
	}, p.deleteID("/api/v1/cloud/accounts"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "provision_cloud_nodes", Description: "Dispatch official scanner nodes on configured Tencent Cloud or AWS accounts. Administrator only. Requires count (1-20). Optional account_ids, region, instance_type, host_rule, and scanner_image. platform.public_nats_url must already be set. This calls the real cloud API and can incur cost; do not use it unless the user explicitly asked to provision.",
		Annotations: wrAnn("Provision cloud nodes", false),
	}, p.postPath("/api/v1/cloud/provision", "count"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "terminate_cloud_nodes", Description: "Terminate provisioned cloud scanner instances. Administrator only. Pass items [{account_id, instance_id, region}] or account_id, region, and instance_ids.",
		Annotations: wrAnn("Terminate cloud nodes", true),
	}, p.postPath("/api/v1/cloud/terminate"))
	add(true, true, false, &mcpsdk.Tool{
		Name: "list_cloud_instances", Description: "List provisioned cloud scanner instances and registration status. Administrator only. Optional account_id or account_ids.",
		Annotations: roAnn("List cloud instances"),
	}, p.getPath("/api/v1/cloud/instances", []string{"account_id", "account_ids"}))
	add(true, true, false, &mcpsdk.Tool{
		Name: "list_cloud_host_rules", Description: "List cloud security-group or host rules used when dispatching nodes. Administrator only. Optional account_id or account_ids.",
		Annotations: roAnn("List cloud host rules"),
	}, p.getPath("/api/v1/cloud/host-rules", []string{"account_id", "account_ids"}))
	add(false, true, true, &mcpsdk.Tool{
		Name: "test_aws_account", Description: "Test an AWS account connection with already stored credentials. Administrator only. Optional account_id. Does not return secrets.",
		Annotations: wrAnn("Test AWS account", false),
	}, p.postPath("/api/v1/cloud/aws/test"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "sync_aws_assets", Description: "Sync EC2 instances and Elastic IPs from a stored AWS account into Asset Center (read-only AWS Describe APIs). Administrator only. Optional account_id and project_id. Does not scan targets.",
		Annotations: wrAnn("Sync AWS assets", false),
	}, p.postPath("/api/v1/cloud/aws/sync"))
	add(true, true, false, &mcpsdk.Tool{
		Name: "get_autoscale_policy", Description: "Get the cloud scanner auto-scaling policy. The default is off unless an administrator has enabled it.",
		Annotations: roAnn("Get autoscale policy"),
	}, p.getPath("/api/v1/autoscale/policy", nil))
	add(false, true, true, &mcpsdk.Tool{
		Name: "update_autoscale_policy", Description: "Update the auto-scaling policy. Administrator only. The policy stays disabled unless enabled is explicitly set to true. Optional min_nodes, max_nodes, max_instances, scale_down_enabled, and account or image fields.",
		Annotations: wrAnn("Update autoscale policy", false),
	}, p.postAutoscalePolicy)
	add(true, true, false, &mcpsdk.Tool{
		Name: "get_autoscale_status", Description: "Get auto-scaling status, including current and desired node counts.",
		Annotations: roAnn("Get autoscale status"),
	}, p.getPath("/api/v1/autoscale/status", nil))
	add(true, true, false, &mcpsdk.Tool{
		Name: "list_autoscale_events", Description: "List recent auto-scaling events.",
		Annotations: roAnn("List autoscale events"),
	}, p.getPath("/api/v1/autoscale/events", []string{"limit"}))
	add(false, true, true, &mcpsdk.Tool{
		Name: "dry_run_autoscale", Description: "Preview what the auto-scaling policy would do without provisioning or terminating instances. Administrator only.",
		Annotations: wrAnn("Dry-run autoscale", false),
	}, p.postPath("/api/v1/autoscale/dry-run"))

	add(true, false, false, &mcpsdk.Tool{
		Name: "list_fscan_opts", Description: "List fscan option field definitions used when creating a task with the fscan engine.",
		Annotations: roAnn("List fscan options"),
	}, p.getPath("/api/v1/fscan/opts", nil))

	// Fingerprint library and Nuclei template library (admin manages writes).
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_fingerprints", Description: "List user-maintained fingerprint rules. Pass enabled=true/false to filter, or q / category.",
		Annotations: roAnn("List fingerprint rules"),
	}, p.getPath("/api/v1/fingerprints", []string{"q", "category", "enabled"}))
	add(false, true, true, &mcpsdk.Tool{
		Name: "create_fingerprint", Description: "Create a fingerprint rule. Provide name and at least one pattern: header+header_re, body_re, title_re or icon_hash; version_re extracts a version. Administrator only.",
		Annotations: wrAnn("Create fingerprint rule", false),
	}, p.postPath("/api/v1/fingerprints"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "import_fingerprints", Description: "Import fingerprint rules from a YAML list or JSON array pasted in text. Administrator only.",
		Annotations: wrAnn("Import fingerprint rules", false),
	}, p.postPath("/api/v1/fingerprints/import"))
	add(false, true, true, &mcpsdk.Tool{
		Name: "test_fingerprints", Description: "Run the enabled fingerprint rules against a pasted response (headers map, body, title, icon_hash) and return the matches.",
		Annotations: roAnn("Test fingerprint rules"),
	}, p.postPath("/api/v1/fingerprints/test"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_nuclei_templates", Description: "List Nuclei templates. Pass enabled=true/false, severity, or q.",
		Annotations: roAnn("List Nuclei templates"),
	}, p.getPath("/api/v1/nuclei/templates", []string{"q", "severity", "enabled"}))
	add(false, true, true, &mcpsdk.Tool{
		Name: "import_nuclei_templates", Description: "Import Nuclei YAML templates from text; multiple documents separated by --- are imported in one call. Administrator only.",
		Annotations: wrAnn("Import Nuclei templates", false),
	}, p.postPath("/api/v1/nuclei/templates/import"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_nuclei_status", Description: "Get Nuclei template totals and how many are enabled.",
		Annotations: roAnn("Get Nuclei status"),
	}, p.getPath("/api/v1/nuclei/status", nil))
	add(false, false, true, &mcpsdk.Tool{
		Name: "import_scan_results", Description: "Import third-party scan results (plain lines, fscan output, Nuclei JSONL or nmap XML) into the asset center. Pass text and optionally format, project_id, scan=true to dispatch a follow-up scan.",
		Annotations: wrAnn("Import scan results", false),
	}, p.postPath("/api/v1/assets/import"))

	add(true, false, false, &mcpsdk.Tool{
		Name: "get_dashboard", Description: "Get a dashboard view. view is one of: overview (default), trends, geographic, security, realtime.",
		Annotations: roAnn("Get dashboard"),
	}, p.getDashboard)
	add(false, true, true, &mcpsdk.Tool{
		Name: "clear_dashboard_cache", Description: "Clear the dashboard cache. Administrator only.",
		Annotations: wrAnn("Clear dashboard cache", false),
	}, p.postPath("/api/v1/dashboard/cache/clear"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "create_asset", Description: "Create an asset record. Pass the same fields the console uses.",
		Annotations: wrAnn("Create asset", false),
	}, p.postPath("/api/v1/assets"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "batch_assets", Description: "Batch-update or delete assets as the console allows. Requires action and ids.",
		Annotations: wrAnn("Batch assets", true),
	}, p.postPath("/api/v1/assets/batch", "action", "ids"))
	add(false, false, true, &mcpsdk.Tool{
		Name: "rescan_asset", Description: "Queue a rescan for an asset. Requires id.",
		Annotations: wrAnn("Rescan asset", false),
	}, p.postNamedID("/api/v1/assets/%d/scan", "id"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_asset_stats", Description: "Get asset inventory statistics.",
		Annotations: roAnn("Get asset stats"),
	}, p.getPath("/api/v1/assets/stats", nil))
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_asset_tags", Description: "List known asset tags.",
		Annotations: roAnn("List asset tags"),
	}, p.getPath("/api/v1/assets/tags", nil))
	add(false, true, true, &mcpsdk.Tool{
		Name: "batch_projects", Description: "Batch-delete projects. Administrator only. Requires action=delete and ids.",
		Annotations: wrAnn("Batch projects", true),
	}, p.postPath("/api/v1/projects/batch", "action", "ids"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "export_project", Description: "Export a project report or data. Requires id. Optional format (excel, pdf, csv, json) as the API supports.",
		Annotations: roAnn("Export project"),
	}, p.exportProject)
	add(true, false, false, &mcpsdk.Tool{
		Name: "export_task", Description: "Export a task report or data. Requires id. Optional format as the API supports.",
		Annotations: roAnn("Export task"),
	}, p.exportTask)
	add(false, true, true, &mcpsdk.Tool{
		Name: "test_notify_channel", Description: "Send a test message on a configured notification channel. Administrator only. Pass the same body the console uses (channel).",
		Annotations: wrAnn("Test notify channel", false),
	}, p.postPath("/api/v1/notify/test"))
	add(true, true, false, &mcpsdk.Tool{
		Name: "get_user", Description: "Get a console user by id. Administrator only. Passwords are never returned.",
		Annotations: roAnn("Get user"),
	}, p.getID("/api/v1/users"))
	add(true, false, false, &mcpsdk.Tool{
		Name: "get_ai_status", Description: "Get whether the AI assistant is configured. The API key is never returned.",
		Annotations: roAnn("Get AI status"),
	}, p.getPath("/api/v1/ai/status", nil))
	add(true, true, false, &mcpsdk.Tool{
		Name: "list_ai_audit", Description: "List the AI assistant tool-call audit log (user, tool, redacted arguments, result, time). Administrator only. Optional limit, offset, username, and tool.",
		Annotations: roAnn("List AI audit log"),
	}, p.getPath("/api/v1/ai/agent/audit", []string{"limit", "offset", "username", "tool"}))
	add(true, false, false, &mcpsdk.Tool{
		Name: "parse_passive_targets", Description: "Parse target text into the same structure the Passive mapping page uses.",
		Annotations: roAnn("Parse passive targets"),
	}, p.postPath("/api/v1/passive/parse-targets"))

	// MCP tokens: every role may manage their own, including read-only.
	add(true, false, false, &mcpsdk.Tool{
		Name: "list_mcp_tokens", Description: "List the current user's MCP / personal access tokens (prefix, name, expiry). Raw token values are never listed.",
		Annotations: roAnn("List MCP tokens"),
	}, p.getPath("/api/v1/mcp/tokens", nil))
	// create/revoke registered even for read-only (write=false, readOnly=false special-cased)
	out = append(out, ToolEntry{Tool: &mcpsdk.Tool{
		Name: "create_mcp_token", Description: "Create a personal MCP token for the current user. The raw token is returned only in this result and cannot be retrieved later. Optional name and expires_in_days.",
		Annotations: wrAnn("Create MCP token", false),
	}, Handler: p.createMCPToken})
	out = append(out, ToolEntry{Tool: &mcpsdk.Tool{
		Name: "revoke_mcp_token", Description: "Revoke one of the current user's MCP tokens. Requires id.",
		Annotations: wrAnn("Revoke MCP token", true),
	}, Handler: p.deleteID("/api/v1/mcp/tokens")})
	return out
}

func (p *Platform) whoami(ctx context.Context, _ *mcpsdk.CallToolRequest, _ map[string]any) (*mcpsdk.CallToolResult, any, error) {
	u := auth.UserFromContext(ctx)
	if u == nil {
		return errResult("Not signed in"), nil, nil
	}
	return nil, auth.SessionView(u), nil
}

func (p *Platform) getSettings(ctx context.Context, _ *mcpsdk.CallToolRequest, _ map[string]any) (*mcpsdk.CallToolResult, any, error) {
	code, raw, _, err := p.callAPI(ctx, httpMethodGet, "/api/v1/settings", nil)
	if err != nil {
		return errResult(err.Error()), nil, nil
	}
	if code >= 400 {
		msg := httpErrorMessage(raw, code)
		return errResult(msg), map[string]any{"status": code, "error": msg}, nil
	}
	var m map[string]string
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, decodeAndSanitize(raw, false), nil
	}
	return nil, SanitizeSettings(m), nil
}

func (p *Platform) updateSettings(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	res, out, err := p.toolFromAPI(ctx, httpMethodPut, "/api/v1/settings", in, false)
	if err != nil || (res != nil && res.IsError) {
		return res, out, err
	}
	if m, ok := asStringMap(out); ok {
		return nil, SanitizeSettings(m), nil
	}
	return nil, out, nil
}

func asStringMap(v any) (map[string]string, bool) {
	m, ok := v.(map[string]any)
	if !ok {
		return nil, false
	}
	out := make(map[string]string, len(m))
	allStr := true
	for k, val := range m {
		s, ok := val.(string)
		if !ok {
			allStr = false
			break
		}
		out[k] = s
	}
	if !allStr {
		return nil, false
	}
	return out, true
}

func (p *Platform) getProject(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	res, out, err := p.toolFromAPI(ctx, httpMethodGet, "/api/v1/projects", nil, false)
	if err != nil || (res != nil && res.IsError) {
		return res, out, err
	}
	m, _ := out.(map[string]any)
	list, _ := m["list"].([]any)
	for _, item := range list {
		row, _ := item.(map[string]any)
		if uintFrom(row["id"]) == id {
			return nil, row, nil
		}
	}
	return errResult("Project not found or not accessible"), map[string]any{"status": 404, "error": "Project not found or not accessible"}, nil
}

func (p *Platform) searchAssets(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	body := map[string]any{"query": strArg(in, "query"), "page": intArgDefault(in, "page", 1), "size": intArgDefault(in, "size", 20)}
	if last, ok := in["last_id"]; ok {
		body["last_id"] = last
	}
	return p.toolFromAPI(ctx, httpMethodPost, "/api/v1/assets/query", body, false)
}

func (p *Platform) exportAssets(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	q := url.Values{}
	if s := strArg(in, "query"); s != "" {
		q.Set("query", s)
	}
	if s := strArg(in, "format"); s != "" {
		q.Set("format", s)
	}
	path := "/api/v1/assets/export"
	if enc := q.Encode(); enc != "" {
		path += "?" + enc
	}
	return p.toolFromAPI(ctx, httpMethodGet, path, nil, false)
}

func (p *Platform) assetFindings(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	kind := strings.ToLower(strArg(in, "kind"))
	path, ok := map[string]string{
		"vulns":        "/api/v1/assets/%d/vulns",
		"sensitive":    "/api/assets/%d/sensitive-infos",
		"api":          "/api/assets/%d/api-endpoints",
		"js":           "/api/assets/%d/js-endpoints",
		"fingerprints": "/api/assets/%d/fingerprints",
		"directory":    "/api/assets/%d/directory-scans",
		"spider":       "/api/assets/%d/spider-results",
		"cors":         "/api/assets/%d/cors",
		"sourcemap":    "/api/assets/%d/js-source-maps",
		"changes":      "/api/assets/%d/changes",
		"snapshots":    "/api/assets/%d/snapshots",
		"screenshot":   "/api/assets/%d/screenshot",
	}[kind]
	if !ok {
		return errResult("kind must be one of: vulns, sensitive, api, js, fingerprints, directory, spider, cors, sourcemap, changes, snapshots, screenshot"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodGet, fmt.Sprintf(path, id), nil, false)
}

func (p *Platform) listTasks(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return p.toolFromAPI(ctx, httpMethodGet, queryPath("/api/v1/scan-tasks", in, "project_id", "status", "limit", "offset"), nil, false)
}

func (p *Platform) createTask(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	if in["targets"] == nil {
		return errResult("targets is required"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodPost, "/api/v1/scan-tasks", in, false)
}

func (p *Platform) controlTask(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	action := strings.ToLower(strArg(in, "action"))
	suffix, ok := map[string]string{"pause": "pause", "resume": "resume", "cancel": "cancel", "retry": "retry"}[action]
	if !ok {
		return errResult("action must be pause, resume, cancel, or retry"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodPost, fmt.Sprintf("/api/v1/scan-tasks/%d/%s", id, suffix), nil, false)
}

func (p *Platform) enableSchedule(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	body := map[string]any{"enabled": true}
	if v, ok := in["enabled"]; ok {
		body["enabled"] = v
	}
	return p.toolFromAPI(ctx, httpMethodPost, fmt.Sprintf("/api/v1/schedules/%d/enable", id), body, false)
}

func (p *Platform) createMCPToken(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return p.toolFromAPI(ctx, httpMethodPost, "/api/v1/mcp/tokens", in, true)
}

func (p *Platform) getPath(path string, keys []string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
		return p.toolFromAPI(ctx, httpMethodGet, queryPath(path, in, keys...), nil, false)
	}
}

func (p *Platform) postPath(path string, required ...string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
		for _, k := range required {
			if missing(in, k) {
				return errResult(k + " is required"), nil, nil
			}
		}
		return p.toolFromAPI(ctx, httpMethodPost, path, in, false)
	}
}

func (p *Platform) getID(prefix string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return p.getNamedID(prefix+"/%d", "id")
}

func (p *Platform) putID(prefix string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return p.putNamedID(prefix+"/%d", "id")
}

func (p *Platform) patchID(prefix string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
		id, ok := uintArg(in, "id")
		if !ok {
			return errResult("id is required"), nil, nil
		}
		body := withoutKeys(in, "id")
		return p.toolFromAPI(ctx, httpMethodPatch, fmt.Sprintf("%s/%d", prefix, id), body, false)
	}
}

func (p *Platform) deleteID(prefix string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return p.deleteNamedID(prefix+"/%d", "id")
}

func (p *Platform) getNamedID(format, key string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
		id, ok := uintArg(in, key)
		if !ok {
			return errResult(key + " is required"), nil, nil
		}
		return p.toolFromAPI(ctx, httpMethodGet, fmt.Sprintf(format, id), nil, false)
	}
}

func (p *Platform) putNamedID(format, key string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
		id, ok := uintArg(in, key)
		if !ok {
			return errResult(key + " is required"), nil, nil
		}
		return p.toolFromAPI(ctx, httpMethodPut, fmt.Sprintf(format, id), withoutKeys(in, key), false)
	}
}

func (p *Platform) postNamedID(format, key string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
		id, ok := uintArg(in, key)
		if !ok {
			return errResult(key + " is required"), nil, nil
		}
		return p.toolFromAPI(ctx, httpMethodPost, fmt.Sprintf(format, id), withoutKeys(in, key), false)
	}
}

func (p *Platform) deleteNamedID(format, key string) func(context.Context, *mcpsdk.CallToolRequest, map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return func(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
		id, ok := uintArg(in, key)
		if !ok {
			return errResult(key + " is required"), nil, nil
		}
		return p.toolFromAPI(ctx, httpMethodDelete, fmt.Sprintf(format, id), nil, false)
	}
}

const (
	httpMethodGet    = "GET"
	httpMethodPost   = "POST"
	httpMethodPut    = "PUT"
	httpMethodPatch  = "PATCH"
	httpMethodDelete = "DELETE"
)

func uintArg(in map[string]any, key string) (uint, bool) {
	if in == nil {
		return 0, false
	}
	v, ok := in[key]
	if !ok || v == nil {
		return 0, false
	}
	n := uintFrom(v)
	return n, n > 0
}

func uintFrom(v any) uint {
	switch t := v.(type) {
	case uint:
		return t
	case int:
		if t > 0 {
			return uint(t)
		}
	case int64:
		if t > 0 {
			return uint(t)
		}
	case float64:
		if t > 0 {
			return uint(t)
		}
	case json.Number:
		n, _ := t.Int64()
		if n > 0 {
			return uint(n)
		}
	case string:
		n, err := strconv.ParseUint(strings.TrimSpace(t), 10, 64)
		if err == nil && n > 0 {
			return uint(n)
		}
	}
	return 0
}

func strArg(in map[string]any, key string) string {
	if in == nil {
		return ""
	}
	v, ok := in[key]
	if !ok || v == nil {
		return ""
	}
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

func intArgDefault(in map[string]any, key string, def int) int {
	if in == nil {
		return def
	}
	v, ok := in[key]
	if !ok || v == nil {
		return def
	}
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		n, err := strconv.Atoi(t)
		if err == nil {
			return n
		}
	}
	return def
}

func missing(in map[string]any, key string) bool {
	if in == nil {
		return true
	}
	v, ok := in[key]
	if !ok || v == nil {
		return true
	}
	if s, ok := v.(string); ok && strings.TrimSpace(s) == "" {
		return true
	}
	return false
}

func withoutKeys(in map[string]any, keys ...string) map[string]any {
	out := map[string]any{}
	skip := map[string]bool{}
	for _, k := range keys {
		skip[k] = true
	}
	for k, v := range in {
		if !skip[k] {
			out[k] = v
		}
	}
	return out
}

func queryPath(path string, in map[string]any, keys ...string) string {
	if in == nil || len(keys) == 0 {
		return path
	}
	q := url.Values{}
	for _, k := range keys {
		if v, ok := in[k]; ok && v != nil {
			s := strings.TrimSpace(fmt.Sprint(v))
			if s != "" && s != "<nil>" {
				q.Set(k, s)
			}
		}
	}
	if enc := q.Encode(); enc != "" {
		return path + "?" + enc
	}
	return path
}

func (p *Platform) batchTasks(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	if missing(in, "action") || in["ids"] == nil {
		return errResult("action and ids are required"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodPost, "/api/v1/scan-tasks/batch", in, false)
}

func (p *Platform) createNode(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	if missing(in, "name") {
		return errResult("name is required"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodPost, "/api/v1/nodes", in, true)
}

func (p *Platform) deleteNode(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	path := fmt.Sprintf("/api/v1/nodes/%d", id)
	if truthy(in["force"]) {
		path += "?force=1"
	}
	return p.toolFromAPI(ctx, httpMethodDelete, path, nil, false)
}

func (p *Platform) batchNodes(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	if in["ids"] == nil {
		return errResult("ids is required"), nil, nil
	}
	body := map[string]any{"action": "delete", "ids": in["ids"]}
	if _, ok := in["action"]; ok && strArg(in, "action") != "" {
		body["action"] = strArg(in, "action")
	}
	if v, ok := in["force"]; ok {
		body["force"] = v
	}
	return p.toolFromAPI(ctx, httpMethodPost, "/api/v1/nodes/batch", body, false)
}

func (p *Platform) revokeNode(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodPost, fmt.Sprintf("/api/v1/nodes/%d/revoke", id), nil, true)
}

func (p *Platform) enableNode(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodPost, fmt.Sprintf("/api/v1/nodes/%d/enable", id), nil, true)
}

func (p *Platform) disableNode(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodPost, fmt.Sprintf("/api/v1/nodes/%d/disable", id), nil, true)
}

func (p *Platform) postAutoscalePolicy(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	return p.toolFromAPI(ctx, httpMethodPut, "/api/v1/autoscale/policy", in, false)
}

func (p *Platform) getDashboard(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	view := strings.ToLower(strArg(in, "view"))
	path := map[string]string{
		"":           "/api/v1/dashboard/overview",
		"overview":   "/api/v1/dashboard/overview",
		"trends":     "/api/v1/dashboard/trends",
		"geographic": "/api/v1/dashboard/geographic",
		"security":   "/api/v1/dashboard/security",
		"realtime":   "/api/v1/dashboard/realtime",
	}[view]
	if path == "" {
		return errResult("view must be overview, trends, geographic, security, or realtime"), nil, nil
	}
	return p.toolFromAPI(ctx, httpMethodGet, path, nil, false)
}

func (p *Platform) exportProject(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	kind := strings.ToLower(strArg(in, "kind"))
	suffix := "/export"
	if kind == "report" || strArg(in, "format") == "pdf" || strArg(in, "format") == "xlsx" || strArg(in, "format") == "excel" {
		if kind == "report" {
			suffix = "/report"
		}
	}
	if kind == "report" {
		suffix = "/report"
	}
	path := fmt.Sprintf("/api/v1/projects/%d%s", id, suffix)
	path = queryPath(path, in, "format", "lang")
	return p.toolFromAPI(ctx, httpMethodGet, path, nil, false)
}

func (p *Platform) exportTask(ctx context.Context, _ *mcpsdk.CallToolRequest, in map[string]any) (*mcpsdk.CallToolResult, any, error) {
	id, ok := uintArg(in, "id")
	if !ok {
		return errResult("id is required"), nil, nil
	}
	kind := strings.ToLower(strArg(in, "kind"))
	suffix := "/export"
	if kind == "report" {
		suffix = "/report"
	}
	path := queryPath(fmt.Sprintf("/api/v1/scan-tasks/%d%s", id, suffix), in, "format", "lang")
	return p.toolFromAPI(ctx, httpMethodGet, path, nil, false)
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		s := strings.ToLower(strings.TrimSpace(t))
		return s == "1" || s == "true" || s == "yes"
	case float64:
		return t != 0
	case int:
		return t != 0
	default:
		return false
	}
}
