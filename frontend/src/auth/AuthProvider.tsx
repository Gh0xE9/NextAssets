import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { Button, Result, Spin } from "antd";
import { useQueryClient } from "@tanstack/react-query";
import { fetchSession, logout as apiLogout, type SessionInfo } from "./session";
import { setUnauthorizedHandler } from "../api/client";
import LoginPage from "../pages/LoginPage";

import { $t } from "../i18n";
interface AuthState {
  session: SessionInfo;
  refresh: () => Promise<void>;
  logout: () => Promise<void>;
}

const AuthContext = createContext<AuthState | null>(null);

export function useAuth(): AuthState {
  const ctx = useContext(AuthContext);
  if (!ctx) throw new Error("useAuth must be used inside AuthProvider");
  return ctx;
}

type Phase = "loading" | "anonymous" | "ready" | "error";

/** Gate the whole app behind the session check; render the login page when signed out. */
export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();
  const [phase, setPhase] = useState<Phase>("loading");
  const [session, setSession] = useState<SessionInfo | null>(null);

  const refresh = useCallback(async () => {
    try {
      const s = await fetchSession();
      setSession(s);
      setPhase(s ? "ready" : "anonymous");
    } catch {
      setPhase("error");
    }
  }, []);

  const logout = useCallback(async () => {
    await apiLogout();
    queryClient.clear();
    setSession(null);
    setPhase("anonymous");
  }, [queryClient]);

  useEffect(() => {
    void refresh();
  }, [refresh]);

  // Any API call that comes back 401 (session expired / revoked) drops to the login screen.
  useEffect(() => {
    setUnauthorizedHandler(() => {
      queryClient.clear();
      setSession(null);
      setPhase("anonymous");
    });
    return () => setUnauthorizedHandler(null);
  }, [queryClient]);

  const value = useMemo(
    () => (session ? { session, refresh, logout } : null),
    [session, refresh, logout]
  );

  if (phase === "loading") {
    return (
      <div className="auth-splash">
        <Spin size="large" />
      </div>
    );
  }
  if (phase === "error") {
    return (
      <div className="auth-splash">
        <Result
          status="warning"
          title={$t("无法连接到平台服务")}
          subTitle={$t("请确认后端服务已启动,稍后重试。")}
          extra={<Button type="primary" onClick={() => { setPhase("loading"); void refresh(); }}>{$t("重新连接")}</Button>}
        />
      </div>
    );
  }
  if (phase === "anonymous" || !value) {
    return <LoginPage onSuccess={refresh} />;
  }
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}
