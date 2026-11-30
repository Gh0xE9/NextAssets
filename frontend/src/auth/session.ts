import api from "../api/client";

export type UserRole = "admin" | "readonly" | "project";

export interface SessionInfo {
  id?: number;
  username: string;
  display_name?: string;
  role?: UserRole;
  must_change_password: boolean;
  project_ids?: number[] | null;
  is_admin?: boolean;
  can_write?: boolean;
  can_manage_users?: boolean;
  can_manage_settings?: boolean;
  can_manage_nodes?: boolean;
}

export async function fetchSession(): Promise<SessionInfo | null> {
  try {
    const res = await api.get<SessionInfo>("/api/v1/auth/me", { headers: { "X-Silent": "1" } });
    return res.data;
  } catch (err) {
    const status = (err as { response?: { status?: number } })?.response?.status;
    if (status === 401) return null;
    throw err;
  }
}

export async function login(username: string, password: string) {
  const res = await api.post<SessionInfo & { expires_at: string }>(
    "/api/v1/auth/login",
    { username, password },
    { headers: { "X-Silent": "1" } }
  );
  return res.data;
}

export async function logout() {
  await api.post("/api/v1/auth/logout", {}, { headers: { "X-Silent": "1" } }).catch(() => undefined);
}

export async function changePassword(oldPassword: string, newPassword: string) {
  await api.post(
    "/api/v1/auth/password",
    { old_password: oldPassword, new_password: newPassword },
    { headers: { "X-Silent": "1" } }
  );
}
