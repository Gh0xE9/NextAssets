import { useEffect, useMemo, useRef, useState, useCallback } from "react";
import {
  CloseOutlined,
  CommentOutlined,
  PlusOutlined,
  RobotOutlined,
} from "@ant-design/icons";
import type { ConversationItemType } from "@ant-design/x";
import { Conversations } from "@ant-design/x";
import { Alert, Button, Card, Popover, Space, Typography, message, Badge } from "antd";
import { Link } from "react-router-dom";
import { api } from "../api";
import AssistantChat from "./AssistantChat";
import { consumeSSEStream } from "../lib/sse";

import { $t, lang } from "../i18n";
type ChatMessage = {
  role: "user" | "assistant";
  content: string;
};

type CopilotThought = {
  key: string;
  title: string;
  description: string;
  status: "success" | "error" | "loading";
  icon?: React.ReactNode;
  extra?: React.ReactNode;
};

type CopilotActionResult = {
  projectId?: number;
  taskId?: number;
  projectName?: string;
  autopilotSessionId?: string;
};

type AICopilotProps = {
  copilotOpen?: boolean;
  setCopilotOpen?: (open: boolean) => void;
  panelWidth?: number | string;
};

type PersistedSession = {
  id: number;
  session_key: string;
  title: string;
  scope: string;
  last_message_at?: string;
  created_at?: string;
};

type PersistedMessage = {
  id: number;
  role: "user" | "assistant";
  content: string;
  created_at?: string;
};

type SessionData = {
  key: string;
  label: string;
  group?: string;
  messages: ChatMessage[];
  thoughts: CopilotThought[];
  lastAction: CopilotActionResult | null;
  liveThoughts?: CopilotThought[];
  liveThought?: string;
  liveIntent?: string;
  currentGoal?: string;
  plannedSteps?: string[];
  currentStep?: string;
  progress?: number;
  wsConnected?: boolean;
};

type WSThoughtUpdate = {
  type: "thought_update";
  payload: {
    session_id: string;
    project_id: number;
    phase: string;
    action: string;
    thought: string;
    intent: string;
    status: string;
    message: string;
    timestamp: string;
    agent_role: string;
    output?: Record<string, unknown>;
    progress?: number;
    next_actions?: string[];
  };
};

type WSActionIntent = {
  type: "action_intent";
  payload: {
    session_id: string;
    current_goal: string;
    planned_steps: string[];
    current_step: string;
    status: string;
    timestamp: string;
  };
};

const INITIAL_MESSAGES: ChatMessage[] = [
  {
    role: "assistant",
    content: $t("你好，我是首页 AI 助手。你可以告诉我项目、目标和任务需求，我会协助创建任务、启动扫描并跳转作战台。"),
  },
];

function AICopilot({ copilotOpen = true, setCopilotOpen, panelWidth }: AICopilotProps) {
  const [loading, setLoading] = useState(false);
  const [input, setInput] = useState("");
  const [aiStatus, setAiStatus] = useState<{ enabled: boolean; configured: boolean } | null>(null);
  useEffect(() => {
    api
      .get<{ enabled: boolean; configured: boolean }>("/api/ai/status", { headers: { "X-Silent": "1" } })
      .then((r) => setAiStatus(r.data))
      .catch(() => setAiStatus(null));
  }, []);
  const wsRef = useRef<WebSocket | null>(null);
  const [sessions, setSessions] = useState<SessionData[]>([]);
  const [activeSessionKey, setActiveSessionKey] = useState("");

  const activeSession = useMemo(
    () => sessions.find((x) => x.key === activeSessionKey) || sessions[0],
    [sessions, activeSessionKey]
  );
  const messages = activeSession?.messages || INITIAL_MESSAGES;
  const wsConnected = activeSession?.wsConnected || false;

  const conversationItems: ConversationItemType[] = useMemo(
    () =>
      sessions.map((s) => ({
        key: s.key,
        label: s.key === activeSessionKey ? $t("[当前] {0}", s.label) : s.label,
        group: s.group || $t("今天"),
      })),
    [sessions, activeSessionKey]
  );

  const mapPersistedSession = (item: PersistedSession, messages?: ChatMessage[]): SessionData => ({
    key: item.session_key,
    label: item.title || $t("新会话"),
    group: $t("历史会话"),
    messages: messages && messages.length ? messages : INITIAL_MESSAGES,
    thoughts: [],
    lastAction: null,
    wsConnected: false,
  });

  async function loadPersistedSessions(preferredKey?: string) {
    const { data } = await api.get<{ items: PersistedSession[] }>("/api/ai/chat/sessions", { params: { scope: "home" } });
    const items = data.items || [];
    if (items.length === 0) {
      const created = await api.post<PersistedSession>("/api/ai/chat/sessions", { title: $t("新会话"), scope: "home" });
      const key = created.data.session_key;
      const detail = await api.get<{ messages: PersistedMessage[] }>(`/api/ai/chat/sessions/${encodeURIComponent(key)}`);
      setSessions([mapPersistedSession(created.data, detail.data.messages.map((m) => ({ role: m.role, content: m.content }))) ]);
      setActiveSessionKey(key);
      return;
    }
    const key = preferredKey && items.some((item) => item.session_key === preferredKey) ? preferredKey : items[0].session_key;
    const mapped = items.map((item) => mapPersistedSession(item));
    setSessions(mapped);
    setActiveSessionKey(key);
    await loadPersistedSessionDetail(key);
  }

  async function loadPersistedSessionDetail(key: string) {
    // 防御：没有真实 sessionId 时不请求会话详情，避免 /api/ai/chat/sessions/undefined
    if (!key || key === "undefined" || key === "null") return;
    const { data } = await api.get<{ session: PersistedSession; messages: PersistedMessage[] }>(`/api/ai/chat/sessions/${encodeURIComponent(key)}`);
    const next = mapPersistedSession(data.session, data.messages.map((m) => ({ role: m.role, content: m.content })));
    setSessions((prev) => prev.map((item) => item.key === key ? { ...item, ...next } : item));
  }

  useEffect(() => {
    void loadPersistedSessions();
  }, []);

  function updateActiveSession(patch: Partial<SessionData>) {
    setSessions((prev) =>
      prev.map((x) => (x.key === activeSessionKey ? { ...x, ...patch } : x))
    );
  }

  function pushThought(title: string, description: string, status: CopilotThought["status"]) {
    const next = [
      ...(activeSession?.thoughts || []),
      {
        key: `${Date.now()}_${(activeSession?.thoughts || []).length}`,
        title,
        description,
        status,
      },
    ];
    updateActiveSession({ thoughts: next });
  }

  const connectWebSocket = useCallback((sessionId: string, projectId: number) => {
    if (wsRef.current) {
      wsRef.current.close();
    }

    const baseURL = api.defaults.baseURL || "";
    const wsProtocol = baseURL.startsWith("https") ? "wss" : "ws";
    const wsHost = baseURL.replace(/^https?:\/\//, "");
    const wsUrl = `${wsProtocol}://${wsHost}/api/ai/ws?session_id=${encodeURIComponent(sessionId)}&project_id=${projectId}`;

    const ws = new WebSocket(wsUrl);
    wsRef.current = ws;

    ws.onopen = () => {
      updateActiveSession({ wsConnected: true });
      console.log("[WS] Connected to session:", sessionId);
    };

    ws.onmessage = (event) => {
      try {
        const data = JSON.parse(event.data) as WSThoughtUpdate | WSActionIntent;

        if (data.type === "thought_update") {
          const payload = data.payload;
          const newThought: CopilotThought = {
            key: `ws_${payload.timestamp}_${payload.phase}`,
            title: `${payload.phase} / ${payload.action}`,
            description: payload.thought || payload.message || payload.intent || $t("AI 正在处理"),
            status: payload.status === "success" ? "success" : payload.status === "failed" ? "error" : "loading",
          };

          setSessions((prev) =>
            prev.map((x) => (x.key === payload.session_id ? {
              ...x,
              liveThoughts: [...(x.liveThoughts || []), newThought].slice(-10),
              liveThought: payload.thought,
              liveIntent: payload.intent,
              progress: payload.progress,
            } : x))
          );
        } else if (data.type === "action_intent") {
          const payload = data.payload;
          updateActiveSession({
            currentGoal: payload.current_goal,
            plannedSteps: payload.planned_steps,
            currentStep: payload.current_step,
          });
        }
      } catch (e) {
        console.error("[WS] Parse error:", e);
      }
    };

    ws.onerror = (error) => {
      console.error("[WS] Error:", error);
      updateActiveSession({ wsConnected: false });
    };

    ws.onclose = () => {
      updateActiveSession({ wsConnected: false });
      console.log("[WS] Disconnected");
    };
  }, []);

  useEffect(() => {
    return () => {
      if (wsRef.current) {
        wsRef.current.close();
      }
    };
  }, []);

  useEffect(() => {
    const projectId = activeSession?.lastAction?.projectId;
    const sessionId = activeSession?.lastAction?.autopilotSessionId;
    if (projectId && sessionId && !wsConnected) {
      connectWebSocket(sessionId, projectId);
    }
  }, [activeSession?.lastAction?.projectId, activeSession?.lastAction?.autopilotSessionId, wsConnected, connectWebSocket]);

  function normalizeTaskPayload(projectId: number, queryValue: string) {
    return {
      project_id: projectId,
      task_type: "web_monitor",
      name: $t("AI自动任务_{0}", new Date().toISOString().slice(0, 19).replace("T", "_")),
      query_type: "web",
      query_value: queryValue,
      enabled: true,
      interval_minutes: 0,
      pages: 1,
      enable_directory_scan: true,
      enable_api_endpoint: true,
      enable_js_endpoint: true,
      enable_sensitive_info: true,
      enable_spider: true,
      enable_recursive: false,
      enable_nuclei: true,
      enable_ssrf: false,
      enable_xss: false,
      enable_port_scan: false,
      enable_weak_password: false,
      weak_password_services: [],
      max_concurrency: 5,
      task_priority: 8,
    };
  }

  function normalizeBuiltinToolsFromText(text: string): string[] {
    const raw = text.toLowerCase();
    const defaults = ["create_task", "run_task", "fetch_findings", "rescan_asset"];
    const m = raw.match(/(?:内置工具|工具)[:：]\s*([a-z0-9_,\s-]+)/i);
    if (!m || !m[1]) return defaults;
    const out = m[1]
      .split(",")
      .map((x) => x.trim())
      .filter(Boolean);
    if (!out.includes("fetch_findings")) out.push("fetch_findings");
    if (!out.includes("run_task")) out.push("run_task");
    return out.length > 0 ? out : defaults;
  }

  // 自然语言只用于对话;创建项目/任务需在界面中确认,避免误触发扫描
  async function executeIntentByText(text: string): Promise<CopilotActionResult | null> {
    const lower = text.trim().toLowerCase();
    if (lower.startsWith("/goto_workbench") || lower.startsWith("/nodes")) {
      window.location.assign("/nodes");
    } else if (lower.startsWith("/tasks")) {
      window.location.assign("/scan-tasks");
    } else if (lower.startsWith("/assets")) {
      window.location.assign("/assets");
    }
    return null;
  }

  async function streamAIReply(nextMessages: ChatMessage[]) {
    const sessionKey = activeSessionKey;
    const baseURL = api.defaults.baseURL || "";
    const resp = await fetch(`${baseURL}/api/ai/chat`, {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Lang": lang },
      body: JSON.stringify({ session_key: sessionKey, scope: "home", messages: nextMessages }),
    });
    let merged = "";
    await consumeSSEStream(resp, (delta) => {
      merged += delta;
      setSessions((prev) => prev.map((session) => {
        if (session.key !== sessionKey) return session;
        const cloned = [...nextMessages, { role: "assistant" as const, content: merged }];
        return { ...session, messages: cloned };
      }));
    });
    await loadPersistedSessionDetail(sessionKey);
  }

  async function send() {
    const text = input.trim();
    if (!text || loading || !activeSessionKey) return;
    const nextMessages = [...messages, { role: "user" as const, content: text }];
    updateActiveSession({
      messages: [...nextMessages, { role: "assistant", content: "" }],
      label:
        (activeSession?.label === "新会话" || activeSession?.label === "New chat" || activeSession?.label === $t("新会话"))
          ? text.slice(0, 20) || $t("新会话")
          : activeSession?.label,
    });
    setInput("");
    setLoading(true);
    try {
      pushThought($t("意图识别"), $t("解析用户指令并执行自动化动作"), "loading");
      const action = await executeIntentByText(text);
      if (action) {
        updateActiveSession({ lastAction: action });
        pushThought($t("动作执行成功"), $t("已自动创建项目/任务并启动扫描"), "success");
        if (action.autopilotSessionId) {
          const merged = [
            ...((activeSession?.messages || []) as ChatMessage[]),
            {
              role: "assistant" as const,
              content: $t("已触发自动作战会话：{0}。可前往 AI 作战台查看实时路径与内置工具输出。", action.autopilotSessionId),
            },
          ];
          updateActiveSession({ messages: merged });
        }
      } else {
        pushThought($t("无需自动动作"), $t("转入智能对话分析"), "success");
      }
      await streamAIReply(nextMessages);
    } catch (error) {
      console.error($t("AI 对话失败:"), error);
      const cloned = [...(activeSession?.messages || [])];
        const idx = cloned.length - 1;
        if (idx >= 0 && cloned[idx].role === "assistant" && !cloned[idx].content.trim()) {
          cloned[idx] = { ...cloned[idx], content: $t("处理失败，请重试或换个指令。") };
        }
      updateActiveSession({ messages: cloned });
      pushThought($t("执行失败"), error instanceof Error ? error.message : $t("未知错误"), "error");
      message.error($t("AI 对话失败"));
    } finally {
      setLoading(false);
    }
  }

  async function syncLiveSession(projectId: number, sessionId: string) {
    const res = await api.get(`/api/projects/${projectId}/agent/sessions/${encodeURIComponent(sessionId)}/workbench`);
    const live = res.data?.live;
    if (!live) return;
    const nextThoughts: CopilotThought[] = (live.phases || []).slice(-6).map((item: any, index: number) => ({
      key: `live_${item.created_at}_${index}`,
      title: `${item.phase} / ${item.action}`,
      description: item.summary || item.intent || $t("AI 正在刷新状态"),
      status: item.status === "success" ? "success" : item.status === "failed" ? "error" : "loading",
    }));
    updateActiveSession({
      liveThoughts: nextThoughts,
      liveThought: String(live.current_thought || ""),
      liveIntent: String(live.current_intent || ""),
    });
  }

  useEffect(() => {
    const projectId = activeSession?.lastAction?.projectId;
    const sessionId = activeSession?.lastAction?.autopilotSessionId;
    if (!projectId || !sessionId) return;

    let active = true;
    const run = async () => {
      try {
        await syncLiveSession(projectId, sessionId);
      } catch (error) {
        if (active) {
          console.error($t("同步自动作战状态失败:"), error);
        }
      }
    };

    void run();
    const timer = window.setInterval(() => {
      void run();
    }, 2000);

    return () => {
      active = false;
      window.clearInterval(timer);
    };
  }, [activeSession?.lastAction?.projectId, activeSession?.lastAction?.autopilotSessionId, activeSessionKey]);

  async function createSession() {
    const { data } = await api.post<PersistedSession>("/api/ai/chat/sessions", { title: $t("新会话"), scope: "home" });
    if (!data?.session_key) return;
    const next: SessionData = mapPersistedSession(data);
    setSessions((prev) => [next, ...prev]);
    setActiveSessionKey(data.session_key);
    await loadPersistedSessionDetail(data.session_key);
  }

  return (
    <Card
      variant="outlined"
      styles={{
        body: { padding: 0, height: "calc(100% - 40px)", minHeight: 0 },
        header: { borderBottom: "1px solid #ededed", padding: "0 16px", minHeight: 58 },
      }}
      title={$t("NEXTASSETS 智能助手")}
      extra={
        <Space size={6}>
          <Badge status={wsConnected ? "processing" : "default"} />
          <Button size="small" type="text" icon={<PlusOutlined />} onClick={() => void createSession()} />
          <Popover
            placement="bottomRight"
            content={
              <Conversations
                items={conversationItems}
                activeKey={activeSessionKey}
                groupable
                onActiveChange={(key) => {
                  const nextKey = String(key);
                  setActiveSessionKey(nextKey);
                  void loadPersistedSessionDetail(nextKey);
                }}
                style={{ width: 320, maxHeight: 360, overflow: "auto" }}
              />
            }
            trigger="click"
          >
            <Button size="small" type="text" icon={<CommentOutlined />} />
          </Popover>
          <Button
            type="text"
            size="small"
            icon={<CloseOutlined />}
            onClick={() => {
              if (setCopilotOpen) setCopilotOpen(false);
            }}
          />
        </Space>
      }
      style={{
        width: copilotOpen ? panelWidth || "100%" : 0,
        height: "100%",
        minHeight: 0,
        transition: "width 0.2s ease",
        overflow: "hidden",
        borderRadius: 18,
        boxShadow: "0 18px 42px rgba(15, 23, 42, 0.08)",
        display: "flex",
        flexDirection: "column",
      }}
    >
      <div style={{ height: "100%", minHeight: 0, padding: 12, display: "flex", flexDirection: "column", gap: 8 }}>
        {aiStatus && !(aiStatus.enabled && aiStatus.configured) && (
          <Alert
            type="info"
            showIcon
            message={$t("AI 助手未启用")}
            description={<span>{$t("在")} <Link to="/settings">{$t("系统设置 · AI 助手")}</Link> {$t("中填写接口地址、API Key 和模型并开启后即可对话。")}</span>}
          />
        )}
        <div style={{ flex: 1, minHeight: 0 }}>
        <AssistantChat
          messages={messages}
          input={input}
          loading={loading}
          height="100%"
          placeholder={$t("直接和 AI 对话...")}
          onInputChange={setInput}
          onSubmit={() => void send()}
        />
        </div>
      </div>
    </Card>
  );
}

export default AICopilot;
