import { api } from "./client";
import type { CreateScanTaskParams, DistScanTask } from "./dist";

export type PassivePlatform = "fofa" | "hunter" | "quake";

export interface PlatformQuery {
  platform: PassivePlatform | string;
  query: string;
}

export interface CountResult {
  platform: string;
  query: string;
  total: number;
  sample?: PassiveAssetLite[];
  error?: string;
  quota?: string;
}

export interface PassiveAssetLite {
  platform?: string;
  ip?: string;
  port?: number;
  host?: string;
  domain?: string;
  url?: string;
  title?: string;
  protocol?: string;
}

export interface PassiveJob {
  id: number;
  name: string;
  platforms: string;
  queries: string;
  requested: number;
  actual: number;
  totals?: string;
  status: string;
  error?: string;
  progress?: number;
  project_id?: number | null;
  created_at?: string;
  updated_at?: string;
  finished_at?: string | null;
}

export interface PassiveAsset {
  id: number;
  job_id: number;
  platform: string;
  ip: string;
  port: number;
  host: string;
  domain: string;
  url: string;
  title: string;
  protocol: string;
  country?: string;
  city?: string;
  server?: string;
  org?: string;
  created_at?: string;
}

export const countPassive = (platforms: PlatformQuery[]) =>
  api.post<{ results: CountResult[] }>("/api/v1/passive/count", { platforms });

export const pullPassive = (body: {
  name?: string;
  platforms: PlatformQuery[];
  size: number;
  project_id?: number | null;
}) => api.post<PassiveJob>("/api/v1/passive/pull", body);

export const listPassiveJobs = (limit = 50, offset = 0) =>
  api.get<{ items: PassiveJob[]; total: number }>("/api/v1/passive/jobs", {
    params: { limit, offset },
  });

export const getPassiveJob = (id: number | string) =>
  api.get<PassiveJob>(`/api/v1/passive/jobs/${id}`);

export const deletePassiveJob = (id: number | string) =>
  api.delete(`/api/v1/passive/jobs/${id}`);

export const listPassiveAssets = (
  id: number | string,
  params?: { limit?: number; offset?: number; platform?: string }
) =>
  api.get<{ items: PassiveAsset[]; total: number }>(`/api/v1/passive/jobs/${id}/assets`, {
    params,
  });

export const scanFromPassiveJob = (
  id: number | string,
  body: CreateScanTaskParams & { asset_ids?: number[]; all?: boolean }
) => api.post<{ tasks: DistScanTask[]; count: number }>(`/api/v1/passive/jobs/${id}/scan`, body);

export const resolvePassiveTargets = (body: {
  job_id: number;
  asset_ids?: number[];
  all?: boolean;
}) => api.post<{ targets: string[]; count: number }>("/api/v1/passive/assets/targets", body);

export const parseScanTargets = (text: string) =>
  api.post<{
    parsed: unknown[];
    summary: Record<string, number>;
    scan_targets: string[];
    invalid?: unknown[];
    error?: string;
  }>("/api/v1/passive/parse-targets", { text });

export interface FscanField {
  key: string;
  flag: string;
  label: string;
  label_en: string;
  type: "switch" | "number" | "text" | "select" | "multi" | string;
  group: string;
  default?: string;
  options?: { value: string; label: string }[];
  placeholder?: string;
  help?: string;
  help_en?: string;
  min?: number;
  max?: number;
}

export const listFscanOpts = () =>
  api.get<{ fields: FscanField[] }>("/api/v1/fscan/opts");
