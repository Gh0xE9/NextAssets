import axios, { AxiosError } from "axios";
import { message } from "antd";

import { $t, $td, lang } from "../i18n";
const baseURL = typeof import.meta.env.VITE_API_BASE_URL === "string" && import.meta.env.VITE_API_BASE_URL
  ? import.meta.env.VITE_API_BASE_URL
  : "";

export const api = axios.create({
  baseURL,
  timeout: 60000,
  // 会话通过 HttpOnly Cookie 携带(同源),前端不接触 token
  withCredentials: true,
  headers: { "Content-Type": "application/json", "X-Lang": lang },
});

let unauthorizedHandler: (() => void) | null = null;

/** AuthProvider 注册:任意接口返回 401 时回到登录页 */
export function setUnauthorizedHandler(fn: (() => void) | null) {
  unauthorizedHandler = fn;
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
    const raw = err.response?.data?.error ?? err.response?.data?.message;
    const msg = raw ? $td(raw) : (status ? $t("请求失败 (HTTP {0})", status) : $t("网络异常,请检查与平台的连接"));
    if (err.response && err.response.status >= 400 && !err.config!.headers?.["X-Silent"]) {
      message.error(msg);
    }
    return Promise.reject(err);
  }
);

/**
 * 判断该错误是否已被拦截器统一弹出过 toast（HTTP 4xx/5xx 且未标记 X-Silent）。
 */
export function isToastHandledByInterceptor(err: unknown): boolean {
  const e = err as {
    response?: { status?: number };
    config?: { headers?: Record<string, unknown> };
  };
  const status = e?.response?.status;
  return Boolean(status && status >= 400 && !e?.config?.headers?.["X-Silent"]);
}

/**
 * 页面兜底错误提示：若拦截器已弹出过同样的错误（HTTP 4xx/5xx），则不再重复弹出，
 * 保证一次失败只出现一个 toast。仅在网络错误 / 静默请求等场景下弹出。
 */
export function reportError(err: unknown, fallback = $t("操作失败")) {
  if (isToastHandledByInterceptor(err)) return;
  const e = err as { response?: { data?: { error?: string; message?: string } }; message?: string };
  const msg = e?.response?.data?.error ?? e?.response?.data?.message ?? e?.message ?? fallback;
  message.error($td(msg));
}

export default api;
