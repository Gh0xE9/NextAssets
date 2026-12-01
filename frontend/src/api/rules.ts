import { api } from "./client";

// ---------------------------------------------------------------- types ----
export interface FingerprintRule {
  id: number;
  name: string;
  category?: string;
  header?: string;
  header_re?: string;
  body_re?: string;
  title_re?: string;
  icon_hash?: string;
  version_re?: string;
  enabled: boolean;
  comment?: string;
  created_at?: string;
  updated_at?: string;
}

export interface NucleiTemplate {
  id: number;
  template_id: string;
  name?: string;
  author?: string;
  severity?: string;
  tags?: string;
  enabled: boolean;
  sha256?: string;
  size?: number;
  created_at?: string;
  updated_at?: string;
}

export interface FingerprintTestHit {
  id: number;
  name: string;
  category?: string;
  version?: string;
}

// ------------------------------------------------------- fingerprint lib ----
export const listFingerprints = (params?: { q?: string; category?: string; enabled?: string }) =>
  api.get<{ items: FingerprintRule[]; total: number }>("/api/v1/fingerprints", { params });

export const createFingerprint = (body: Partial<FingerprintRule>) =>
  api.post<FingerprintRule>("/api/v1/fingerprints", body);

export const updateFingerprint = (id: number, body: Partial<FingerprintRule>) =>
  api.put<FingerprintRule>(`/api/v1/fingerprints/${id}`, body);

export const setFingerprintEnabled = (id: number, enabled: boolean) =>
  api.put<{ ok: boolean }>(`/api/v1/fingerprints/${id}/enabled`, { enabled });

export const deleteFingerprint = (id: number) =>
  api.delete<{ ok: boolean }>(`/api/v1/fingerprints/${id}`);

export const importFingerprints = (text: string) =>
  api.post<{ created: number; errors: string[] }>("/api/v1/fingerprints/import", { text });

export const testFingerprints = (body: {
  headers?: Record<string, string>;
  body?: string;
  title?: string;
  icon_hash?: string;
}) => api.post<{ matches: FingerprintTestHit[]; total: number }>("/api/v1/fingerprints/test", body);

// -------------------------------------------------------- nuclei library ----
export const listNucleiTemplates = (params?: { q?: string; severity?: string; enabled?: string }) =>
  api.get<{
    items: NucleiTemplate[];
    total: number;
    enabled_by_severity?: Record<string, number>;
  }>("/api/v1/nuclei/templates", { params });

export const importNucleiTemplates = (text: string) =>
  api.post<{ created: number; warnings: string[] }>("/api/v1/nuclei/templates/import", { text });

export const setNucleiEnabled = (id: number, enabled: boolean) =>
  api.put<{ ok: boolean }>(`/api/v1/nuclei/templates/${id}/enabled`, { enabled });

export const deleteNucleiTemplate = (id: number) =>
  api.delete<{ ok: boolean }>(`/api/v1/nuclei/templates/${id}`);

export const getNucleiStatus = () =>
  api.get<{ total: number; enabled: number; bundle_cap_bytes: number }>("/api/v1/nuclei/status");

// ---------------------------------------------------------- import scan ----
export const importScanResults = (body: {
  text: string;
  format?: string;
  project_id?: number | null;
  scan?: boolean;
  task_name?: string;
  ports?: string;
  engines?: string[];
}) =>
  api.post<{
    task_id: number;
    parsed: number;
    created: number;
    duplicate: number;
    format: string;
    warnings?: string[];
    scan_task_id?: number;
    scan_status?: string;
    scan_error?: string;
  }>("/api/v1/assets/import", body, { timeout: 120000 });
