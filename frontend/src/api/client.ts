import axios, { AxiosError } from "axios";
import { message } from "antd";

import { $t, $td, lang } from "../i18n";
const baseURL = typeof import.meta.env.VITE_API_BASE_URL === "string" && import.meta.env.VITE_API_BASE_URL
  ? import.meta.env.VITE_API_BASE_URL
  : "";

export const api = axios.create({
  baseURL,
  timeout: 60000,
  
  withCredentials: true,
  headers: { "Content-Type": "application/json", "X-Lang": lang },
});

let unauthorizedHandler: (() => void) | null = null;

export function setUnauthorizedHandler(fn: (() => void) | null) {
  unauthorizedHandler = fn;
}

export function triggerUnauthorized() {
  unauthorizedHandler?.();
}

api.interceptors.response.use(
  (res) => res,
  (err: AxiosError<{ error?: string; message?: string }>) => {
    const status = err.response?.status;
    const url = err.config?.url ?? "";
    if (status === 401 && !url.includes("/auth/")) {
      unauthorizedHandler?.();
      return Promise.reject(err);
    }
    const silent = Boolean(err.config?.headers?.["X-Silent"]);
    const raw = err.response?.data?.error ?? err.response?.data?.message;
    const msg = raw ? $td(raw) : (status ? $t("请求失败 (HTTP {0})", status) : $t("网络异常,请检查与平台的连接"));
    if ((!status || status >= 400) && !silent) {
      message.error(msg);
    }
    return Promise.reject(err);
  }
);

export function isToastHandledByInterceptor(err: unknown): boolean {
  const e = err as {
    response?: { status?: number };
    config?: { headers?: Record<string, unknown> };
  };
  const status = e?.response?.status;
  return Boolean((!status || status >= 400) && !e?.config?.headers?.["X-Silent"]);
}

export function reportError(err: unknown, fallback = $t("操作失败")) {
  if (isToastHandledByInterceptor(err)) return;
  const e = err as { response?: { data?: { error?: string; message?: string } }; message?: string };
  const msg = e?.response?.data?.error ?? e?.response?.data?.message ?? e?.message ?? fallback;
  message.error($td(msg));
}

export default api;
