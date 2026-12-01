import { api } from "./client";

export interface VulnRow {
  id: number;
  name: string;
  description: string;
  risk: string;
  status: number;
  service?: string;
  asset_id?: number | null;
  asset_ip?: string;
  asset_domain?: string;
  asset_port?: number;
  project_id?: number | null;
  project_name?: string;
  task_id?: number | null;
  task_name?: string;
  first_seen?: string | null;
}

export interface VulnListParams {
  q?: string;
  risk?: string;
  status?: number | string;
  project_id?: number | string;
  task_id?: number | string;
  asset_id?: number | string;
  service?: string;
  sort?: string;
  order?: string;
  page?: number;
  page_size?: number;
}

export const listVulns = (params?: VulnListParams) =>
  api.get<{ list: VulnRow[]; total: number; page: number; page_size: number }>("/api/v1/vulns", { params });

export const getVuln = (id: number | string) =>
  api.get<{ item: VulnRow; assets: VulnRow[] }>(`/api/v1/vulns/${id}`);

export function vulnExportUrl(params?: VulnListParams): string {
  const qs = new URLSearchParams();
  if (params) {
    Object.entries(params).forEach(([k, v]) => {
      if (v != null && v !== "") qs.set(k, String(v));
    });
  }
  const q = qs.toString();
  return "/api/v1/vulns/export" + (q ? `?${q}` : "");
}
