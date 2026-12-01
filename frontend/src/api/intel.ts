import { api } from "./client";

export type IntelProvider = "qichacha" | "tianyancha";

export interface IntelStatus {
  provider: IntelProvider | string;
  configured: boolean;
  providers: Record<string, boolean>;
}

export interface ICPRecord {
  license_no: string;
  domain: string;
  site_name: string;
  site_url?: string;
  owner: string;
  nature?: string;
  publish_date?: string;
  status?: string;
}

export interface IntelAssetMatch {
  domain: string;
  asset_id: number;
  ip: string;
}

export interface ICPResult {
  provider: string;
  keyword: string;
  by: "domain" | "company";
  company: string;
  records: ICPRecord[];
  asset_matches: IntelAssetMatch[] | null;
  cached: boolean;
  fetched_at: string;
  notice?: string;
}

export interface EquityNode {
  id?: string;
  key_no?: string;
  name: string;
  percent?: string;
  actual?: string;
  capital?: string;
  status?: string;
  level: number;
  category?: string;
}

export interface EquityEdge {
  from: string;
  to: string;
  percent?: string;
}

export interface EquityResult {
  provider: string;
  keyword: string;
  direction: "up" | "down" | string;
  root: EquityNode | null;
  nodes: EquityNode[];
  edges: EquityEdge[];
  node_count: number;
  depth: number;
  cached: boolean;
  fetched_at: string;
  notice?: string;
}

export interface IntelQueryLog {
  id: number;
  kind: "icp" | "equity" | string;
  provider: string;
  keyword: string;
  status: "ok" | "error" | "cached" | string;
  count: number;
  error?: string;
  user_id?: number;
  username?: string;
  duration_ms?: number;
  created_at: string;
}

export interface IntelTestResult {
  provider: string;
  ok: boolean;
  message: string;
  latency_ms: number;
}

export const getIntelStatus = () => api.get<IntelStatus>("/api/v1/intel/status");

export const queryICP = (body: { keyword: string; refresh?: boolean }) =>
  api.post<ICPResult>("/api/v1/intel/icp", body, { timeout: 45000 });

export const queryEquity = (body: { company: string; level?: number; refresh?: boolean }) =>
  api.post<EquityResult>("/api/v1/intel/equity", body, { timeout: 45000 });

export const listIntelHistory = (limit = 50, offset = 0) =>
  api.get<{ items: IntelQueryLog[]; total: number }>("/api/v1/intel/history", {
    params: { limit, offset },
  });

export const clearIntelHistory = () => api.delete<{ ok: boolean }>("/api/v1/intel/history");

export const testIntelProvider = (provider: IntelProvider) =>
  api.post<IntelTestResult>("/api/v1/intel/test", { provider }, { timeout: 45000 });
