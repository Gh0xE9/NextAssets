import { api } from "./client";

export type Role = "admin" | "readonly" | "project";

export interface PublicUser {
  id: number;
  username: string;
  display_name?: string;
  role: Role;
  enabled: boolean;
  must_change_password?: boolean;
  project_ids: number[];
  last_login_at?: string | null;
  created_at?: string;
}

export const listUsers = () => api.get<{ items: PublicUser[]; total: number }>("/api/v1/users");
export const createUser = (data: {
  username: string;
  password: string;
  display_name?: string;
  role: Role;
  enabled?: boolean;
  project_ids?: number[];
}) => api.post<PublicUser>("/api/v1/users", data);
export const updateUser = (id: number, data: Partial<{
  display_name: string;
  role: Role;
  enabled: boolean;
  password: string;
  project_ids: number[];
}>) => api.put<PublicUser>(`/api/v1/users/${id}`, data);
export const deleteUser = (id: number) => api.delete(`/api/v1/users/${id}`);

export interface ScanTemplate {
  id: number;
  key?: string;
  name: string;
  description?: string;
  builtin: boolean;
  owner_user_id?: number | null;
  engine: string;
  engines?: string[];
  ports: string;
  threads: number;
  timeout_sec: number;
  screenshot: boolean;
  dir_scan: boolean;
  crawl: boolean;
  brute: boolean;
  poc?: boolean;
  slice: boolean;
  tags?: string;
  fscan_opts?: string;
  node_policy: string;
  node_id?: number | null;
}

export type ScanTemplateInput = Omit<Partial<ScanTemplate>, "tags" | "fscan_opts"> & {
  tags?: string[];
  fscan_opts?: Record<string, string>;
};

export const listTemplates = () => api.get<{ items: ScanTemplate[]; total: number }>("/api/v1/templates");
export const createTemplate = (data: ScanTemplateInput & { name: string }) =>
  api.post<ScanTemplate>("/api/v1/templates", data);
export const updateTemplate = (id: number, data: ScanTemplateInput) =>
  api.put<ScanTemplate>(`/api/v1/templates/${id}`, data);
export const deleteTemplate = (id: number) => api.delete(`/api/v1/templates/${id}`);

export interface ScanSchedule {
  id: number;
  name: string;
  enabled: boolean;
  kind: "interval" | "cron" | string;
  interval_min: number;
  cron_expr?: string;
  timezone: string;
  template_id?: number | null;
  project_id?: number | null;
  targets: string;
  engine?: string;
  engines?: string[];
  params?: string;
  node_id?: number | null;
  slice?: boolean;
  last_run_at?: string | null;
  next_run_at?: string | null;
  last_status?: string;
  last_error?: string;
  last_task_id?: number | null;
  created_at?: string;
}

export interface ScheduleRun {
  id: number;
  schedule_id: number;
  task_id?: number | null;
  status: string;
  error?: string;
  started_at: string;
  finished_at?: string | null;
}

export const listSchedules = () => api.get<{ items: ScanSchedule[]; total: number }>("/api/v1/schedules");
export const createSchedule = (data: Record<string, unknown>) => api.post<ScanSchedule>("/api/v1/schedules", data);
export const updateSchedule = (id: number, data: Record<string, unknown>) => api.put<ScanSchedule>(`/api/v1/schedules/${id}`, data);
export const deleteSchedule = (id: number) => api.delete(`/api/v1/schedules/${id}`);
export const enableSchedule = (id: number, enabled: boolean) =>
  api.post<ScanSchedule>(`/api/v1/schedules/${id}/enable`, { enabled });
export const runScheduleNow = (id: number) =>
  api.post<{ task: { id: number }; run: ScheduleRun }>(`/api/v1/schedules/${id}/run`);
export const listScheduleRuns = (id: number) =>
  api.get<{ items: ScheduleRun[]; total: number }>(`/api/v1/schedules/${id}/runs`);

export interface DiffSnapshot {
  asset_id: number;
  ip: string;
  domain: string;
  port: number;
  service: string;
  title: string;
  key: string;
}

export interface DiffChange {
  key: string;
  asset_id: number;
  ip: string;
  domain: string;
  port: number;
  from: DiffSnapshot;
  to: DiffSnapshot;
  fields: string[];
}

export interface DiffResult {
  from_task: { id: number; name: string; asset_count: number; finished_at?: string; created_at?: string };
  to_task: { id: number; name: string; asset_count: number; finished_at?: string; created_at?: string };
  added: DiffSnapshot[];
  removed: DiffSnapshot[];
  changed: DiffChange[];
  unchanged: number;
  summary: { added: number; removed: number; changed: number; unchanged: number };
}

export const suggestDiff = (projectId?: number) =>
  api.get<{ from_task: number; to_task: number; items: Array<{ id: number; name: string; finished_at?: string; project_id?: number; status: string }> }>(
    "/api/v1/diffs/suggest",
    { params: projectId ? { project_id: projectId } : undefined },
  );
export const compareDiff = (fromTask: number, toTask: number) =>
  api.get<DiffResult>("/api/v1/diffs", { params: { from_task: fromTask, to_task: toTask } });

export interface WatchFinding {
  id: number;
  kind: "cert" | "port" | string;
  asset_id: number;
  port: number;
  fingerprint?: string;
  window_days: number;
  days_left: number;
  severity: string;
  detail: string;
  open: boolean;
  ip?: string;
  domain?: string;
  last_alerted_at?: string | null;
  updated_at?: string;
}

export const getWatchStatus = () =>
  api.get<{
    enabled: boolean;
    interval_min: number;
    cert_windows: number[];
    critical_ports: number[];
    alert_cooldown_hours: number;
    open: number;
    certs: number;
    critical_ports_open: number;
  }>("/api/v1/watch");
export const listWatchFindings = (kind?: string, open = true) =>
  api.get<{ items: WatchFinding[]; total: number }>("/api/v1/watch/findings", {
    params: { kind: kind || undefined, open: open ? "1" : "0" },
  });
export const runWatchNow = () => api.post("/api/v1/watch/run");

export const listAssetVulns = (assetId: number | string) =>
  api.get<{ list: Array<{ id: number; name: string; description: string; risk: string; status: number }>; total: number }>(
    `/api/v1/assets/${assetId}/vulns`,
  );

export async function downloadExport(path: string, body?: Record<string, unknown>, fallback = "export.csv") {
  try {
    const res = await api.request<Blob>({
      url: path,
      method: body ? "POST" : "GET",
      data: body,
      responseType: "blob",
      headers: { "X-Silent": "1" },
    });
    const disp = String(res.headers["content-disposition"] || "");
    const m = /filename="?([^";]+)"?/.exec(disp);
    const name = m?.[1] || fallback;
    const url = URL.createObjectURL(res.data);
    const a = document.createElement("a");
    a.href = url;
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(() => URL.revokeObjectURL(url), 10000);
    return name;
  } catch (err) {
    const data = (err as { response?: { data?: Blob } })?.response?.data;
    if (data instanceof Blob) {
      try {
        const parsed = JSON.parse(await data.text()) as { error?: string; message?: string };
        if (parsed.error || parsed.message) {
          throw new Error(parsed.error || parsed.message);
        }
      } catch (inner) {
        if (inner instanceof Error && inner.message && !(inner instanceof SyntaxError)) {
          throw inner;
        }
      }
    }
    throw err;
  }
}

export function exportAssets(opts: { query?: string; ids?: number[]; format: "csv" | "json"; task_id?: number }) {
  return downloadExport("/api/v1/assets/export", opts, `assets.${opts.format}`);
}

export function exportTask(taskId: number | string, format: "csv" | "json" | "xlsx" | "pdf") {
  return downloadExport(`/api/v1/scan-tasks/${taskId}/export?format=${format}`, undefined, `task-${taskId}.${format}`);
}

export function exportProject(projectId: number | string, format: "csv" | "json" | "xlsx" | "pdf") {
  return downloadExport(`/api/v1/projects/${projectId}/export?format=${format}`, undefined, `project-${projectId}.${format}`);
}

export interface MCPToken {
  id: number;
  user_id: number;
  name: string;
  token_prefix: string;
  expires_at?: string | null;
  last_used_at?: string | null;
  revoked: boolean;
  created_at: string;
}

export interface CreatedMCPToken extends MCPToken {
  token: string;
}

export const listMCPTokens = () =>
  api.get<{ items: MCPToken[]; total: number }>("/api/v1/mcp/tokens");
export const createMCPToken = (data: { name?: string; expires_in_days?: number }) =>
  api.post<CreatedMCPToken>("/api/v1/mcp/tokens", data);
export const revokeMCPToken = (id: number) => api.delete(`/api/v1/mcp/tokens/${id}`);
