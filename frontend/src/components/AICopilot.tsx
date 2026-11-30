import { useEffect, useMemo, useRef, useState, useCallback } from "react";
import {
  CloseOutlined,
  CommentOutlined,
  PlusOutlined,
  RobotOutlined,
} from "@ant-design/icons";
import type { ConversationItemType } from "@ant-design/x";
import { Conversations } from "@ant-design/x";
import { Button, Card, Popover, Space, Typography, message, Badge } from "antd";
import { api } from "../api";
import AssistantChat from "./AssistantChat";
import { consumeSSEStream } from "../lib/sse";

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
    content: "你好，我是首页 AI 助手。你可以告诉我项目、目标和任务需求，我会协助创建任务、启动扫描并跳转作战台。",
  },
];

function AICopilot({ copilotOpen = true, setCopilotOpen, panelWidth }: AICopilotProps) {
  const [loading, setLoading] = useState(false);
  const [input, setInput] = useState("");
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
        label: s.key === activeSessionKey ? `[当前] ${s.label}` : s.label,
        group: s.group || "今天",
      })),
    [sessions, activeSessionKey]
  );

  const mapPersistedSession = (item: PersistedSession, messages?: ChatMessage[]): SessionData => ({
    key: item.session_key,
    label: item.title || "新会话",
    group: "历史会话",
    messages: messages && messages.length ? messages : INITIAL_MESSAGES,
    thoughts: [],
    lastAction: null,
    wsConnected: false,
  });

  async function loadPersistedSessions(preferredKey?: string) {
    const { data } = await api.get<{ items: PersistedSession[] }>("/api/ai/chat/sessions", { params: { scope: "home" } });
    const items = data.items || [];
    if (items.length === 0) {
      const created = await api.post<PersistedSession>("/api/ai/chat/sessions", { title: "新会话", scope: "home" });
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
            description: payload.thought || payload.message || payload.intent || "AI 正在处理",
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
      name: `AI自动任务_${new Date().toISOString().slice(0, 19).replace("T", "_")}`,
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

  async function executeIntentByText(text: string): Promise<CopilotActionResult | null> {
    const lower = text.toLowerCase();
    if (lower.startsWith("/goto_workbench")) {
      window.location.hash = "";
      window.location.assign("/nodes");
      return null;
    }

    const hasCreateProject = /新建项目|创建项目|new project|create project/.test(lower);
    const hasCreateTask = /新建任务|创建任务|下发任务|开始扫描|run task|create task|扫描/.test(lower);
    const hasImportTask = /导入任务|import task/.test(lower);
    const hasAutopilot = /自动化渗透|渗透测试|自动作战|autopilot|内网|fscan|sqlmap/.test(lower);
    const targetMatch = text.match(/https?:\/\/[^\s]+/i) || text.match(/\b[a-z0-9.-]+\.[a-z]{2,}\b/i);

    const projectIDMatch = text.match(/项目\s*id\s*[:=]?\s*(\d+)/i) || text.match(/project_id\s*[:=]?\s*(\d+)/i);
    let projectId: number | undefined = projectIDMatch ? Number(projectIDMatch[1]) : undefined;
    let projectName = "";
    let taskId: number | undefined;
    let autopilotSessionId: string | undefined;

    if ((hasCreateProject || hasCreateTask) && !projectId) {
      projectName = `AI项目_${Date.now()}`;
      pushThought("规划动作", `准备创建项目：${projectName}`, "loading");
      const projectResp = await api.post("/api/projects", {
        name: projectName,
        description: "由首页 AI 助手自动创建",
      });
      projectId = Number(projectResp.data?.id);
      pushThought("项目创建完成", `项目ID=${projectId}`, "success");
    }

    if (hasImportTask && projectId) {
      const jsonMatch = text.match(/\{[\s\S]*\}/);
      if (jsonMatch) {
        try {
          const imported = JSON.parse(jsonMatch[0]);
          pushThought("导入任务", "检测到JSON任务模板，准备导入", "loading");
          const payload = { ...normalizeTaskPayload(projectId, String(targetMatch?.[0] || "example.com")), ...imported, project_id: projectId };
          const taskResp = await api.post("/api/tasks", payload);
          taskId = Number(taskResp.data?.id);
          pushThought("导入任务成功", `任务ID=${taskId}`, "success");
        } catch (err) {
          pushThought("导入任务失败", "JSON解析失败，已改用默认任务模板", "error");
        }
      }
    }
    if (hasImportTask && !projectId) {
      pushThought("导入任务未执行", "请在指令中携带项目ID，或先让AI创建项目", "error");
    }

    if (hasCreateTask && projectId && !taskId) {
      const target = targetMatch?.[0] || "example.com";
      pushThought("创建扫描任务", `目标=${target}`, "loading");
      const taskResp = await api.post("/api/tasks", normalizeTaskPayload(projectId, target));
      taskId = Number(taskResp.data?.id);
      pushThought("任务创建完成", `任务ID=${taskId}`, "success");

      pushThought("启动任务", `开始运行任务ID=${taskId}`, "loading");
      await api.post(`/api/tasks/${taskId}/run`);
      pushThought("任务已启动", "扫描器开始执行，数据将持续写入数据库", "success");
    }

    if (hasAutopilot && projectId) {
      const target = targetMatch?.[0] || "example.com";
      const builtinTools = normalizeBuiltinToolsFromText(text);
      const sid = `home_auto_${projectId}_${Date.now()}`;
      pushThought("触发自动作战", `session=${sid}，tools=${builtinTools.join(",")}`, "loading");
      const autoResp = await api.post(`/api/projects/${projectId}/agent/autopilot`, {
        session_id: sid,
        goal: "基于已有扫描数据执行自动化渗透并调用平台内置工具",
        initial_target: target,
        task_id: taskId,
        max_rounds: 3,
        agent_roles: ["planner", "executor", "reflector"],
        builtin_tools: builtinTools,
      });
      autopilotSessionId = String(autoResp.data?.session_id || sid);
      pushThought("自动作战已下发", `会话=${autopilotSessionId}`, "success");
    }

    if (!projectId && !taskId && !autopilotSessionId) {
      return null;
    }
    return { projectId, taskId, projectName, autopilotSessionId };
  }

  async function streamAIReply(nextMessages: ChatMessage[]) {
    const sessionKey = activeSessionKey;
    const baseURL = api.defaults.baseURL || "";
    const resp = await fetch(`${baseURL}/api/ai/chat`, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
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
        activeSession?.label === "新会话"
          ? text.slice(0, 20) || "新会话"
          : activeSession?.label,
    });
    setInput("");
    setLoading(true);
    try {
      pushThought("意图识别", "解析用户指令并执行自动化动作", "loading");
      const action = await executeIntentByText(text);
      if (action) {
        updateActiveSession({ lastAction: action });
        pushThought("动作执行成功", "已自动创建项目/任务并启动扫描", "success");
        if (action.autopilotSessionId) {
          const merged = [
            ...((activeSession?.messages || []) as ChatMessage[]),
            {
              role: "assistant" as const,
              content: `已触发自动作战会话：${action.autopilotSessionId}。可前往 AI 作战台查看实时路径与内置工具输出。`,
            },
          ];
          updateActiveSession({ messages: merged });
        }
      } else {
        pushThought("无需自动动作", "转入智能对话分析", "success");
      }
      await streamAIReply(nextMessages);
    } catch (error) {
      console.error("AI 对话失败:", error);
      const cloned = [...(activeSession?.messages || [])];
        const idx = cloned.length - 1;
        if (idx >= 0 && cloned[idx].role === "assistant" && !cloned[idx].content.trim()) {
          cloned[idx] = { ...cloned[idx], content: "处理失败，请重试或换个指令。" };
        }
      updateActiveSession({ messages: cloned });
      pushThought("执行失败", error instanceof Error ? error.message : "未知错误", "error");
      message.error("AI 对话失败");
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
      description: item.summary || item.intent || "AI 正在刷新状态",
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
          console.error("同步自动作战状态失败:", error);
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
    const { data } = await api.post<PersistedSession>("/api/ai/chat/sessions", { title: "新会话", scope: "home" });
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
      title="NEXTASSETS 智能助手"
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
      <div style={{ height: "100%", minHeight: 0, padding: 12 }}>
        <AssistantChat
          messages={messages}
          input={input}
          loading={loading}
          height="100%"
          placeholder="直接和 AI 对话..."
          onInputChange={setInput}
          onSubmit={() => void send()}
        />
      </div>
    </Card>
  );
}

export default AICopilot;
