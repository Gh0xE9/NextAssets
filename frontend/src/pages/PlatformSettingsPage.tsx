import { useCallback, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Form,
  Input,
  InputNumber,
  Popconfirm,
  Row,
  Select,
  Skeleton,
  Space,
  Switch,
  Tabs,
  Tag,
  Typography,
  message,
} from "antd";
import {
  BellOutlined, TeamOutlined, SafetyCertificateOutlined,
  CloudOutlined,
  SyncOutlined,
  CloudServerOutlined,
  CloudDownloadOutlined,
  RobotOutlined,
  ReloadOutlined,
  SaveOutlined,
  SettingOutlined,
  ThunderboltOutlined,
  EllipsisOutlined,
  KeyOutlined,
  ApiOutlined,
  AuditOutlined,
  ApartmentOutlined,
} from "@ant-design/icons";
import { Link, useSearchParams } from "react-router-dom";
import AIAuditPanel from "../components/agent/AIAuditPanel";
import PageHeader from "../components/PageHeader";
import { api, reportError } from "../api";
import { testIntelProvider, type IntelProvider } from "../api/intel";
import { listProjectsV1, type CloudAccount, type DistProject } from "../api/dist";
import CloudAccountsPanel from "../components/CloudAccountsPanel";
import { useAuth } from "../auth/AuthProvider";
import ChangePasswordModal from "../components/ChangePasswordModal";
import UsersPanel from "../components/UsersPanel";
import MCPTokensPanel from "../components/MCPTokensPanel";
import { usePerm } from "../hooks/usePerm";

import { $t, $td } from "../i18n";
const { Text, Paragraph, Title } = Typography;

type SettingsMap = Record<string, string>;

interface FieldDef {
  key: string;
  label: string;
  group: string;
  type?: "text" | "secret" | "number" | "switch" | "multi" | "select";
  options?: { value: string; label: string }[];
  placeholder?: string;
  extra?: string;
  min?: number;
  max?: number;
}

const FIELD_DEFS: FieldDef[] = [
  
  { key: "cloud.region", label: $t("默认区域"), group: "cloud", placeholder: "ap-guangzhou", extra: $t("账号未单独填写区域时作为后备默认值") },
  { key: "cloud.instance_type", label: $t("实例规格"), group: "cloud", placeholder: "S5.MEDIUM4" },
  { key: "cloud.image_id", label: $t("镜像 ID"), group: "cloud", placeholder: "img-l8ogq96v" },
  { key: "cloud.vpc_id", label: "VPC ID", group: "cloud", placeholder: $t("vpc-xxxxxx(可选)") },
  { key: "cloud.security_group_id", label: $t("安全组 ID"), group: "cloud", placeholder: $t("sg-xxxxxx(可选)") },
  
  {
    key: "scanner.image",
    label: $t("扫描节点镜像"),
    group: "scanner",
    placeholder: "nextassets-scanner:latest",
    extra: $t("docker compose build 后本地镜像名为 nextassets-scanner:latest;远程节点需先推送到可访问的镜像仓库"),
  },
  {
    key: "platform.public_nats_url",
    label: $t("节点接入地址 (NATS)"),
    group: "scanner",
    placeholder: "nats://203.0.113.10:14222",
    extra: $t("扫描节点连接平台使用的地址;生成节点部署命令和云节点开通时使用"),
  },
  {
    key: "scanner.image_url",
    label: $t("扫描器镜像下载地址"),
    group: "scanner",
    type: "secret",
    placeholder: "https://example-bucket.cos.ap-guangzhou.myqcloud.com/nextassets-scanner.tar.gz",
    extra: $t("云节点开机后从该地址下载 docker save 导出的镜像包并加载;留空则从镜像仓库拉取"),
  },
  
  { key: "ai.enabled", label: $t("启用 AI 助手"), group: "ai", type: "switch", extra: $t("开启后 AI 助手将调用下方配置的模型") },
  {
    key: "ai.provider",
    label: $t("模型服务商"),
    group: "ai",
    type: "select",
    options: [
      { value: "openai_compatible", label: $t("OpenAI 兼容接口(自定义)") },
      { value: "openai", label: "OpenAI" },
      { value: "deepseek", label: "DeepSeek" },
      { value: "ollama", label: $t("Ollama(本机)") },
    ],
    extra: $t("均使用 OpenAI Chat Completions 协议,模型需支持函数调用(tools)"),
  },
  { key: "ai.api_base", label: "API Base", group: "ai", placeholder: "https://api.openai.com/v1", extra: $t("OpenAI 兼容接口地址(含 /v1),必须为 https;本机模型可用 http://localhost") },
  { key: "ai.api_key", label: "API Key", group: "ai", type: "secret", placeholder: "sk-...", extra: $t("加密存储,保存后不再显示") },
  { key: "ai.model", label: $t("模型"), group: "ai", placeholder: "gpt-4o-mini" },
  { key: "ai.max_steps", label: $t("单轮最多工具步数"), group: "ai", type: "number", placeholder: "12", min: 1, max: 30, extra: $t("AI 在一次回复中最多连续调用的工具次数") },
  
  { key: "scan.default_ports", label: $t("默认端口"), group: "scan", placeholder: $t("留空使用内置 Web 端口集"), extra: $t("新建任务时的默认端口,例如 80,443,8000-9000") },
  { key: "scan.default_threads", label: $t("默认并发线程"), group: "scan", type: "number", placeholder: "200", min: 1, max: 2000 },
  { key: "scan.default_timeout", label: $t("默认超时(秒)"), group: "scan", type: "number", placeholder: "3600", min: 0, max: 604800, extra: $t("0 表示不限时") },
  { key: "scan.default_screenshot", label: $t("默认网站截图"), group: "scan", type: "switch", extra: $t("需要扫描节点安装 Chromium") },
  { key: "scan.retry_max", label: $t("失败自动重试次数"), group: "scan", type: "number", placeholder: "2", min: 0, max: 10, extra: $t("任务失败后从断点自动重试的次数,0 表示不重试") },
  { key: "scan.retry_backoff_sec", label: $t("重试退避(秒)"), group: "scan", type: "number", placeholder: "30", min: 5, max: 3600, extra: $t("第 n 次重试等待 退避 × 2^(n-1) 秒,最长 1 小时") },
  { key: "notify.enabled", label: $t("启用通知"), group: "notify", type: "switch", extra: $t("任务完成或失败、节点离线、新发现风险、证书到期、高危端口以及资产变化都会推送到已配置的渠道。通知正文不会包含密钥或口令。") },
  {
    key: "notify.lang",
    label: $t("通知语言"),
    group: "notify",
    type: "select",
    options: [
      { value: "zh", label: "中文" },
      { value: "en", label: "English" },
    ],
    extra: $t("钉钉 / 飞书 / 企业微信 / Webhook 推送内容使用的语言"),
  },
  {
    key: "notify.events",
    label: $t("通知事件"),
    group: "notify",
    type: "multi",
    options: [
      { value: "new_port", label: $t("新增端口") },
      { value: "offline", label: $t("资产下线") },
      { value: "online", label: $t("资产恢复") },
      { value: "title_change", label: $t("标题变化") },
      { value: "task_completed", label: $t("任务完成") },
      { value: "task_failed", label: $t("任务失败") },
      { value: "node_offline", label: $t("节点离线") },
      { value: "new_vuln", label: $t("新发现风险") },
      { value: "cert_expiry", label: $t("证书即将过期") },
      { value: "critical_port", label: $t("高危端口暴露") },
    ],
  },
  { key: "notify.dingtalk_webhook", label: $t("钉钉机器人 Webhook"), group: "notify", type: "secret", placeholder: "https://oapi.dingtalk.com/robot/send?access_token=..." },
  { key: "notify.dingtalk_secret", label: $t("钉钉加签密钥"), group: "notify", type: "secret", placeholder: "SEC...", extra: $t("机器人安全设置选择「加签」时填写") },
  { key: "notify.feishu_webhook", label: $t("飞书机器人 Webhook"), group: "notify", type: "secret", placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..." },
  { key: "notify.feishu_secret", label: $t("飞书签名密钥"), group: "notify", type: "secret", extra: $t("机器人安全设置开启「签名校验」时填写") },
  { key: "notify.wecom_webhook", label: $t("企业微信机器人 Webhook"), group: "notify", type: "secret", placeholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..." },
  { key: "notify.webhook_url", label: $t("通用 Webhook 地址"), group: "notify", type: "secret", placeholder: "https://example.internal/hooks/nextassets", extra: "POST JSON:event / project / task_id / changes[]" },
  { key: "notify.webhook_secret", label: $t("通用 Webhook 签名密钥"), group: "notify", type: "secret", extra: $t("设置后请求头带 X-NextAssets-Signature: sha256=HMAC(密钥, 时间戳.body)") },
  { key: "watch.enabled", label: $t("启用暴露监测"), group: "watch", type: "switch", extra: $t("根据已采集的资产清单检查证书到期和受监视端口，不会对公网发起新的探测") },
  { key: "watch.interval_min", label: $t("评估间隔(分钟)"), group: "watch", type: "number", placeholder: "60", min: 15, max: 1440 },
  { key: "watch.cert_windows", label: $t("证书提醒窗口(天)"), group: "watch", placeholder: "30,14,7", extra: $t("进入更短窗口时才会再次告警，例如 30、14、7") },
  { key: "watch.critical_ports", label: $t("监视端口"), group: "watch", placeholder: "22,3389,445,6379", extra: $t("已知资产上这些端口处于开放状态时告警") },
  { key: "watch.alert_cooldown_hours", label: $t("告警冷却(小时)"), group: "watch", type: "number", placeholder: "24", min: 1, max: 720, extra: $t("同一发现在冷却期内不会重复推送") },
  
  { key: "aws.include_private", label: $t("包含私有 IP"), group: "aws", type: "switch", extra: $t("没有公网 IP 的实例按私有 IP 导入") },
  { key: "scan.auto_resume", label: $t("中断自动续扫"), group: "scan", type: "switch", extra: $t("节点离线或重启导致任务中断时,自动从断点续扫到在线节点") },
  { key: "recon.fofa_email", label: $t("FOFA 邮箱"), group: "recon", placeholder: "you@example.com", extra: $t("官方 FOFA API 账号邮箱") },
  { key: "recon.fofa_key", label: $t("FOFA API Key"), group: "recon", type: "secret", placeholder: "******" },
  { key: "recon.hunter_key", label: $t("Hunter API Key"), group: "recon", type: "secret", placeholder: "******", extra: $t("奇安信 Hunter OpenAPI") },
  { key: "recon.quake_key", label: $t("Quake Token"), group: "recon", type: "secret", placeholder: "******", extra: $t("360 Quake X-QuakeToken") },
  { key: "intel.provider", label: $t("数据源"), group: "intel", type: "select", options: [
    { value: "qichacha", label: $t("企查查") },
    { value: "tianyancha", label: $t("天眼查") },
  ], extra: $t("企业情报页使用哪家数据源做备案查询与股权穿透") },
  { key: "intel.qcc_key", label: $t("企查查 AppKey"), group: "intel", type: "secret", placeholder: "******", extra: $t("企查查开放平台「账号安全」页的 AppKey") },
  { key: "intel.qcc_secret_key", label: $t("企查查 SecretKey"), group: "intel", type: "secret", placeholder: "******", extra: $t("与 AppKey 配对，用于计算请求签名；接口按次计费") },
  { key: "intel.tyc_token", label: $t("天眼查 Token"), group: "intel", type: "secret", placeholder: "******", extra: $t("天眼查开放平台的 Authorization Token；接口按次计费") },
];

const GROUP_META: Record<string, { label: string; icon: ReactNode; desc: string }> = {
  aws: { label: "AWS", icon: <CloudOutlined />, desc: $t("保存一个或多个 AWS 账号,用于开通扫描节点,或只读同步 EC2 实例与弹性 IP 到资产中心。凭证按密钥加密存储,接口不回显。") },
  cloud: { label: $t("云节点"), icon: <CloudServerOutlined />, desc: $t("保存一个或多个腾讯云账号,并设置开通节点时的默认规格。在「分布式节点」页选择要用的账号进行下发。") },
  scanner: { label: $t("扫描节点"), icon: <SettingOutlined />, desc: $t("扫描节点镜像与接入地址,用于生成节点部署命令。") },
  ai: { label: $t("AI 助手"), icon: <RobotOutlined />, desc: $t("接入支持函数调用的大模型后,AI 助手可以按你的权限直接操作平台:创建项目和扫描任务、配置定时复扫、接入云账号和下发节点等。计费或删除类操作会先请你确认,密钥通过安全输入卡片提交,不会发送给模型。") },
  notify: { label: $t("通知"), icon: <BellOutlined />, desc: $t("把任务、节点、风险和监测事件推送到钉钉、飞书、企业微信或通用 Webhook。已配置的渠道可以单独测试。Webhook 地址含令牌,按密钥加密存储。") },
  scan: { label: $t("默认扫描参数"), icon: <ThunderboltOutlined />, desc: $t("新建任务向导会以这些值作为初始参数。") },
  recon: { label: $t("被动测绘"), icon: <CloudDownloadOutlined />, desc: $t("配置 FOFA / Hunter / Quake 官方 API 凭证，用于被动测绘拉取。密钥加密存储，接口不回显。") },
  watch: { label: $t("暴露监测"), icon: <SafetyCertificateOutlined />, desc: $t("检查已知资产的证书到期时间和受监视的开放端口。评估结果在「暴露监测」页查看，告警走通知渠道。") },
  intel: { label: $t("企业情报"), icon: <ApartmentOutlined />, desc: $t("接入企查查或天眼查开放平台后，可在「企业情报」页查询 ICP 备案并拉取企业备案域名，以及查看股权穿透图。凭证加密存储、接口不回显；数据源按查询次数计费，同一关键字 24 小时内走本地缓存。") },
};

// Base URL and model defaults from each vendor's OpenAI-compatible API docs.
const AI_PRESETS: Record<string, { base: string; model: string }> = {
  openai: { base: "https://api.openai.com/v1", model: "gpt-4o-mini" },
  deepseek: { base: "https://api.deepseek.com/v1", model: "deepseek-chat" },
  ollama: { base: "http://localhost:11434/v1", model: "qwen2.5:7b" },
};

const GROUP_KEYS = ["scan", "recon", "intel", "notify", "watch", "scanner", "cloud", "aws", "ai"];

interface AWSSyncResult {
  found: number;
  created: number;
  updated: number;
  regions: { region: string; instances: number; eips: number; error?: string }[];
}

function toFormValue(def: FieldDef | undefined, raw: string | undefined) {
  if (!def) return raw ?? "";
  if (def.type === "switch") return raw === "true";
  if (def.type === "number") return raw === undefined || raw === "" ? undefined : Number(raw);
  if (def.type === "secret") return "";
  if (def.type === "multi") return (raw ?? "").split(",").map((x) => x.trim()).filter(Boolean);
  return raw ?? "";
}

function toApiValue(def: FieldDef | undefined, v: unknown): string | undefined {
  if (def?.type === "switch") return v ? "true" : "false";
  if (v === undefined || v === null) return undefined;
  if (Array.isArray(v)) return v.join(",");
  if (typeof v === "number") return Number.isNaN(v) ? undefined : String(v);
  return String(v).trim();
}

function PlatformSettingsPage() {
  const [form] = Form.useForm();
  const [searchParams, setSearchParams] = useSearchParams();
  const [settings, setSettings] = useState<SettingsMap>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const activeTab = searchParams.get("tab") || "scan";
  const setActiveTab = (tab: string) => setSearchParams({ tab }, { replace: true });
  const [pwOpen, setPwOpen] = useState(false);
  const { session } = useAuth();
  const perm = usePerm();

  const applyToForm = useCallback(
    (data: SettingsMap) => {
      const values: Record<string, unknown> = {};
      Object.keys(data).forEach((k) => {
        values[k] = toFormValue(FIELD_DEFS.find((f) => f.key === k), data[k]);
      });
      form.resetFields();
      form.setFieldsValue(values);
    },
    [form]
  );

  const loadSettings = useCallback(async () => {
    try {
      setLoading(true);
      setLoadError(null);
      const res = await api.get<SettingsMap>("/api/v1/settings", { headers: { "X-Silent": "1" } });
      const data = res.data && typeof res.data === "object" ? res.data : {};
      setSettings(data);
      applyToForm(data);
    } catch (err) {
      const e = err as { response?: { data?: { error?: string } } };
      setLoadError($td(e.response?.data?.error ?? $t("加载系统设置失败")));
    } finally {
      setLoading(false);
    }
  }, [applyToForm]);

  useEffect(() => {
    void loadSettings();
  }, [loadSettings]);

  const [testingAI, setTestingAI] = useState(false);

  
  const [testingAWS, setTestingAWS] = useState(false);
  const [syncingAWS, setSyncingAWS] = useState(false);
  const [awsProject, setAwsProject] = useState<number | undefined>();
  const [awsAccountId, setAwsAccountId] = useState<number | undefined>();
  const [awsAccounts, setAwsAccounts] = useState<CloudAccount[]>([]);
  const onAwsAccounts = useCallback((items: CloudAccount[]) => {
    setAwsAccounts(items);
    setAwsAccountId((cur) => {
      if (cur && items.some((a) => a.id === cur)) return cur;
      return items.find((a) => a.configured)?.id ?? items[0]?.id;
    });
  }, []);
  const [projects, setProjects] = useState<DistProject[]>([]);
  const [awsResult, setAwsResult] = useState<AWSSyncResult | null>(null);
  useEffect(() => {
    if (activeTab !== "aws" || projects.length) return;
    listProjectsV1().then((r) => setProjects(r.data.list ?? [])).catch(() => undefined);
  }, [activeTab, projects.length]);
  const testAWS = async () => {
    try {
      setTestingAWS(true);
      const res = await api.post<{ success: boolean; message: string; regions?: string[] }>("/api/v1/cloud/aws/test", { account_id: awsAccountId });
      if (res.data.success) message.success($t("AWS 连接正常,可用区域 {0} 个", res.data.regions?.length ?? 0));
      else message.error($td(res.data.message));
    } catch (err) {
      reportError(err, $t("测试失败"));
    } finally {
      setTestingAWS(false);
    }
  };
  const syncAWS = async () => {
    try {
      setSyncingAWS(true);
      setAwsResult(null);
      const res = await api.post<AWSSyncResult>("/api/v1/cloud/aws/sync", { project_id: awsProject, account_id: awsAccountId }, { timeout: 200000 });
      setAwsResult(res.data);
      message.success($t("同步完成:发现 {0} 个,新增 {1} 个,更新 {2} 个", res.data.found, res.data.created, res.data.updated));
    } catch (err) {
      reportError(err, $t("同步失败"));
    } finally {
      setSyncingAWS(false);
    }
  };
  const testAI = async () => {
    try {
      setTestingAI(true);
      const res = await api.post<{ success: boolean; message: string }>("/api/v1/ai/agent/test", undefined, { timeout: 40000 });
      if (res.data.success) message.success($td(res.data.message));
      else message.error($td(res.data.message));
    } catch (err) {
      reportError(err, $t("测试失败"));
    } finally {
      setTestingAI(false);
    }
  };

  const [testingCh, setTestingCh] = useState<string | null>(null);

  const [testingIntel, setTestingIntel] = useState<string | null>(null);
  const testIntel = async (provider: IntelProvider, label: string) => {
    try {
      setTestingIntel(provider);
      const res = await testIntelProvider(provider);
      if (res.data.ok) message.success($t("{0}:凭证有效 ({1} ms)", label, res.data.latency_ms));
      else message.error(`${label}: ${$td(res.data.message)}`);
    } catch (err) {
      reportError(err, $t("测试失败"));
    } finally {
      setTestingIntel(null);
    }
  };
  const testChannel = async (channel: string, label: string) => {
    try {
      setTestingCh(channel);
      const res = await api.post<{ results: { channel: string; ok: boolean; error?: string }[] }>("/api/v1/notify/test", { channel });
      const r = res.data.results?.[0];
      if (r?.ok) message.success($t("{0}:测试消息已发送", label));
      else message.error(`${label}:${r?.error ?? $t("发送失败")}`);
    } catch (err) {
      reportError(err, $t("测试失败"));
    } finally {
      setTestingCh(null);
    }
  };

  const hiddenSettingKeys = useMemo(
    () => new Set(["cloud.secret_id", "cloud.secret_key", "aws.access_key_id", "aws.secret_access_key", "aws.regions", "aws.endpoint", "cloud.accounts_migrated"]),
    []
  );
  const unknownKeys = useMemo(
    () => Object.keys(settings).filter((k) => !FIELD_DEFS.some((f) => f.key === k) && !hiddenSettingKeys.has(k)).sort(),
    [settings, hiddenSettingKeys]
  );

  const clearSecret = async (key: string) => {
    try {
      setSaving(true);
      const res = await api.put<SettingsMap>("/api/v1/settings", { settings: {}, clear: [key] });
      setSettings(res.data);
      form.setFieldValue(key, "");
      message.success($t("已清除"));
    } catch (err) {
      reportError(err, $t("保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const save = async (clear: string[] = []) => {
    let values: Record<string, unknown>;
    try {
      values = await form.validateFields();
    } catch {
      message.warning($t("请先修正表单中的错误"));
      return;
    }
    const payload: SettingsMap = {};
    Object.entries(values).forEach(([k, v]) => {
      const def = FIELD_DEFS.find((f) => f.key === k);
      const out = toApiValue(def, v);
      if (out === undefined) return;
      if (def?.type === "secret" && out === "") return;
      payload[k] = out;
    });
    try {
      setSaving(true);
      const res = await api.put<SettingsMap>("/api/v1/settings", { settings: payload, clear });
      setSettings(res.data);
      applyToForm(res.data);
      message.success(clear.length ? $t("已清除") : $t("配置已保存"));
    } catch (err) {
      reportError(err, $t("保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const renderField = (def: FieldDef) => {
    const stored = settings[def.key];
    const isSet = def.type === "secret" && Boolean(stored);
    return (
      <Col key={def.key} xs={24} md={12} xl={8}>
        <Form.Item
          name={def.key}
          label={
            <Space size={6}>
              <span>{def.label}</span>
              {def.type === "secret" &&
                (isSet ? <Tag color="success">{$t("已设置")} {stored?.replace(/^\*+/, "****")}</Tag> : <Tag>{$t("未设置")}</Tag>)}
            </Space>
          }
          extra={def.extra}
          valuePropName={def.type === "switch" ? "checked" : "value"}
        >
          {def.type === "secret" ? (
            isSet && perm.canManageSettings ? (
              <Space.Compact style={{ width: "100%" }}>
                <Input.Password
                  disabled={!perm.canManageSettings}
                  placeholder={$t("已设置,留空保持不变")}
                  autoComplete="new-password"
                />
                <Popconfirm title={$t("确定清除 {0}?", def.label)} onConfirm={() => void clearSecret(def.key)}>
                  <Button danger>{$t("清除")}</Button>
                </Popconfirm>
              </Space.Compact>
            ) : (
              <Input.Password
                disabled={!perm.canManageSettings}
                placeholder={isSet ? $t("已设置,留空保持不变") : def.placeholder}
                autoComplete="new-password"
              />
            )
          ) : def.type === "number" ? (
            <InputNumber disabled={!perm.canManageSettings} min={def.min} max={def.max} style={{ width: "100%" }} placeholder={def.placeholder} />
          ) : def.type === "select" ? (
            <Select disabled={!perm.canManageSettings} options={def.options} />
          ) : def.type === "multi" ? (
            <Select disabled={!perm.canManageSettings} mode="multiple" options={def.options} placeholder={$t("选择需要推送的事件")} />
          ) : def.type === "switch" ? (
            <Switch disabled={!perm.canManageSettings} checkedChildren={$t("开")} unCheckedChildren={$t("关")} />
          ) : (
            <Input disabled={!perm.canManageSettings} placeholder={def.placeholder} allowClear />
          )}
        </Form.Item>
      </Col>
    );
  };

  const tabItems = [
    ...GROUP_KEYS.map((group) => ({
      key: group,
      label: (
        <Space>
          {GROUP_META[group].icon}
          <span>{GROUP_META[group].label}</span>
        </Space>
      ),
      children: (
        <div className="settings-pane">
          <Paragraph type="secondary" style={{ marginBottom: 16 }}>
            {GROUP_META[group].desc}
          </Paragraph>
          {group === "cloud" && <CloudAccountsPanel provider="tencent" />}
          {group === "aws" && <CloudAccountsPanel provider="aws" onChange={onAwsAccounts} />}
          {(group === "cloud" || group === "aws") && (
            <Title level={5} className="settings-subtitle">
              {group === "aws" ? $t("同步 EC2 资产") : $t("默认实例设置")}
            </Title>
          )}
          <Row gutter={[24, 4]}>{FIELD_DEFS.filter((f) => f.group === group).map(renderField)}</Row>
          {group === "notify" && perm.canManageSettings && (
            <div className="settings-actions">
              {[
                { ch: "dingtalk", label: $t("钉钉"), key: "notify.dingtalk_webhook" },
                { ch: "feishu", label: $t("飞书"), key: "notify.feishu_webhook" },
                { ch: "wecom", label: $t("企业微信"), key: "notify.wecom_webhook" },
                { ch: "webhook", label: $t("通用 Webhook"), key: "notify.webhook_url" },
              ].map((c) => (
                <Button key={c.ch} disabled={!settings[c.key]} loading={testingCh === c.ch} onClick={() => void testChannel(c.ch, c.label)}>
                  {$t("测试{0}", c.label)}
                </Button>
              ))}
              <Text type="secondary" className="settings-actions-hint">
                {$t("使用已保存的配置发送一条测试消息")}
              </Text>
            </div>
          )}
          {group === "aws" && perm.canManageSettings && (
            <Space orientation="vertical" size={12} style={{ width: "100%" }}>
              <div className="settings-actions">
                <Select
                  style={{ width: 220 }}
                  placeholder={$t("选择 AWS 账号")}
                  value={awsAccountId}
                  onChange={(v) => setAwsAccountId(v)}
                  options={awsAccounts.map((a) => ({ value: a.id, label: a.name }))}
                />
                <Button onClick={() => void testAWS()} loading={testingAWS} disabled={!awsAccountId}>
                  {$t("测试连接")}
                </Button>
                <Select
                  allowClear
                  style={{ width: 220 }}
                  placeholder={$t("导入到项目(可选)")}
                  value={awsProject}
                  onChange={(v) => setAwsProject(v)}
                  options={projects.map((p) => ({ value: p.id, label: p.name }))}
                />
                <Button type="primary" icon={<SyncOutlined />} onClick={() => void syncAWS()} loading={syncingAWS} disabled={!awsAccountId}>
                  {$t("立即同步")}
                </Button>
                <Text type="secondary" className="settings-actions-hint">
                  {$t("使用已保存的配置;同一 IP 与扫描结果合并为同一资产")}
                </Text>
              </div>
              {awsResult && (
                <Alert
                  type={awsResult.regions.some((r) => r.error) ? "warning" : "success"}
                  showIcon
                  title={$t("同步完成:发现 {0} 个,新增 {1} 个,更新 {2} 个", awsResult.found, awsResult.created, awsResult.updated)}
                  description={
                    <Space orientation="vertical" size={2}>
                      {awsResult.regions.map((r) => (
                        <Text key={r.region} type={r.error ? "danger" : undefined}>
                          {r.region}: {r.error ? $td(r.error) : $t("实例 {0} 个,弹性 IP {1} 个", r.instances, r.eips)}
                        </Text>
                      ))}
                    </Space>
                  }
                />
              )}
            </Space>
          )}
          {group === "intel" && perm.canManageSettings && (
            <div className="settings-actions">
              <Button
                disabled={!settings["intel.qcc_key"] || !settings["intel.qcc_secret_key"]}
                loading={testingIntel === "qichacha"}
                onClick={() => void testIntel("qichacha", $t("企查查"))}
              >
                {$t("测试企查查")}
              </Button>
              <Button
                disabled={!settings["intel.tyc_token"]}
                loading={testingIntel === "tianyancha"}
                onClick={() => void testIntel("tianyancha", $t("天眼查"))}
              >
                {$t("测试天眼查")}
              </Button>
              <Link to="/intel">
                <Button type="link" icon={<ApartmentOutlined />}>{$t("打开企业情报")}</Button>
              </Link>
              <Text type="secondary" className="settings-actions-hint">
                {$t("用一个不会命中记录的关键字验证凭证，通常不计费；接口未开通时数据源会返回相应提示")}
              </Text>
            </div>
          )}
          {group === "ai" && perm.canManageSettings && (
            <div className="settings-actions">
              <Button onClick={() => void testAI()} loading={testingAI}>
                {$t("测试连接")}
              </Button>
              <Link to="/assistant">
                <Button type="link" icon={<RobotOutlined />}>{$t("打开 AI 助手")}</Button>
              </Link>
              <Text type="secondary" className="settings-actions-hint">
                {$t("使用已保存的配置发送一次带函数调用的探测请求,不包含平台数据")}
              </Text>
            </div>
          )}
        </div>
      ),
    })),
    {
      key: "security",
      label: (
        <Space>
          <SafetyCertificateOutlined />
          <span>{$t("账号与安全")}</span>
        </Space>
      ),
      children: (
        <div className="settings-pane">
          <Row gutter={[24, 24]}>
            <Col xs={24} lg={12}>
              <Card size="small" title={$t("当前账号")}>
                <Descriptions column={1} size="small">
                  <Descriptions.Item label={$t("用户名")}>{session.username}</Descriptions.Item>
                  <Descriptions.Item label={$t("角色")}>{session.role === "readonly" ? $t("只读") : session.role === "project" ? $t("项目成员") : $t("管理员")}</Descriptions.Item>
                  <Descriptions.Item label={$t("会话")}>{$t("HttpOnly Cookie,12 小时有效")}</Descriptions.Item>
                </Descriptions>
                <Button icon={<KeyOutlined />} onClick={() => setPwOpen(true)} style={{ marginTop: 12 }}>
                  {$t("修改密码")}
                </Button>
              </Card>
            </Col>
            <Col xs={24} lg={12}>
              <Card size="small" title={$t("安全说明")}>
                <ul className="settings-notes">
                  <li>{$t("云凭证只写不读,页面仅显示末 4 位;AI Key 保存后完全不回显。")}</li>
                  <li>{$t("设置环境变量 NEXTASSETS_SECRET_KEY 后,密钥在数据库中加密存储。")}</li>
                  <li>{$t("扫描节点 Token 只在创建或重置时显示一次,平台只保存哈希。")}</li>
                  <li>{$t("节点上报的结果与心跳均需签名校验,非任务所属节点的结果会被丢弃。")}</li>
                </ul>
              </Card>
            </Col>
          </Row>
        </div>
      ),
    },
    {
      key: "mcp",
      label: (
        <Space>
          <ApiOutlined />
          <span>{$t("MCP 接口")}</span>
        </Space>
      ),
      children: (
        <div className="settings-pane">
          <MCPTokensPanel />
        </div>
      ),
    },
    ...(perm.isAdmin
      ? [
          {
            key: "ai-audit",
            label: (
              <Space>
                <AuditOutlined />
                <span>{$t("AI 审计")}</span>
              </Space>
            ),
            children: (
              <div className="settings-pane">
                <AIAuditPanel />
              </div>
            ),
          },
        ]
      : []),
    ...(perm.canManageUsers
      ? [
          {
            key: "users",
            label: (
              <Space>
                <TeamOutlined />
                <span>{$t("用户与权限")}</span>
              </Space>
            ),
            children: (
              <div className="settings-pane">
                <UsersPanel />
              </div>
            ),
          },
        ]
      : []),
    ...(unknownKeys.length
      ? [
          {
            key: "others",
            label: (
              <Space>
                <EllipsisOutlined />
                <span>{$t("其他")} ({unknownKeys.length})</span>
              </Space>
            ),
            children: (
              <div className="settings-pane">
                <Alert type="info" showIcon style={{ marginBottom: 16 }} title={$t("以下配置项由后端定义,前端暂未提供专门表单,值原样提交。")} />
                <Row gutter={[24, 4]}>
                  {unknownKeys.map((key) => (
                    <Col key={key} xs={24} md={12} xl={8}>
                      <Form.Item name={key} label={key}>
                        <Input disabled={!perm.canManageSettings} placeholder={$t("配置值")} allowClear />
                      </Form.Item>
                    </Col>
                  ))}
                </Row>
              </div>
            ),
          },
        ]
      : []),
  ];

  const showSave = activeTab !== "security" && activeTab !== "users" && activeTab !== "mcp" && activeTab !== "ai-audit" && perm.canManageSettings;

  return (
    <div className="page-stack">
      <PageHeader
        icon={<SettingOutlined />}
        title={$t("系统设置")}
        extra={
          <Space wrap>
            <Button icon={<ReloadOutlined />} onClick={() => void loadSettings()} loading={loading}>
              {$t("刷新")}
            </Button>
            {showSave && (
              <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={() => void save()} disabled={loading || !!loadError}>
                {$t("保存配置")}
              </Button>
            )}
          </Space>
        }
      />
      <Card>
        {loadError ? (
          <Alert
            type="error"
            showIcon
            title={loadError}
            action={<Button size="small" onClick={() => void loadSettings()}>{$t("重试")}</Button>}
          />
        ) : loading && Object.keys(settings).length === 0 ? (
          <Skeleton active paragraph={{ rows: 6 }} />
        ) : (
          <Form
            form={form}
            layout="vertical"
            requiredMark={false}
            onValuesChange={(changed: Record<string, unknown>) => {
              const p = changed["ai.provider"];
              const preset = typeof p === "string" ? AI_PRESETS[p] : undefined;
              if (preset) form.setFieldsValue({ "ai.api_base": preset.base, "ai.model": preset.model });
            }}
          >
            <Tabs className="settings-tabs" activeKey={activeTab} onChange={setActiveTab} items={tabItems} />
            {showSave && (
              <Text type="secondary" className="settings-footnote">
                {$t("保存会提交所有分组的配置;密钥类字段留空表示不修改。")}
              </Text>
            )}
          </Form>
        )}
      </Card>
      <ChangePasswordModal open={pwOpen} onClose={() => setPwOpen(false)} onChanged={() => setPwOpen(false)} />
    </div>
  );
}

export default PlatformSettingsPage;
