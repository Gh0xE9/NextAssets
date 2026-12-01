import { api } from "./client";
import { lang } from "../i18n";

export type SecretField = {
  key: string;
  label_zh: string;
  label_en: string;
  secret: boolean;
  required: boolean;
  placeholder?: string;
};

export type SecretForm = { id: string; title_zh: string; title_en: string; fields: SecretField[] };

export type AgentAction = {
  id: string;
  kind: "confirm" | "secret";
  tool: string;
  title?: string;
  reason?: string;
  args?: string;
  targets?: string[];
  state: string;
  form?: SecretForm;
  note?: string;
};

export type AgentStep = {
  id: string;
  tool: string;
  title?: string;
  args?: string;
  status: string;
  result?: string;
  read_only?: boolean;
  action?: AgentAction;
};

export type AgentItem =
  | { kind: "user"; content: string }
  | { kind: "assistant"; content: string; streaming?: boolean }
  | { kind: "step"; step: AgentStep }
  | { kind: "notice"; content: string; level?: "info" | "warning" | "error" };

export type AgentEvent = {
  type: "delta" | "step" | "notice" | "error" | "done" | "session";
  content?: string;
  step?: AgentStep;
  session?: string;
  reveal?: Record<string, string>;
};

export type AgentStatus = {
  enabled: boolean;
  configured: boolean;
  provider: string;
  model: string;
  role: string;
  is_admin: boolean;
  can_write: boolean;
  tools: number;
  read_tools: number;
  forms: string[];
};

export type AgentSession = { id: number; session_key: string; title: string; last_message_at?: string; created_at: string };

export type AuditRow = {
  id: number;
  user_id: number;
  username: string;
  role: string;
  session_key: string;
  tool: string;
  args: string;
  gate: string;
  decision: string;
  status: string;
  result: string;
  duration_ms: number;
  created_at: string;
};

const BASE = "/api/v1/ai/agent";

export const agentApi = {
  status: () => api.get<AgentStatus>(`${BASE}/status`, { headers: { "X-Silent": "1" } }),
  sessions: () => api.get<{ items: AgentSession[] }>(`${BASE}/sessions`),
  createSession: (title?: string) => api.post<AgentSession>(`${BASE}/sessions`, { title }),
  session: (key: string) => api.get<{ session: AgentSession; items: AgentItem[]; pending: boolean }>(`${BASE}/sessions/${encodeURIComponent(key)}`),
  deleteSession: (key: string) => api.delete(`${BASE}/sessions/${encodeURIComponent(key)}`),
  audit: (params: { limit?: number; offset?: number; username?: string; tool?: string }) =>
    api.get<{ items: AuditRow[]; total: number }>(`${BASE}/audit`, { params }),
};

/** POSTs to an assistant SSE endpoint and calls onEvent for each event. */
export async function streamAgent(
  path: "chat" | `actions/${string}`,
  body: Record<string, unknown>,
  onEvent: (e: AgentEvent) => void,
  signal?: AbortSignal
): Promise<void> {
  const baseURL = api.defaults.baseURL || "";
  const resp = await fetch(`${baseURL}${BASE}/${path}`, {
    method: "POST",
    credentials: "include",
    headers: { "Content-Type": "application/json", Accept: "text/event-stream", "X-Lang": lang },
    body: JSON.stringify({ ...body, lang }),
    signal,
  });
  if (!resp.ok || !resp.body) {
    let msg = `HTTP ${resp.status}`;
    try {
      const j = await resp.json();
      msg = j.error || msg;
    } catch {
      /* not JSON */
    }
    throw new Error(msg);
  }
  const reader = resp.body.getReader();
  const decoder = new TextDecoder("utf-8");
  let buf = "";
  for (;;) {
    const { value, done } = await reader.read();
    if (done) break;
    buf += decoder.decode(value, { stream: true });
    const parts = buf.split("\n\n");
    buf = parts.pop() || "";
    for (const part of parts) {
      for (const line of part.split("\n")) {
        if (!line.startsWith("data:")) continue;
        try {
          onEvent(JSON.parse(line.slice(5).trim()) as AgentEvent);
        } catch {
          /* ignore malformed */
        }
      }
    }
  }
}
