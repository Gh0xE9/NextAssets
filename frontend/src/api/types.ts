export interface Project {
  id: number;
  name: string;
  description?: string;
  token_usage?: number;
}

export interface Task {
  id: number;
  name: string;
  task_type: string;
  enabled: boolean;
  enable_nuclei?: boolean;
  enable_ssrf?: boolean;
  enable_xss?: boolean;
  enable_port_scan?: boolean;
  enable_weak_password?: boolean;
  weak_password_services?: string[];
  project_id?: number;
  asset_count?: number;
  run_count?: number;
  token_usage?: number;
  task_priority?: number;
}

export interface Asset {
  id: number;
  task_id?: number;
  unique_key: string;
  ip?: string;
  port?: number;
  protocol?: string;
  api_endpoints: APIEndpoint[];
  domain?: string;
  title?: string;
  tags?: Record<string, unknown>;
  source_list?: string[];
  last_seen_at?: string;
  task_name?: string;
  first_seen_at?: string;
  screenshot_path?: string;
  note?: string;
  api_endpoint_count?: number;
  sensitive_info_count?: number;
  directory_scan_count?: number;
  fingerprint_count?: number;
  enable_directory_scan?: boolean;
  last_scan_status?: string;
  last_scan_error?: string;
  last_scanned_at?: string;
  token_usage?: number;
}

export interface AssetsResponse {
  total: number;
  page: number;
  page_size: number;
  assets: Asset[];
}

export interface AssetOverviewResponse {
  vulnerability: {
    total: number;
    critical: number;
    high: number;
    medium: number;
    low: number;
  };
}

export interface ScanAgent {
  id: number;
  name: string;
  ip_address?: string;
  description?: string;
  last_heartbeat: string;
  status: string;
  capabilities?: string;
  version?: string;
  enabled: boolean;
  max_concurrency: number;
  created_at: string;
  updated_at: string;
}

export interface FingerprintRule {
  id: number;
  template_id?: string;
  name: string;
  author?: string;
  tags?: string;
  severity?: string;
  product?: string;
  vendor?: string;
  template_type: string;
  enabled: boolean;
  raw_template?: string;
  rule_json?: string;
  checksum?: string;
  created_at?: string;
  updated_at?: string;
}


export interface SnapshotComponent {
  product_name_cn: string;
  product_name_en: string;
  product_type: string[];
  product_vendor: string;
  product_catalog: string[];
  product_level: string;
  version?: string;
  id: string;
}

export interface SnapshotService {
  name: string;
  version: string;
  response: string; // 包含 Banner 和 JARM
  server: string;
  status_code: number;
  cert?: string;    // 原始证书字符串
  http?: {
    body: string;
    response_headers: string;
    status_code: number;
    server: string;
    title: string;
    host: string;
    path: string;
  };
}

export interface SnapshotLocation {
  asname: string;
  city_cn: string;
  city_en: string;
  country_cn: string;
  country_code: string;
  country_en: string;
  isp: string;
  province_cn: string;
  province_en: string;
  scene_cn: string; // 如：数据中心
  scene_en: string;
  gps: [number, number];
  radius: number;
}

export interface ChangeLog {
  id: number;
  asset_id: number;
  change_type: string;
  diff?: Record<string, { old: unknown; new: unknown }>;
  created_at: string;
}


export interface APIEndpoint {
  id: number;
  asset_id: number;
  url: string;
  method: string;
  status_code?: number;
  response_length?: number;
  title?: string;
  updated_at: string;
  response_preview?: string;
  created_at: string;
  asset: AssetSummary;
}

export interface SensitiveInfo {
  id: number;
  asset_id: number;
  info_type: string;
  field_name?: string;
  value?: string;
  file_path?: string;
  line_number?: number;
  created_at: string;
}

export interface DirectoryScan {
  id: number;
  asset_id: number;
  url: string;
  title?: string;
  length?: number; // 兼容旧字段
  status?: number; // 兼容旧字段
  status_code?: number; // 后端返回status_code
  response_length?: number; // 后端返回response_length
  response_preview?: string; // 兼容旧字段
  response?: string; // 后端返回response
  created_at: string;
}

export interface JSEndpoint {
  id: number;
  asset_id: number;
  url: string;
  method: string;
  source?: string;
  line_number?: number;
  context?: string;
  parameters?: Record<string, any>;
  headers?: Record<string, any>;
  created_at: string;
}

export interface JSIntelItem {
  id: number;
  url: string;
  method: string;
  source?: string;
  line_number?: number;
  parameters?: string[];
  header_keys?: string[];
  auth_indicators?: string[];
  risk_tags?: string[];
  review_disposition: string;
  context?: string;
}

export interface JSIntelSummary {
  total_endpoints: number;
  with_parameters: number;
  review_required: number;
  auth_related: number;
  high_risk_surface: number;
  parameter_histogram: Record<string, number>;
  items: JSIntelItem[];
}

export interface Fingerprint {
  id: number;
  asset_id: number;
  name: string;
  product?: string;
  vendor?: string;
  severity?: string;
  created_at: string;
}

export interface SpiderResult {
  id: number;
  asset_id: number;
  url: string;
  status_code: number;
  response_length: number;
  title?: string;
  content_type?: string;
  created_at: string;
}

export interface CORSResult {
  id: number;
  asset_id: number;
  url: string;
  origin: string;
  access_control_allow_origin: string;
  access_control_allow_methods: string;
  access_control_allow_headers: string;
  access_control_allow_credentials: string;
  is_vulnerable: boolean;
  vulnerability_reason?: string;
  created_at: string;
}

export interface JSSourceMap {
  id: number;
  asset_id: number;
  url: string;
  source_js_url?: string;
  response_length?: number;
  title?: string;
  response_preview?: string;
  created_at: string;
}

export interface SnapshotData {
  ip?: string;
  port?: number;
  domain?: string;
  time?: string;
  status_code?: number;
  title?: string;
  url?: string;
  asn?: number;
  transport?: string;
  is_ipv6?: boolean;
  org?: string;
  location?: SnapshotLocation;
  components?: SnapshotComponent[];
  service?: SnapshotService;
  content_hash?: string;
  content_length?: number;
  content_preview?: string;
  headers?: Record<string, string> | string;
  status?: string;
  error?: string | null;
  raw?: any; 
  [key: string]: any;
}

export interface AssetSnapshot {
  id: number;
  asset_id: number;
  data: SnapshotData;
  created_at: string;
  updated_at: string;
  raw?: string;
}

export interface ApiBalance {
  platform: string;
  provider?: string;
  model?: string;
  balance: string | number | null;
  unit: string;
  error?: string;
  prompt_tokens?: number;
  completion_tokens?: number;
  total_tokens?: number;
}

export interface AssetSummary {
  id: number;
  task_name?: string | null;
  ip?: string | null;
  domain?: string | null;
  url?: string | null;
  title?: string | null;
  unique_key: string;
  first_seen_at?: string | null;
  last_seen_at?: string | null;
}

export interface TaskUpdateSummary {
  task_id: number;
  task_name: string;
  query_type: string;
  updated_count: number;
}

export interface DashboardOverview {
  generated_at: string;
  today_new_assets: AssetSummary[];
  yesterday_new_assets: AssetSummary[];
  updated_today_assets: AssetSummary[];
  stale_assets: AssetSummary[];
  asset_task_assets: AssetSummary[];
  tasks_with_updates: TaskUpdateSummary[];
  tasks_without_updates: TaskUpdateSummary[];
  total_projects: number;
  total_tasks: number;
  total_assets: number;
  total_fingerprints?: number;
  total_redteam_commands?: number;
  project_stats: {
    project_id: number;
    project_name: string;
    task_count: number;
    asset_count: number;
    token_usage?: number;
  }[];
  top_tasks: {
    task_id: number;
    task_name: string;
    project_name: string;
    asset_count: number;
    token_usage?: number;
  }[];
  this_week_new_assets: AssetSummary[];
  this_week_updated_assets: AssetSummary[];
}

export interface FingerprintListResponse {
  total: number;
  page: number;
  page_size: number;
  items: FingerprintRule[];
}

export interface TaskListItem {
  id: number;
  name: string;
  task_type?: string;
  query_type: string;
  query_value: string;
  enabled: boolean;
  interval_minutes: number;
  last_run_at?: string;
  pages: number;
  scan_ports?: string[];
  enable_directory_scan?: boolean;
  enable_api_endpoint?: boolean;
  enable_js_endpoint?: boolean;
  enable_sensitive_info?: boolean;
  enable_spider?: boolean;
  enable_recursive?: boolean;
  enable_nuclei?: boolean;
  enable_ssrf?: boolean;
  enable_xss?: boolean;
  enable_port_scan?: boolean;
  enable_weak_password?: boolean;
  weak_password_services?: string[];
  max_concurrency?: number;
  task_priority?: number;
  proxy?: string;
  cookies?: string;
  headers?: Record<string, string>;
  scanner_agent_id?: number | null;
  scanner_agent?: { id: number; name: string } | null;
}

export interface AssetGroup {
  task_name: string;
  count: number;
  last_seen_at?: string;
}

export interface NextRuns {
  next_runs: Record<string, string | null>;
}

export interface LatestLogEntry {
  task_id: number;
  action: string;
  message: string;
  created_at?: string | null;
}

export interface SchedulerStatus {
  scheduler_running: boolean;
  tasks: Array<{
    task_id: number;
    task_name: string;
    enabled: boolean;
    is_scheduled: boolean;
    next_run_time: string | null;
    interval_minutes: number;
    last_run_at: string | null;
    run_count?: number;
  }>;
  error?: string;
}

export interface AssetAIAnalysisRun {
  id: number;
  asset_id: number;
  project_id?: number;
  task_id?: number;
  session_id: string;
  goal: string;
  status: "pending" | "running" | "completed" | "failed" | "canceled" | string;
  depth: string;
  max_rounds: number;
  current_round: number;
  risk_level?: string;
  summary?: string;
  conclusion?: string;
  input_context?: Record<string, any>;
  final_report?: Record<string, any>;
  started_at?: string;
  completed_at?: string;
  created_at: string;
  updated_at: string;
}

export interface AssetAIAnalysisStep {
  id: number;
  run_id: number;
  asset_id: number;
  session_id: string;
  round: number;
  phase: string;
  role: string;
  status: string;
  thought?: string;
  action?: string;
  tool_name?: string;
  tool_input?: Record<string, any>;
  tool_output?: Record<string, any>;
  error_message?: string;
  created_at: string;
  updated_at: string;
}

export interface AssetAIFinding {
  id: number;
  run_id: number;
  asset_id: number;
  title: string;
  category: string;
  severity: string;
  confidence: number;
  description: string;
  evidence?: Record<string, any>;
  impact?: string;
  remediation?: string;
  source_tools?: string[];
  status: string;
  created_at: string;
  updated_at: string;
}

export interface AssetAIGraphNode {
  id: string;
  type: string;
  title: string;
  summary: string;
  status: string;
  severity?: string;
  confidence?: number;
  source?: string;
  reference_id?: number;
}

export interface AssetAIGraphEdge {
  source: string;
  target: string;
  label?: string;
}

export interface AssetAILogEntry {
  time: string;
  phase: string;
  status: string;
  message: string;
  action?: string;
  tool?: string;
  input?: Record<string, any>;
  output?: Record<string, any>;
}

export interface AssetAIAnalysisDetail {
  run: AssetAIAnalysisRun;
  asset: Asset;
  steps: AssetAIAnalysisStep[];
  findings: AssetAIFinding[];
  graph: { nodes: AssetAIGraphNode[]; edges: AssetAIGraphEdge[] };
  hints: string[];
  logs: AssetAILogEntry[];
}

export interface ProjectSummary {
  id: number;
  name: string;
  description?: string;
  task_count?: number;
  asset_count?: number;
  created_at: string;
  updated_at: string;
}

export interface ProjectDetailResponse {
  project: ProjectSummary;
  asset_count: number;
}

export interface ProjectTask {
  id: number;
  project_id?: number;
  task_type: string;
  name: string;
  query_type: string;
  query_value: string;
  enabled: boolean;
  interval_minutes: number;
  last_run_at?: string;
  pages: number;
  scanner_agent_id?: number | null;
  scanner_agent?: { id: number; name: string } | null;
  asset_count?: number;
  run_count?: number;
  task_priority?: number;
}

export interface TaskGraphNode {
  id: string;
  type: "task" | "site" | "host" | "ip";
  label: string;
  task_id?: number;
  asset_id?: number;
  project_id?: number;
  alive?: boolean;
}

export interface TaskGraphEdge {
  source: string;
  target: string;
  label?: string;
}

export interface ProjectTaskGraph {
  project_id: number;
  nodes: TaskGraphNode[];
  edges: TaskGraphEdge[];
}

export interface CompetitionChallenge {
  id: number;
  project_id: number;
  code: string;
  title: string;
  difficulty?: string;
  category?: string;
  current_level?: number;
  flag_count?: number;
  flag_got_count?: number;
  total_score?: number;
  total_got_score?: number;
  status?: string;
  entrypoint?: string;
  hint_viewed: boolean;
  last_hint?: string;
  last_started_at?: string;
  last_stopped_at?: string;
  last_synced_at?: string;
  created_at?: string;
  updated_at?: string;
}
