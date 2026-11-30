import { useAuth } from "../auth/AuthProvider";
import type { UserRole } from "../auth/session";

export function usePerm() {
  const { session } = useAuth();
  const role: UserRole = session.role || "admin";
  const isAdmin = session.is_admin ?? role === "admin";
  const canWrite = session.can_write ?? role !== "readonly";
  const canManageUsers = session.can_manage_users ?? isAdmin;
  const canManageSettings = session.can_manage_settings ?? isAdmin;
  const canManageNodes = session.can_manage_nodes ?? isAdmin;
  const projectIds = session.project_ids ?? null;
  const canAccessProject = (id?: number | null) => {
    if (id == null) return isAdmin || role === "readonly";
    if (role !== "project") return true;
    return (projectIds || []).includes(id);
  };
  return { role, isAdmin, canWrite, canManageUsers, canManageSettings, canManageNodes, projectIds, canAccessProject, session };
}
