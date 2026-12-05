import { api } from "./client";

import { $t } from "../i18n";

export interface ScanNode {
  id: number | string;
  name: string;
  token?: string;
  status?: "online" | "offline" | string;
  region?: string;
  version?: string;
  ip?: string;
  active_tasks?: number;
  last_heartbeat?: string | null;
  created_at?: string | null;
  hostname?: string;
  max_tasks?: number;
  engines?: string;
  remark?: string;
  total_tasks?: number;
  completed_tasks?: number;
  failed_tasks?: number;
  instance_id?: string;
  cloud_account_id?: number;
  cloud_provider?: string;
  archived_at?: string | null;
  enabled?: boolean;
  disabled_at?: string | null;
}

export interface NodeConnectInfo {
  id: number;
  name: string;
  region?: string;
  token: string;
  nats_url?: string;
  nats_token?: string;
  nats_auth?: "node" | "token";
  nats_user?: string;
  scanner_image?: string;
}

export interface DistScanTask {
  id: number | string;
  name?: string;
  project_id?: number | string | null;
  project_name?: string | null;
  status?: "pending" | "dispatched" | "running" | "paused" | "interrupted" | "retry_wait" | "completed" | "failed" | "cancelled" | string;
  progress?: number;
  attempt?: number;
  done_targets?: number;
  retry_count?: number;
  next_retry_at?: string | null;
  node_id?: number | string | null;
  node_name?: string | null;
  targets?: string[];
  
  params?: string | Record<string, unknown> | null;
  result_summary?: Record<string, unknown> | null;
  created_at?: string | null;
  started_at?: string | null;
  finished_at?: string | null;
  error?: string | null;
  ports?: string | number;
  threads?: number;
  brute?: boolean;
  poc?: boolean;
  screenshot?: boolean;
  dir_scan?: boolean;
  crawl?: boolean;
  timeout_sec?: number;
  tags?: string[];
  engine?: string;
  fscan_opts?: Record<string, string> | null;
  logs?: DistTaskLog[];
}

export interface DistTaskLog {
  time?: string | null;
  level?: string;
  message?: string;
}

export interface CloudInstance {
  instance_id?: string;
  id?: string;
  instance_name?: string;
  instance_type?: string;
  instance_state?: string;
  private_ip?: string;
  public_ip?: string;
  region?: string;
  created_time?: string;
  account_id?: number;
  account_name?: string;
  provider?: "tencent" | "aws" | string;
}

export interface CloudAccountError {
  account_id?: number;
  account_name?: string;
  provider?: string;
  error?: string;
}

export interface CloudInstanceList {
  total: number;
  items: CloudInstance[];
  errors?: CloudAccountError[];
  configured?: boolean;
  message?: string;
}

export interface CloudAccount {
  id: number;
  provider: "tencent" | "aws" | string;
  name: string;
  secret_id?: string;
  has_secret_key?: boolean;
  configured?: boolean;
  region?: string;
  regions?: string;
  instance_type?: string;
  image_id?: string;
  vpc_id?: string;
  subnet_id?: string;
  security_group_id?: string;
  endpoint?: string;
  remark?: string;
}

export interface CloudAccountInput {
  provider: "tencent" | "aws" | string;
  name: string;
  secret_id?: string;
  secret_key?: string;
  clear_secret_id?: boolean;
  clear_secret_key?: boolean;
  region?: string;
  regions?: string;
  instance_type?: string;
  image_id?: string;
  vpc_id?: string;
  subnet_id?: string;
  security_group_id?: string;
  endpoint?: string;
  remark?: string;
}

export interface CreateNodeParams {
  name: string;
  region?: string;
  remark?: string;
}

export interface DistProject {
  id: number | string;
  name: string;
  description?: string | null;
  task_count?: number;
}

export interface CreateScanTaskParams {
  name?: string;
  slice?: boolean;
  project_id?: number | string | null;
  targets: string[];
  ports?: string;
  threads?: number;
  brute?: boolean;
  poc?: boolean;
  screenshot?: boolean;
  dir_scan?: boolean;
  crawl?: boolean;
  tags?: string[];
  timeout_sec?: number;
  node_id?: number | string | null;
  node_ids?: number[];
  engine?: string;
  engines?: string[];
  fscan_opts?: Record<string, string>;
  subdomain_brute?: boolean;
  subdomain_max?: number;
  subdomain_threads?: number;
  subdomain_words?: string[];
}

export interface CloudHostRule {
  account_id?: number;
  account_name?: string;
  provider?: "tencent" | "aws" | string;
  region?: string;
  rule: string;
  cpu?: number;
  memory_gib?: number;
  instance_type?: string;
  family?: string;
  zone?: string;
}

export interface CloudHostRuleList {
  total: number;
  items: CloudHostRule[];
  errors?: CloudAccountError[];
}

export interface ProvisionParams {
  account_ids?: number[];
  host_rule?: string;
  region?: string;
  instance_type?: string;
  count?: number;
  scanner_image?: string;
}

export interface TerminateCloudItem {
  account_id?: number;
  instance_id: string;
  region?: string;
}

export const listProjectsV1 = () =>
  api.get<{ list: DistProject[]; total: number }>("/api/v1/projects");

export const createProjectV1 = (data: { name: string; description?: string }) =>
  api.post<DistProject>("/api/v1/projects", data);

export const updateProjectV1 = (
  id: number | string,
  data: { name?: string; description?: string },
) => api.patch<DistProject>(`/api/v1/projects/${id}`, data);

export const deleteProjectV1 = (id: number | string) =>
  api.delete(`/api/v1/projects/${id}`);

export const listNodes = (opts?: { includeArchived?: boolean }) =>
  api.get<ScanNode[]>("/api/v1/nodes", { params: opts?.includeArchived ? { include_archived: "1" } : undefined });


export const createNode = (data: CreateNodeParams) =>
  api.post<NodeConnectInfo>("/api/v1/nodes", data);

export const updateNode = (id: number | string, data: Partial<CreateNodeParams>) =>
  api.put<ScanNode>(`/api/v1/nodes/${id}`, data);

export const deleteNode = (id: number | string, force = false) =>
  api.delete(`/api/v1/nodes/${id}`, { params: force ? { force: "1" } : undefined });

export const revokeNodeToken = (id: number | string) =>
  api.post<NodeConnectInfo>(`/api/v1/nodes/${id}/revoke`);

export const enableNode = (id: number | string) =>
  api.post<{ ok: boolean; enabled: boolean; usable_nodes: number; warning?: string }>(`/api/v1/nodes/${id}/enable`);

export const disableNode = (id: number | string) =>
  api.post<{ ok: boolean; enabled: boolean; usable_nodes: number; requeued?: number; in_flight?: number; warning?: string }>(`/api/v1/nodes/${id}/disable`);

export const getNodeTasks = (id: number | string) =>
  api.get<DistScanTask[]>(`/api/v1/nodes/${id}/tasks`);

export const listScanTasks = async (params?: { project_id?: number | string | Array<number | string>; limit?: number }): Promise<DistScanTask[]> => {
  const query: Record<string, unknown> = { limit: params?.limit ?? 200 };
  if (params?.project_id != null && params.project_id !== "") {
    query.project_id = Array.isArray(params.project_id) ? params.project_id.join(",") : params.project_id;
  }
  const res = await api.get<{ items?: DistScanTask[]; list?: DistScanTask[] }>("/api/v1/scan-tasks", { params: query });
  const d = res.data;
  if (Array.isArray(d)) return d;
  if (Array.isArray(d?.items)) return d.items;
  if (Array.isArray(d?.list)) return d.list;
  return [];
};

export const getScanTask = async (
  id: number | string
): Promise<{ task: DistScanTask; logs: string[] }> => {
  const res = await api.get<{ task?: DistScanTask; logs?: string[] }>(`/api/v1/scan-tasks/${id}`);
  
  const d: any = res.data;
  if (d && typeof d === "object" && "task" in d) {
    return { task: d.task as DistScanTask, logs: Array.isArray(d.logs) ? d.logs : [] };
  }
  return { task: d as DistScanTask, logs: [] };
};

export const createScanTask = (data: CreateScanTaskParams) =>
  api.post<{ tasks?: DistScanTask[]; count?: number } | DistScanTask>("/api/v1/scan-tasks", data);

export const cancelScanTask = (id: number | string) =>
  api.post(`/api/v1/scan-tasks/${id}/cancel`);
export const pauseScanTask = (id: number | string) =>
  api.post(`/api/v1/scan-tasks/${id}/pause`);
export const resumeScanTask = (id: number | string) =>
  api.post(`/api/v1/scan-tasks/${id}/resume`);
export const retryScanTask = (id: number | string) =>
  api.post(`/api/v1/scan-tasks/${id}/retry`);
export const deleteScanTask = (id: number | string) =>
  api.delete(`/api/v1/scan-tasks/${id}`);

export const batchScanTasks = (data: { action: "cancel" | "pause" | "resume" | "retry" | "delete"; ids: Array<number | string> }) =>
  api.post<{ ok: number; failed: number; errors?: string[] }>("/api/v1/scan-tasks/batch", data);

export const batchDeleteNodes = (ids: Array<number | string>, force = false) =>
  api.post<{ ok: number; failed: number; requeued?: number; forced?: boolean; errors?: string[] }>("/api/v1/nodes/batch", { action: "delete", ids, force });

export const batchDeleteProjects = (ids: Array<number | string>) =>
  api.post<{ ok: number }>("/api/v1/projects/batch", { action: "delete", ids });

export const batchAssets = (data: { action: "delete" | "add_tags"; ids: Array<number | string>; tags?: string[] }) =>
  api.post<{ ok: number }>("/api/v1/assets/batch", data);

export interface ProjectMonitor {
  project_id: number;
  enabled: boolean;
  interval_min: number;
  targets: string[];
  ports: string;
  slice: boolean;
  last_run?: string | null;
  next_run?: string | null;
}
export interface AssetChangeRow {
  id: number;
  project_id?: number | null;
  task_id: number;
  asset_id: number;
  ip: string;
  port: number;
  domain?: string;
  change_type: "new_port" | "offline" | "online" | "title_change" | string;
  old_value?: string;
  new_value?: string;
  created_at: string;
}
export interface ChangeListResp {
  items: AssetChangeRow[];
  total: number;
  page: number;
  page_size: number;
  stats: Record<string, number>;
}
export const getProjectMonitor = (id: number | string) =>
  api.get<ProjectMonitor>(`/api/v1/projects/${id}/monitor`);
export const updateProjectMonitor = (id: number | string, data: Omit<ProjectMonitor, "project_id" | "last_run" | "next_run">) =>
  api.put<ProjectMonitor>(`/api/v1/projects/${id}/monitor`, data);
export const runProjectMonitor = (id: number | string) =>
  api.post<{ tasks: DistScanTask[]; count: number }>(`/api/v1/projects/${id}/monitor/run`);
export const listAssetChanges = (params?: { project_id?: number | string; asset_id?: number | string; type?: string | string[]; page?: number; page_size?: number }) => {
  const query = { ...params, type: Array.isArray(params?.type) ? params.type.join(",") : params?.type };
  return api.get<ChangeListResp>("/api/v1/changes", { params: query });
};

export const provisionCloud = (data: ProvisionParams) =>
  api.post("/api/v1/cloud/provision", data);

export const terminateCloud = (items: TerminateCloudItem[]) =>
  api.post("/api/v1/cloud/terminate", { items });

export const listCloudInstances = (accountIds?: number[]) =>
  api.get<CloudInstanceList>("/api/v1/cloud/instances", {
    params: accountIds?.length ? { account_ids: accountIds.join(",") } : undefined,
  });

export const listCloudHostRules = (accountIds?: number[]) =>
  api.get<CloudHostRuleList>("/api/v1/cloud/host-rules", {
    params: accountIds?.length ? { account_ids: accountIds.join(",") } : undefined,
  });

export const listCloudAccounts = (provider?: string) =>
  api.get<{ items: CloudAccount[]; total: number }>("/api/v1/cloud/accounts", {
    params: provider ? { provider } : undefined,
  });

export const createCloudAccount = (data: CloudAccountInput) =>
  api.post<CloudAccount>("/api/v1/cloud/accounts", data);

export const updateCloudAccount = (id: number | string, data: CloudAccountInput) =>
  api.put<CloudAccount>(`/api/v1/cloud/accounts/${id}`, data);

export const deleteCloudAccount = (id: number | string) =>
  api.delete(`/api/v1/cloud/accounts/${id}`);

export interface SourceTaskRef {
  task_id: number | string;
  name?: string;
  first_seen?: string | null;
}

export interface DistAsset {
  id?: number | string;
  unique_key?: string;
  ip?: string | null;
  domain?: string | null;
  country?: string | null;
  country_icon?: string | null;
  ports?: unknown;
  port?: number | string | null;
  title?: string | null;
  os?: string | null;
  first_seen?: string | null;
  last_seen?: string | null;
  context?: unknown;
  source_tasks?: SourceTaskRef[];
  counts?: { sensitive: number; api: number; js: number; urls: number; dirscan?: number; spider?: number };
  [key: string]: unknown;
}

export interface DistVuln {
  id?: number | string;
  name?: string;
  title?: string;
  severity?: string;
  level?: string;
  description?: string | null;
  url?: string | null;
  target?: string | null;
  ip?: string | null;
  source_tasks?: SourceTaskRef[];
  created_at?: string | null;
  first_seen?: string | null;
  [key: string]: unknown;
}

export interface ProjectStats {
  tasks: { total: number; running: number; completed: number; failed: number };
  assets: number;
  domains: number;
  ips: number;
  vulns: number;
}

function toList<T>(data: unknown): T[] {
  if (Array.isArray(data)) return data;
  if (data && typeof data === "object" && Array.isArray((data as { list?: unknown }).list)) {
    return (data as { list: T[] }).list;
  }
  return [];
}

export const taskAssets = async (id: number | string): Promise<DistAsset[]> => {
  const res = await api.get(`/api/v1/scan-tasks/${id}/assets`);
  return toList<DistAsset>(res.data);
};

export const taskVulns = async (id: number | string): Promise<DistVuln[]> => {
  const res = await api.get(`/api/v1/scan-tasks/${id}/vulns`);
  return toList<DistVuln>(res.data);
};

export const projectAssets = async (id: number | string): Promise<DistAsset[]> => {
  const res = await api.get(`/api/v1/projects/${id}/assets`);
  return toList<DistAsset>(res.data);
};

export const projectVulns = async (id: number | string): Promise<DistVuln[]> => {
  const res = await api.get(`/api/v1/projects/${id}/vulns`);
  return toList<DistVuln>(res.data);
};

export const projectStats = async (id: number | string): Promise<ProjectStats | null> => {
  const res = await api.get<ProjectStats>(`/api/v1/projects/${id}/stats`);
  return res.data ?? null;
};

export function taskTargets(t?: DistScanTask | null): string[] {
  const raw: unknown = t?.targets;
  if (Array.isArray(raw)) return raw.map(String);
  if (typeof raw === "string" && raw.trim()) {
    try {
      const arr = JSON.parse(raw);
      if (Array.isArray(arr)) return arr.map(String);
    } catch {
      
    }
    return [raw];
  }
  return [];
}

export function assetBrief(a: { context?: unknown; port?: unknown; title?: unknown }): { port?: string; service?: string; title?: string } {
  let ctx: Record<string, unknown> = {};
  if (typeof a.context === "string") {
    try {
      ctx = JSON.parse(a.context) ?? {};
    } catch {
      ctx = {};
    }
  } else if (a.context && typeof a.context === "object") ctx = a.context as Record<string, unknown>;
  const port = ctx.port ?? a.port;
  return {
    port: port != null && port !== "" ? String(port) : undefined,
    service: typeof ctx.service === "string" && ctx.service ? ctx.service : undefined,
    title: typeof (ctx.title ?? a.title) === "string" && (ctx.title ?? a.title) ? String(ctx.title ?? a.title) : undefined,
  };
}

export function isIntranetCountry(country?: string | null, countryCode?: string | null): boolean {
  const code = (countryCode ?? "").trim().toLowerCase();
  const c = (country ?? "").trim();
  return code === "lan" || code === "private" || c === "内网" || /^intranet$/i.test(c);
}

export function isUnknownCountry(country?: string | null, countryCode?: string | null): boolean {
  if (isIntranetCountry(country, countryCode)) return false;
  const c = (country ?? "").trim();
  const code = (countryCode ?? "").trim().toLowerCase();
  if (code && code !== "zz" && code !== "unknown") return false;
  return !c || c === "未知" || c === "unknown" || c.startsWith("unknown") || code === "zz";
}

export function countryLabel(country?: string | null, countryCode?: string | null): string {
  if (isIntranetCountry(country, countryCode)) return $t("内网");
  if (isUnknownCountry(country, countryCode)) return $t("未知");
  const c = (country ?? "").trim();
  if (c) return c;
  const code = (countryCode ?? "").trim().toUpperCase();
  return code || $t("未知");
}

export function assetFirstSeen(a: DistAsset): string | null {
  const direct = a.first_seen ?? a.first_seen_at ?? a.create_time;
  if (typeof direct === "string" && direct) return direct;
  const times = (a.source_tasks ?? []).map((t) => t.first_seen).filter(Boolean) as string[];
  if (times.length) return times.sort()[0];
  const fallback = a.last_seen ?? a.last_seen_at;
  return typeof fallback === "string" && fallback ? fallback : null;
}
