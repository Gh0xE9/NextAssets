import { api } from "./client";

import { $t } from "../i18n";
/** 分布式扫描节点 */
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
}

/** 创建节点/重置 Token 的一次性接入信息 */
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

/** 分布式扫描任务 */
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
  /** 后端 ScanTask.Params:JSON 字符串,含 ports/threads/brute/tags/screenshot/timeout_sec/engine/fscan_opts */
  params?: string | Record<string, unknown> | null;
  result_summary?: Record<string, unknown> | null;
  created_at?: string | null;
  started_at?: string | null;
  finished_at?: string | null;
  error?: string | null;
  ports?: string | number;
  threads?: number;
  brute?: boolean;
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

/** 云主机实例 */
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
}

export interface CloudInstanceList {
  total: number;
  items: CloudInstance[];
  configured?: boolean;
  message?: string;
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
  screenshot?: boolean;
  dir_scan?: boolean;
  crawl?: boolean;
  tags?: string[];
  timeout_sec?: number;
  node_id?: number | string | null;
  engine?: "nextassets" | "fscan";
  fscan_opts?: Record<string, string>;
}

export interface ProvisionParams {
  region: string;
  instance_type?: string;
  count?: number;
  scanner_image?: string;
}

// ---------- 项目（v1） ----------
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

// ---------- 节点 ----------
export const listNodes = () => api.get<ScanNode[]>("/api/v1/nodes");

export const createNode = (data: CreateNodeParams) =>
  api.post<NodeConnectInfo>("/api/v1/nodes", data);

export const updateNode = (id: number | string, data: Partial<CreateNodeParams>) =>
  api.put<ScanNode>(`/api/v1/nodes/${id}`, data);

export const deleteNode = (id: number | string) =>
  api.delete(`/api/v1/nodes/${id}`);

export const revokeNodeToken = (id: number | string) =>
  api.post<NodeConnectInfo>(`/api/v1/nodes/${id}/revoke`);

export const getNodeTasks = (id: number | string) =>
  api.get<DistScanTask[]>(`/api/v1/nodes/${id}/tasks`);

// ---------- 扫描任务 ----------
export const listScanTasks = async (params?: { project_id?: number | string }): Promise<DistScanTask[]> => {
  const res = await api.get<{ items?: DistScanTask[]; list?: DistScanTask[] }>("/api/v1/scan-tasks", { params });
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
  // 后端响应形如 {task:{...}, logs:[...]};兼容直接返回任务对象的情况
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

// ---------- 定时复扫 / 资产变化 / 通知 ----------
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
export const listAssetChanges = (params: { project_id?: number | string; asset_id?: number | string; type?: string; page?: number; page_size?: number }) =>
  api.get<ChangeListResp>("/api/v1/changes", { params });

// ---------- 云主机 ----------
export const provisionCloud = (data: ProvisionParams) =>
  api.post("/api/v1/cloud/provision", data);

export const terminateCloud = (instanceIds: string[]) =>
  api.post("/api/v1/cloud/terminate", { instance_ids: instanceIds });

export const listCloudInstances = () =>
  api.get<CloudInstanceList>("/api/v1/cloud/instances");

// ---------- 任务/项目 资产与漏洞（v1） ----------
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

/** 把数组或 {list,total} 归一化为数组，避免 .filter/.map 白屏 */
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

/** 任务目标:后端存 JSON 数组字符串,兼容数组/字符串两种形态 */
export function taskTargets(t?: DistScanTask | null): string[] {
  const raw: unknown = t?.targets;
  if (Array.isArray(raw)) return raw.map(String);
  if (typeof raw === "string" && raw.trim()) {
    try {
      const arr = JSON.parse(raw);
      if (Array.isArray(arr)) return arr.map(String);
    } catch {
      /* 非 JSON 时按原文 */
    }
    return [raw];
  }
  return [];
}

/** 资产 context 中的端口/服务/标题 */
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

/** 国家显示:内网/回环等无地理信息的地址显示为「内网」 */
export function countryLabel(country?: string | null): string {
  if (!country || country === "unknown" || country.startsWith("unknown")) return $t("内网 / 未知");
  return country;
}

/** 首次发现时间:优先 first_seen,其次来源任务中最早的时间 */
export function assetFirstSeen(a: DistAsset): string | null {
  if (a.first_seen) return a.first_seen;
  const times = (a.source_tasks ?? []).map((t) => t.first_seen).filter(Boolean) as string[];
  if (times.length) return times.sort()[0];
  return (a.create_time as string | undefined) ?? null;
}
