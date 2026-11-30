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
  BellOutlined,
  CloudServerOutlined,
  RobotOutlined,
  ReloadOutlined,
  SaveOutlined,
  SettingOutlined,
  ThunderboltOutlined,
  EllipsisOutlined,
  SafetyCertificateOutlined,
  KeyOutlined,
} from "@ant-design/icons";
import { api, reportError } from "../api";
import { useAuth } from "../auth/AuthProvider";
import ChangePasswordModal from "../components/ChangePasswordModal";

const { Text, Paragraph } = Typography;

type SettingsMap = Record<string, string>;

interface FieldDef {
  key: string;
  label: string;
  group: string;
  type?: "text" | "secret" | "number" | "switch" | "multi";
  options?: { value: string; label: string }[];
  placeholder?: string;
  extra?: string;
  min?: number;
  max?: number;
}

const FIELD_DEFS: FieldDef[] = [
  // 腾讯云弹性节点
  { key: "cloud.secret_id", label: "SecretId", group: "cloud", type: "secret", placeholder: "腾讯云 API SecretId" },
  { key: "cloud.secret_key", label: "SecretKey", group: "cloud", type: "secret", placeholder: "腾讯云 API SecretKey", extra: "建议使用只具备 CVM 创建/销毁权限的子账号" },
  { key: "cloud.region", label: "默认区域", group: "cloud", placeholder: "ap-guangzhou" },
  { key: "cloud.instance_type", label: "实例规格", group: "cloud", placeholder: "S5.MEDIUM4" },
  { key: "cloud.image_id", label: "镜像 ID", group: "cloud", placeholder: "img-l8ogq96v" },
  { key: "cloud.vpc_id", label: "VPC ID", group: "cloud", placeholder: "vpc-xxxxxx(可选)" },
  { key: "cloud.security_group_id", label: "安全组 ID", group: "cloud", placeholder: "sg-xxxxxx(可选)" },
  // 扫描节点
  {
    key: "scanner.image",
    label: "扫描节点镜像",
    group: "scanner",
    placeholder: "nextassets-scanner:latest",
    extra: "docker compose build 后本地镜像名为 nextassets-scanner:latest;远程节点需先推送到可访问的镜像仓库",
  },
  {
    key: "platform.public_nats_url",
    label: "节点接入地址 (NATS)",
    group: "scanner",
    placeholder: "nats://203.0.113.10:14222",
    extra: "扫描节点连接平台使用的地址;生成节点部署命令和云节点开通时使用",
  },
  // AI 助手
  { key: "ai.enabled", label: "启用 AI 助手", group: "ai", type: "switch", extra: "开启后 AI 助手将调用下方配置的模型" },
  { key: "ai.api_base", label: "API Base", group: "ai", placeholder: "https://api.openai.com/v1", extra: "OpenAI 兼容接口地址(含 /v1),必须为 https;本机模型可用 http://localhost" },
  { key: "ai.api_key", label: "API Key", group: "ai", type: "secret", placeholder: "sk-..." },
  { key: "ai.model", label: "模型", group: "ai", placeholder: "gpt-4o-mini" },
  // 默认扫描参数
  { key: "scan.default_ports", label: "默认端口", group: "scan", placeholder: "留空使用内置 Web 端口集", extra: "新建任务时的默认端口,例如 80,443,8000-9000" },
  { key: "scan.default_threads", label: "默认并发线程", group: "scan", type: "number", placeholder: "200", min: 1, max: 2000 },
  { key: "scan.default_timeout", label: "默认超时(秒)", group: "scan", type: "number", placeholder: "3600", min: 0, max: 604800, extra: "0 表示不限时" },
  { key: "scan.default_screenshot", label: "默认网站截图", group: "scan", type: "switch", extra: "需要扫描节点安装 Chromium" },
  { key: "scan.retry_max", label: "失败自动重试次数", group: "scan", type: "number", placeholder: "2", min: 0, max: 10, extra: "任务失败后从断点自动重试的次数,0 表示不重试" },
  { key: "scan.retry_backoff_sec", label: "重试退避(秒)", group: "scan", type: "number", placeholder: "30", min: 5, max: 3600, extra: "第 n 次重试等待 退避 × 2^(n-1) 秒,最长 1 小时" },
  { key: "notify.enabled", label: "启用变化通知", group: "notify", type: "switch", extra: "定时复扫发现资产变化后推送到下方已配置的渠道" },
  {
    key: "notify.events",
    label: "通知事件",
    group: "notify",
    type: "multi",
    options: [
      { value: "new_port", label: "新增端口" },
      { value: "offline", label: "资产下线" },
      { value: "online", label: "资产恢复" },
      { value: "title_change", label: "标题变化" },
    ],
  },
  { key: "notify.dingtalk_webhook", label: "钉钉机器人 Webhook", group: "notify", type: "secret", placeholder: "https://oapi.dingtalk.com/robot/send?access_token=..." },
  { key: "notify.dingtalk_secret", label: "钉钉加签密钥", group: "notify", type: "secret", placeholder: "SEC...", extra: "机器人安全设置选择「加签」时填写" },
  { key: "notify.feishu_webhook", label: "飞书机器人 Webhook", group: "notify", type: "secret", placeholder: "https://open.feishu.cn/open-apis/bot/v2/hook/..." },
  { key: "notify.feishu_secret", label: "飞书签名密钥", group: "notify", type: "secret", extra: "机器人安全设置开启「签名校验」时填写" },
  { key: "notify.wecom_webhook", label: "企业微信机器人 Webhook", group: "notify", type: "secret", placeholder: "https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=..." },
  { key: "notify.webhook_url", label: "通用 Webhook 地址", group: "notify", type: "secret", placeholder: "https://example.internal/hooks/nextassets", extra: "POST JSON:event / project / task_id / changes[]" },
  { key: "notify.webhook_secret", label: "通用 Webhook 签名密钥", group: "notify", type: "secret", extra: "设置后请求头带 X-NextAssets-Signature: sha256=HMAC(密钥, 时间戳.body)" },
  { key: "scan.auto_resume", label: "中断自动续扫", group: "scan", type: "switch", extra: "节点离线或重启导致任务中断时,自动从断点续扫到在线节点" },
];

const GROUP_META: Record<string, { label: string; icon: ReactNode; desc: string }> = {
  cloud: { label: "云节点", icon: <CloudServerOutlined />, desc: "配置腾讯云凭证后,可在「分布式节点」页一键开通/销毁扫描节点。" },
  scanner: { label: "扫描节点", icon: <SettingOutlined />, desc: "扫描节点镜像与接入地址,用于生成节点部署命令。" },
  ai: { label: "AI 助手", icon: <RobotOutlined />, desc: "接入 OpenAI 兼容的大模型接口。" },
  notify: { label: "通知", icon: <BellOutlined />, desc: "资产变化推送到钉钉、飞书、企业微信群机器人或通用 Webhook。Webhook 地址含令牌,按密钥加密存储。" },
  scan: { label: "默认扫描参数", icon: <ThunderboltOutlined />, desc: "新建任务向导会以这些值作为初始参数。" },
};

const GROUP_KEYS = ["scan", "notify", "scanner", "cloud", "ai"];

/** 表单值 <-> 后端字符串值 */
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
  const [settings, setSettings] = useState<SettingsMap>({});
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [activeTab, setActiveTab] = useState("scan");
  const [pwOpen, setPwOpen] = useState(false);
  const { session } = useAuth();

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
      setLoadError(e.response?.data?.error ?? "加载系统设置失败");
    } finally {
      setLoading(false);
    }
  }, [applyToForm]);

  useEffect(() => {
    void loadSettings();
  }, [loadSettings]);

  const [testingAI, setTestingAI] = useState(false);
  const testAI = async () => {
    try {
      setTestingAI(true);
      const res = await api.post<{ success: boolean; message: string }>("/api/v1/ai/test");
      if (res.data.success) message.success(res.data.message);
      else message.error(res.data.message);
    } catch (err) {
      reportError(err, "测试失败");
    } finally {
      setTestingAI(false);
    }
  };

  const [testingCh, setTestingCh] = useState<string | null>(null);
  const testChannel = async (channel: string, label: string) => {
    try {
      setTestingCh(channel);
      const res = await api.post<{ results: { channel: string; ok: boolean; error?: string }[] }>("/api/v1/notify/test", { channel });
      const r = res.data.results?.[0];
      if (r?.ok) message.success(`${label}:测试消息已发送`);
      else message.error(`${label}:${r?.error ?? "发送失败"}`);
    } catch (err) {
      reportError(err, "测试失败");
    } finally {
      setTestingCh(null);
    }
  };

  const unknownKeys = useMemo(
    () => Object.keys(settings).filter((k) => !FIELD_DEFS.some((f) => f.key === k)).sort(),
    [settings]
  );

  const save = async (clear: string[] = []) => {
    let values: Record<string, unknown>;
    try {
      values = await form.validateFields();
    } catch {
      message.warning("请先修正表单中的错误");
      return;
    }
    const payload: SettingsMap = {};
    Object.entries(values).forEach(([k, v]) => {
      const def = FIELD_DEFS.find((f) => f.key === k);
      const out = toApiValue(def, v);
      if (out === undefined) return;
      if (def?.type === "secret" && out === "") return; // 留空 = 保持不变
      payload[k] = out;
    });
    try {
      setSaving(true);
      const res = await api.put<SettingsMap>("/api/v1/settings", { settings: payload, clear });
      setSettings(res.data);
      applyToForm(res.data);
      message.success(clear.length ? "已清除" : "配置已保存");
    } catch (err) {
      reportError(err, "保存失败");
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
                (isSet ? <Tag color="success">已设置 {stored?.replace(/^\*+/, "****")}</Tag> : <Tag>未设置</Tag>)}
            </Space>
          }
          extra={def.extra}
          valuePropName={def.type === "switch" ? "checked" : "value"}
        >
          {def.type === "secret" ? (
            <Input.Password
              placeholder={isSet ? "已设置,留空保持不变" : def.placeholder}
              autoComplete="new-password"
              addonAfter={
                isSet ? (
                  <Popconfirm title={`确定清除 ${def.label}?`} onConfirm={() => void save([def.key])}>
                    <a>清除</a>
                  </Popconfirm>
                ) : undefined
              }
            />
          ) : def.type === "number" ? (
            <InputNumber min={def.min} max={def.max} style={{ width: "100%" }} placeholder={def.placeholder} />
          ) : def.type === "multi" ? (
            <Select mode="multiple" options={def.options} placeholder="选择需要推送的事件" />
          ) : def.type === "switch" ? (
            <Switch checkedChildren="开" unCheckedChildren="关" />
          ) : (
            <Input placeholder={def.placeholder} allowClear />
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
          <Row gutter={[24, 4]}>{FIELD_DEFS.filter((f) => f.group === group).map(renderField)}</Row>
          {group === "notify" && (
            <Space wrap>
              {[
                { ch: "dingtalk", label: "钉钉", key: "notify.dingtalk_webhook" },
                { ch: "feishu", label: "飞书", key: "notify.feishu_webhook" },
                { ch: "wecom", label: "企业微信", key: "notify.wecom_webhook" },
                { ch: "webhook", label: "通用 Webhook", key: "notify.webhook_url" },
              ].map((c) => (
                <Button key={c.ch} disabled={!settings[c.key]} loading={testingCh === c.ch} onClick={() => void testChannel(c.ch, c.label)}>
                  测试{c.label}
                </Button>
              ))}
              <Text type="secondary" style={{ fontSize: 12 }}>
                使用已保存的配置发送一条测试消息
              </Text>
            </Space>
          )}
          {group === "ai" && (
            <Space>
              <Button onClick={() => void testAI()} loading={testingAI}>
                测试连接
              </Button>
              <Text type="secondary" style={{ fontSize: 12 }}>
                使用已保存的配置发送一次最小请求
              </Text>
            </Space>
          )}
        </div>
      ),
    })),
    {
      key: "security",
      label: (
        <Space>
          <SafetyCertificateOutlined />
          <span>账号与安全</span>
        </Space>
      ),
      children: (
        <div className="settings-pane">
          <Row gutter={[24, 24]}>
            <Col xs={24} lg={12}>
              <Card size="small" title="管理员账号">
                <Descriptions column={1} size="small">
                  <Descriptions.Item label="用户名">{session.username}</Descriptions.Item>
                  <Descriptions.Item label="会话">HttpOnly Cookie,12 小时有效</Descriptions.Item>
                </Descriptions>
                <Button icon={<KeyOutlined />} onClick={() => setPwOpen(true)} style={{ marginTop: 8 }}>
                  修改密码
                </Button>
              </Card>
            </Col>
            <Col xs={24} lg={12}>
              <Card size="small" title="安全说明">
                <ul className="settings-notes">
                  <li>云凭证与 AI Key 只写不读,页面仅显示末 4 位。</li>
                  <li>设置环境变量 NEXTASSETS_SECRET_KEY 后,密钥在数据库中加密存储。</li>
                  <li>扫描节点 Token 只在创建或重置时显示一次,平台只保存哈希。</li>
                  <li>节点上报的结果与心跳均需签名校验,非任务所属节点的结果会被丢弃。</li>
                </ul>
              </Card>
            </Col>
          </Row>
        </div>
      ),
    },
    ...(unknownKeys.length
      ? [
          {
            key: "others",
            label: (
              <Space>
                <EllipsisOutlined />
                <span>其他 ({unknownKeys.length})</span>
              </Space>
            ),
            children: (
              <div className="settings-pane">
                <Alert type="info" showIcon style={{ marginBottom: 16 }} message="以下配置项由后端定义,前端暂未提供专门表单,值原样提交。" />
                <Row gutter={[24, 4]}>
                  {unknownKeys.map((key) => (
                    <Col key={key} xs={24} md={12} xl={8}>
                      <Form.Item name={key} label={key}>
                        <Input placeholder="配置值" allowClear />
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

  const showSave = activeTab !== "security";

  return (
    <div className="page-stack">
      <Card
        title={
          <Space>
            <SettingOutlined />
            <span>系统设置</span>
          </Space>
        }
        extra={
          <Space wrap>
            <Button icon={<ReloadOutlined />} onClick={() => void loadSettings()} loading={loading}>
              刷新
            </Button>
            {showSave && (
              <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={() => void save()} disabled={loading || !!loadError}>
                保存配置
              </Button>
            )}
          </Space>
        }
      >
        {loadError ? (
          <Alert
            type="error"
            showIcon
            message={loadError}
            action={<Button size="small" onClick={() => void loadSettings()}>重试</Button>}
          />
        ) : loading && Object.keys(settings).length === 0 ? (
          <Skeleton active paragraph={{ rows: 6 }} />
        ) : (
          <Form form={form} layout="vertical" requiredMark={false}>
            <Tabs activeKey={activeTab} onChange={setActiveTab} items={tabItems} />
            {showSave && (
              <Text type="secondary" style={{ fontSize: 12 }}>
                保存会提交所有分组的配置;密钥类字段留空表示不修改。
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
