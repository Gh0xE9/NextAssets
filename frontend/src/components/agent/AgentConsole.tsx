import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { Alert, Button, Drawer, Empty, Input, Popconfirm, Space, Spin, Tag, Tooltip, Typography, message } from "antd";
import {
  CheckCircleOutlined,
  CloseCircleOutlined,
  DeleteOutlined,
  DownOutlined,
  ExclamationCircleOutlined,
  KeyOutlined,
  LoadingOutlined,
  LockOutlined,
  MenuOutlined,
  MessageOutlined,
  PlusOutlined,
  RightOutlined,
  RobotOutlined,
  SendOutlined,
  SettingOutlined,
  StopOutlined,
  ToolOutlined,
} from "@ant-design/icons";
import ReactMarkdown from "react-markdown";
import remarkGfm from "remark-gfm";
import { Link } from "react-router-dom";
import { agentApi, streamAgent, type AgentAction, type AgentEvent, type AgentItem, type AgentSession, type AgentStatus, type AgentStep } from "../../api/agent";
import { reportError } from "../../api/client";
import { $t, $td, lang } from "../../i18n";
import "./agent.css";

const { Text, Title, Paragraph } = Typography;

const REASON: Record<string, string> = {
  billable: $t("该操作会创建或保留按量计费的云资源,可能产生费用。"),
  destructive: $t("该操作会删除或终止资源,执行后无法撤销。"),
  privilege: $t("该操作会修改用户、角色或权限。"),
  settings: $t("该操作会修改平台配置。"),
  unstated_targets: $t("参数里包含你在对话中没有提到的扫描目标,请核对。"),
};

const STATUS: Record<string, { color: string; text: string; icon?: React.ReactNode }> = {
  running: { color: "processing", text: $t("执行中"), icon: <LoadingOutlined /> },
  ok: { color: "success", text: $t("完成"), icon: <CheckCircleOutlined /> },
  configured: { color: "success", text: $t("已配置"), icon: <LockOutlined /> },
  error: { color: "error", text: $t("失败"), icon: <CloseCircleOutlined /> },
  denied: { color: "warning", text: $t("无权限"), icon: <ExclamationCircleOutlined /> },
  pending: { color: "blue", text: $t("等待你处理") },
  cancelled: { color: "default", text: $t("已取消") },
};

function noticeText(code: string): { text: string; level: "info" | "warning" | "error" } {
  switch (code) {
    case "secret_scrubbed":
      return { text: $t("检测到疑似密钥,已在发送给模型前移除。请通过安全输入卡片提交密钥。"), level: "warning" };
    case "max_steps":
      return { text: $t("已达到单轮最多工具步数,可以继续对话让 AI 接着做。"), level: "info" };
    case "ai_disabled":
      return { text: $t("AI 助手未启用,请在系统设置 → AI 助手中开启。"), level: "warning" };
    case "ai_not_configured":
      return { text: $t("AI 助手尚未配置模型,请在系统设置 → AI 助手中填写。"), level: "warning" };
    case "stopped":
      return { text: $t("已停止生成。"), level: "info" };
    default:
      return { text: $td(code), level: "error" };
  }
}

const EXAMPLES = [
  $t("列出我的项目和最近的扫描任务"),
  $t("帮我对 <目标> 做全量扫描,并每周一凌晨复扫"),
  $t("帮我接入腾讯云并下发 2 台扫描节点"),
  $t("汇总最近发现的高危漏洞和受影响资产"),
  $t("帮我配置钉钉通知,任务完成和发现风险时推送"),
  $t("查看当前在线节点和负载"),
];

function ConfirmCard({ action, busy, onDecide }: { action: AgentAction; busy: boolean; onDecide: (d: "approve" | "reject") => void }) {
  const danger = action.reason === "destructive" || action.reason === "billable";
  return (
    <div className={`agent-card${danger ? " danger" : ""}`}>
      <div className="agent-card-title">
        <ExclamationCircleOutlined style={{ color: danger ? "#dc2626" : "#1d4ed8" }} />
        {$t("需要你确认:{0}", action.title ? $td(action.title) : action.tool)}
      </div>
      <Paragraph style={{ marginBottom: 6, color: "var(--na-text-2)" }}>{REASON[action.reason || ""] || $t("该操作需要你确认后才会执行。")}</Paragraph>
      {action.targets && action.targets.length > 0 && (
        <Paragraph style={{ marginBottom: 6 }}>
          {$t("未在对话中出现的目标:")}
          {action.targets.map((t) => (
            <Tag key={t} color="orange" style={{ marginLeft: 4 }}>
              {t}
            </Tag>
          ))}
        </Paragraph>
      )}
      {action.args && (
        <pre style={{ margin: "0 0 10px", whiteSpace: "pre-wrap", wordBreak: "break-all", fontSize: 12, background: "var(--na-bg-subtle)", border: "1px solid var(--na-border)", borderRadius: 6, padding: "6px 8px", color: "var(--na-text)" }}>
          {action.tool} {action.args}
        </pre>
      )}
      <Space>
        <Button type="primary" danger={danger} loading={busy} onClick={() => onDecide("approve")}>
          {$t("确认执行")}
        </Button>
        <Button disabled={busy} onClick={() => onDecide("reject")}>
          {$t("取消")}
        </Button>
      </Space>
    </div>
  );
}

function SecretCard({ action, busy, onSubmit, onCancel }: { action: AgentAction; busy: boolean; onSubmit: (v: Record<string, string>) => void; onCancel: () => void }) {
  const [values, setValues] = useState<Record<string, string>>({});
  const form = action.form;
  if (!form) return null;
  const title = lang === "en" ? form.title_en : form.title_zh;
  const ready = form.fields.every((f) => !f.required || (values[f.key] || "").trim() !== "");
  const submit = () => {
    const v = { ...values };
    setValues({});
    onSubmit(v);
  };
  return (
    <div className="agent-card">
      <div className="agent-card-title">
        <KeyOutlined style={{ color: "#1d4ed8" }} />
        {title}
      </div>
      {action.note && <Paragraph style={{ marginBottom: 6, color: "var(--na-text-2)" }}>{action.note}</Paragraph>}
      <Paragraph type="secondary" style={{ marginBottom: 10, fontSize: 12 }}>
        <LockOutlined /> {$t("直接提交到平台并加密保存,不会发送给大模型,也不会出现在聊天记录或日志中。")}
      </Paragraph>
      <Space orientation="vertical" style={{ width: "100%" }} size={8}>
        {form.fields.map((f) => (
          <div key={f.key}>
            <Text style={{ fontSize: 12, color: "var(--na-text-2)" }}>
              {lang === "en" ? f.label_en : f.label_zh}
              {f.required ? " *" : ""}
            </Text>
            {f.secret ? (
              <Input.Password
                autoComplete="new-password"
                placeholder={f.placeholder}
                value={values[f.key] || ""}
                onChange={(e) => setValues((p) => ({ ...p, [f.key]: e.target.value }))}
                visibilityToggle={false}
              />
            ) : (
              <Input autoComplete="off" placeholder={f.placeholder} value={values[f.key] || ""} onChange={(e) => setValues((p) => ({ ...p, [f.key]: e.target.value }))} />
            )}
          </div>
        ))}
      </Space>
      <Space style={{ marginTop: 12 }}>
        <Button type="primary" icon={<LockOutlined />} disabled={!ready} loading={busy} onClick={submit}>
          {$t("安全提交")}
        </Button>
        <Button disabled={busy} onClick={onCancel}>
          {$t("取消")}
        </Button>
      </Space>
    </div>
  );
}

function StepRow({
  step,
  reveal,
  busy,
  onDecide,
  onSubmit,
}: {
  step: AgentStep;
  reveal?: Record<string, string>;
  busy: boolean;
  onDecide: (a: AgentAction, d: "approve" | "reject") => void;
  onSubmit: (a: AgentAction, v: Record<string, string> | null) => void;
}) {
  const [open, setOpen] = useState(false);
  const st = STATUS[step.status] || { color: "default", text: step.status };
  const pending = step.status === "pending" && step.action && step.action.state === "pending";
  const label = step.tool === "request_secret_input" ? $t("安全输入") : step.tool;
  return (
    <div className="agent-step">
      <div className="agent-step-head" onClick={() => setOpen((v) => !v)}>
        {open ? <DownOutlined style={{ fontSize: 10, color: "#94a3b8" }} /> : <RightOutlined style={{ fontSize: 10, color: "#94a3b8" }} />}
        <ToolOutlined style={{ color: "#64748b" }} />
        <span className="agent-step-tool">{label}</span>
        <Tooltip title={step.args}>
          <span className="agent-step-args">{step.args}</span>
        </Tooltip>
        <Tag color={st.color} icon={st.icon} style={{ marginInlineEnd: 0 }}>
          {st.text}
        </Tag>
      </div>
      {open && (
        <div className="agent-step-body">
          <Space orientation="vertical" size={4} style={{ width: "100%" }}>
            {step.title && (
              <Text type="secondary" style={{ fontSize: 12 }}>
                {$td(step.title)}
                {step.read_only ? ` · ${$t("只读")}` : ""}
              </Text>
            )}
            {step.args && <pre>{step.args}</pre>}
            {step.result && (
              <Text style={{ fontSize: 12 }}>
                {$t("结果:")}
                {$td(step.result)}
              </Text>
            )}
          </Space>
        </div>
      )}
      {reveal && Object.keys(reveal).length > 0 && (
        <div className="agent-step-body">
          <Alert
            type="warning"
            showIcon
            title={$t("一次性凭据,只在本页显示一次,未发送给大模型。请立即复制保存。")}
            description={
              <Space orientation="vertical" size={2}>
                {Object.entries(reveal).map(([k, v]) => (
                  <Text key={k} copyable={{ text: v }} code>
                    {k}: {v}
                  </Text>
                ))}
              </Space>
            }
          />
        </div>
      )}
      {pending && step.action!.kind === "confirm" && <ConfirmCard action={step.action!} busy={busy} onDecide={(d) => onDecide(step.action!, d)} />}
      {pending && step.action!.kind === "secret" && (
        <SecretCard action={step.action!} busy={busy} onSubmit={(v) => onSubmit(step.action!, v)} onCancel={() => onSubmit(step.action!, null)} />
      )}
    </div>
  );
}

type Props = { compact?: boolean };

export default function AgentConsole({ compact = false }: Props) {
  const [status, setStatus] = useState<AgentStatus | null>(null);
  const [statusLoaded, setStatusLoaded] = useState(false);
  const [sessions, setSessions] = useState<AgentSession[]>([]);
  const [active, setActive] = useState<string>("");
  const [items, setItems] = useState<AgentItem[]>([]);
  const [input, setInput] = useState("");
  const [running, setRunning] = useState(false);
  const [loadingThread, setLoadingThread] = useState(false);
  const [reveals, setReveals] = useState<Record<string, Record<string, string>>>({});
  const [mobileSessionsOpen, setMobileSessionsOpen] = useState(false);
  const abortRef = useRef<AbortController | null>(null);
  const scrollRef = useRef<HTMLDivElement | null>(null);

  useEffect(() => () => {
    abortRef.current?.abort();
  }, []);

  const refreshSessions = useCallback(async () => {
    try {
      const { data } = await agentApi.sessions();
      setSessions(data.items || []);
      return data.items || [];
    } catch {
      return [];
    }
  }, []);

  const loadThread = useCallback(async (key: string) => {
    if (!key) {
      setItems([]);
      return;
    }
    setLoadingThread(true);
    try {
      const { data } = await agentApi.session(key);
      setItems(data.items || []);
    } catch {
      setItems([]);
    } finally {
      setLoadingThread(false);
    }
  }, []);

  useEffect(() => {
    agentApi
      .status()
      .then((r) => setStatus(r.data))
      .catch(() => setStatus(null))
      .finally(() => setStatusLoaded(true));
    void refreshSessions().then((list) => {
      if (list.length) {
        setActive(list[0].session_key);
        void loadThread(list[0].session_key);
      }
    });
  }, [refreshSessions, loadThread]);

  useEffect(() => {
    const el = scrollRef.current;
    if (el) el.scrollTop = el.scrollHeight;
  }, [items]);

  const pendingCard = useMemo(() => items.some((i) => i.kind === "step" && i.step.status === "pending" && i.step.action?.state === "pending"), [items]);

  const onEvent = useCallback((e: AgentEvent) => {
    if (e.type === "session" && e.session) {
      setActive(e.session);
      return;
    }
    if (e.type === "delta" && e.content) {
      setItems((prev) => {
        const last = prev[prev.length - 1];
        if (last && last.kind === "assistant" && last.streaming) {
          return [...prev.slice(0, -1), { ...last, content: last.content + e.content }];
        }
        if (!e.content!.trim()) return prev;
        return [...prev, { kind: "assistant", content: e.content!, streaming: true }];
      });
      return;
    }
    if (e.type === "step" && e.step) {
      const step = e.step;
      if (e.reveal) setReveals((r) => ({ ...r, [step.id]: e.reveal! }));
      setItems((prev) => {
        const closed = prev.map((i) => (i.kind === "assistant" && i.streaming ? { ...i, streaming: false } : i));
        const idx = closed.findIndex((i) => i.kind === "step" && i.step.id === step.id);
        if (idx >= 0) {
          const old = (closed[idx] as { kind: "step"; step: AgentStep }).step;
          const merged: AgentStep = { ...old, ...step, action: step.action ?? (step.status === "pending" ? old.action : undefined) };
          const next = closed.slice();
          next[idx] = { kind: "step", step: merged };
          return next;
        }
        return [...closed, { kind: "step", step }];
      });
      return;
    }
    if (e.type === "notice" || e.type === "error") {
      const n = noticeText(e.content || "");
      setItems((prev) => [...prev, { kind: "notice", content: n.text, level: e.type === "error" && n.level === "error" ? "error" : n.level }]);
    }
  }, []);

  const finishStream = useCallback(() => {
    setItems((prev) => prev.map((i) => (i.kind === "assistant" && i.streaming ? { ...i, streaming: false } : i)));
    setRunning(false);
    abortRef.current = null;
    void refreshSessions();
  }, [refreshSessions]);

  const run = useCallback(
    async (path: "chat" | `actions/${string}`, body: Record<string, unknown>) => {
      const ctrl = new AbortController();
      abortRef.current = ctrl;
      setRunning(true);
      try {
        await streamAgent(path, body, onEvent, ctrl.signal);
      } catch (err) {
        if ((err as Error).name !== "AbortError") {
          message.error($td((err as Error).message));
        } else {
          setItems((prev) => [...prev, { kind: "notice", content: noticeText("stopped").text, level: "info" }]);
        }
      } finally {
        finishStream();
      }
    },
    [onEvent, finishStream]
  );

  const send = useCallback(
    async (text?: string) => {
      const msg = (text ?? input).trim();
      if (!msg || running) return;
      setInput("");
      setItems((prev) => [...prev, { kind: "user", content: msg }]);
      await run("chat", { session_key: active, message: msg });
    },
    [input, running, active, run]
  );

  const decide = useCallback(
    async (a: AgentAction, d: "approve" | "reject") => {
      await run(`actions/${a.id}`, { decision: d });
      if (active) void loadThread(active);
    },
    [run, active, loadThread]
  );

  const submitSecret = useCallback(
    async (a: AgentAction, v: Record<string, string> | null) => {
      await run(`actions/${a.id}`, v ? { decision: "submit", values: v } : { decision: "cancel" });
      if (active) void loadThread(active);
    },
    [run, active, loadThread]
  );

  const stop = () => abortRef.current?.abort();

  const newChat = () => {
    if (running) return;
    setActive("");
    setItems([]);
    setReveals({});
  };

  const pick = (key: string) => {
    if (running || key === active) return;
    setActive(key);
    setReveals({});
    void loadThread(key);
  };

  const remove = async (key: string) => {
    try {
      await agentApi.deleteSession(key);
      if (key === active) newChat();
      void refreshSessions();
    } catch (err) {
      reportError(err);
    }
  };

  const notReady = statusLoaded && (!status || !status.enabled || !status.configured);

  const setup = (
    <div className="agent-empty">
      <RobotOutlined style={{ fontSize: 36, color: "#1d4ed8" }} />
      <Title level={4} style={{ marginTop: 12 }}>
        {$t("AI 助手还没有接入大模型")}
      </Title>
      <Paragraph type="secondary">
        {$t("在系统设置 → AI 助手中选择模型服务商,填写 API Base、API Key 和模型(需支持函数调用),打开「启用 AI 助手」并保存,然后点击「测试连接」。")}
      </Paragraph>
      {status?.is_admin !== false ? (
        <Link to="/settings?tab=ai">
          <Button type="primary" icon={<SettingOutlined />}>
            {$t("前往配置")}
          </Button>
        </Link>
      ) : (
        <Text type="secondary">{$t("请联系管理员完成配置。")}</Text>
      )}
    </div>
  );

  const empty = (
    <div className="agent-empty">
      <RobotOutlined style={{ fontSize: 36, color: "#1d4ed8" }} />
      <Title level={4} style={{ marginTop: 12, marginBottom: 4 }}>
        {$t("用一句话交代任务,AI 帮你操作平台")}
      </Title>
      <Paragraph type="secondary" style={{ marginBottom: 0 }}>
        {status?.can_write
          ? $t("AI 按你的账号权限调用平台接口。计费、删除和权限类操作会先请你确认;需要密钥时会弹出安全输入卡片。")
          : $t("当前账号为只读,AI 只能查询数据,不会修改任何内容。")}
      </Paragraph>
      <div className="agent-examples">
        {EXAMPLES.map((ex) => (
          <div key={ex} className="agent-example" onClick={() => setInput(ex)}>
            <MessageOutlined style={{ marginRight: 6, color: "#94a3b8" }} />
            {ex}
          </div>
        ))}
      </div>
    </div>
  );

  const sessionListContent = (
    <>
      <div className="agent-sidebar-head">
        <Button block icon={<PlusOutlined />} onClick={() => { newChat(); setMobileSessionsOpen(false); }} disabled={running}>
          {$t("新对话")}
        </Button>
      </div>
      <div className="agent-sidebar-list">
        {sessions.length === 0 ? (
          <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无对话")} />
        ) : (
          sessions.map((s) => (
            <div key={s.session_key} className={`agent-conv${s.session_key === active ? " active" : ""}`} onClick={() => { pick(s.session_key); setMobileSessionsOpen(false); }}>
              <MessageOutlined style={{ color: "var(--na-text-3)" }} />
              <Tooltip title={s.title} placement="right">
                <span className="agent-conv-title">{s.title === "New chat" ? $t("新对话") : s.title}</span>
              </Tooltip>
              <Popconfirm title={$t("删除这个对话?")} onConfirm={(e) => { e?.stopPropagation(); void remove(s.session_key); }} onCancel={(e) => e?.stopPropagation()}>
                <Button className="agent-conv-del" type="text" size="small" icon={<DeleteOutlined />} onClick={(e) => e.stopPropagation()} />
              </Popconfirm>
            </div>
          ))
        )}
      </div>
    </>
  );

  return (
    <div className={`agent-console${compact ? " compact" : ""}`}>
      <div className="agent-sidebar">
        {sessionListContent}
      </div>
      {!compact && (
        <Drawer
          placement="left"
          size="default"
          styles={{ body: { padding: 0, display: "flex", flexDirection: "column" }, wrapper: { width: 272 } }}
          title={$t("历史对话")}
          open={mobileSessionsOpen}
          onClose={() => setMobileSessionsOpen(false)}
        >
          {sessionListContent}
        </Drawer>
      )}
      <div className="agent-main">
        <div className="agent-main-head">
          <Space size={8}>
            {!compact && (
              <Button
                className="agent-mobile-menu-btn"
                type="text"
                size="small"
                icon={<MenuOutlined />}
                onClick={() => setMobileSessionsOpen(true)}
                aria-label={$t("历史对话")}
              />
            )}
            <RobotOutlined style={{ color: "var(--na-primary)" }} />
            <Text strong>{$t("AI 助手")}</Text>
            {status?.model && <Tag>{status.model}</Tag>}
            {status && !status.can_write && <Tag color="gold">{$t("只读")}</Tag>}
          </Space>
          <Space size={4}>
            {compact && (
              <Button size="small" icon={<PlusOutlined />} onClick={newChat} disabled={running}>
                {$t("新对话")}
              </Button>
            )}
            {status && (
              <Text type="secondary" style={{ fontSize: 12 }}>
                {$t("可用工具 {0} 个", status.tools)}
              </Text>
            )}
          </Space>
        </div>
        <div className="agent-scroll" ref={scrollRef}>
          {!statusLoaded || loadingThread ? (
            <div style={{ textAlign: "center", paddingTop: 48 }}>
              <Spin />
            </div>
          ) : notReady ? (
            setup
          ) : items.length === 0 ? (
            empty
          ) : (
            <div className="agent-thread">
              {items.map((it, i) => {
                if (it.kind === "user")
                  return (
                    <div key={i} className="agent-msg user">
                      <div className="agent-bubble">{it.content}</div>
                    </div>
                  );
                if (it.kind === "assistant")
                  return (
                    <div key={i} className="agent-msg assistant">
                      <div className="agent-bubble na-markdown">
                        <ReactMarkdown remarkPlugins={[remarkGfm]}>{it.content}</ReactMarkdown>
                      </div>
                    </div>
                  );
                if (it.kind === "notice") return <Alert key={i} type={it.level || "info"} showIcon title={it.content} />;
                return <StepRow key={it.step.id} step={it.step} reveal={reveals[it.step.id]} busy={running} onDecide={decide} onSubmit={submitSecret} />;
              })}
              {running && !(items[items.length - 1]?.kind === "assistant") && (
                <div className="agent-msg assistant">
                  <div className="agent-bubble">
                    <Spin size="small" /> <Text type="secondary">{$t("思考中…")}</Text>
                  </div>
                </div>
              )}
            </div>
          )}
        </div>
        <div className="agent-composer">
          <div className="agent-composer-inner">
            <Input.TextArea
              value={input}
              onChange={(e) => setInput(e.target.value)}
              onPressEnter={(e) => {
                if (!e.shiftKey && !e.nativeEvent.isComposing) {
                  e.preventDefault();
                  void send();
                }
              }}
              autoSize={{ minRows: 1, maxRows: 5 }}
              placeholder={pendingCard ? $t("请先处理上方的卡片") : $t("描述你要完成的操作,Enter 发送,Shift+Enter 换行")}
              disabled={notReady || pendingCard}
            />
            {running ? (
              <Button danger icon={<StopOutlined />} onClick={stop}>
                {$t("停止")}
              </Button>
            ) : (
              <Button type="primary" icon={<SendOutlined />} onClick={() => void send()} disabled={!input.trim() || notReady || pendingCard}>
                {$t("发送")}
              </Button>
            )}
          </div>
        </div>
      </div>
    </div>
  );
}
