import { useCallback, useEffect, useMemo, useState } from "react";
import type { ReactNode } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
  Form,
  Input,
  InputNumber,
  Row,
  Space,
  Switch,
  Tabs,
  Typography,
  message,
} from "antd";
import {
  CloudServerOutlined,
  RobotOutlined,
  ReloadOutlined,
  SaveOutlined,
  SettingOutlined,
  ThunderboltOutlined,
  EllipsisOutlined,
} from "@ant-design/icons";
import type { AxiosError } from "axios";
import { api, reportError } from "../api";

const { Text } = Typography;

type SettingsMap = Record<string, unknown>;

interface FieldDef {
  key: string;
  label: string;
  group: string;
  type?: "text" | "password" | "number" | "switch";
  placeholder?: string;
  extra?: string;
}

const FIELD_DEFS: FieldDef[] = [
  // 1. 腾讯云弹性节点
  { key: "cloud.secret_id", label: "SecretId", group: "cloud", type: "password", placeholder: "腾讯云 API SecretId" },
  { key: "cloud.secret_key", label: "SecretKey", group: "cloud", type: "password", placeholder: "腾讯云 API SecretKey" },
  { key: "cloud.region", label: "默认区域", group: "cloud", placeholder: "ap-guangzhou" },
  { key: "cloud.instance_type", label: "实例规格", group: "cloud", placeholder: "S5.MEDIUM4" },
  { key: "cloud.image_id", label: "镜像 ID", group: "cloud", placeholder: "img-l8ogq96v" },
  { key: "cloud.vpc_id", label: "VPC ID", group: "cloud", placeholder: "vpc-xxxxxx（可选）" },
  { key: "cloud.security_group_id", label: "安全组 ID", group: "cloud", placeholder: "sg-xxxxxx（可选）" },
  // 2. 扫描节点
  { key: "scanner.image", label: "扫描节点镜像", group: "scanner", placeholder: "gh0xe9/nextassets-scanner:latest" },
  {
    key: "platform.public_nats_url",
    label: "公网 NATS 地址",
    group: "scanner",
    placeholder: "nats://1.2.3.4:4222",
    extra: "公网部署时填宿主机公网 NATS 地址，云端节点将连接该地址，例如 nats://1.2.3.4:4222",
  },
  // 3. AI 助手(OpenAI 兼容)
  { key: "ai.enabled", label: "启用 AI 助手", group: "ai", type: "switch", extra: "开启后首页 AI 助手将调用下方配置的 LLM" },
  { key: "ai.api_base", label: "API Base", group: "ai", placeholder: "https://api.openai.com/v1", extra: "OpenAI 兼容接口地址(含 /v1)" },
  { key: "ai.api_key", label: "API Key", group: "ai", type: "password", placeholder: "sk-..." },
  { key: "ai.model", label: "模型", group: "ai", placeholder: "gpt-4o-mini" },
  // 4. 默认扫描参数
  { key: "scan.default_ports", label: "默认端口范围", group: "scan", placeholder: "1-65535" },
  { key: "scan.default_threads", label: "默认并发线程", group: "scan", type: "number", placeholder: "100" },
  { key: "scan.default_timeout", label: "默认超时（秒）", group: "scan", type: "number", placeholder: "3600" },
  { key: "scan.default_screenshot", label: "默认网站截图", group: "scan", type: "switch" },
];

const GROUP_META: Record<string, { label: string; icon: ReactNode }> = {
  cloud: { label: "腾讯云弹性节点", icon: <CloudServerOutlined /> },
  scanner: { label: "扫描节点", icon: <SettingOutlined /> },
  ai: { label: "AI 助手", icon: <RobotOutlined /> },
  scan: { label: "默认扫描参数", icon: <ThunderboltOutlined /> },
};

const DEFAULTS: SettingsMap = {
  "cloud.region": "ap-guangzhou",
  "cloud.instance_type": "S5.MEDIUM4",
  "cloud.image_id": "img-l8ogq96v",
  "scanner.image": "gh0xe9/nextassets-scanner:latest",
};

function PlatformSettingsPage() {
  const [form] = Form.useForm();
  const [settings, setSettings] = useState<SettingsMap>({});
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);

  const loadSettings = useCallback(async () => {
    try {
      setLoading(true);
      const res = await api.get<SettingsMap>("/api/v1/settings");
      const data = res.data && typeof res.data === "object" ? res.data : {};
      setSettings(data);
      form.setFieldsValue({ ...DEFAULTS, ...data });
    } catch (err) {
      console.error("加载系统设置失败", err);
    } finally {
      setLoading(false);
    }
  }, [form]);

  useEffect(() => {
    loadSettings();
  }, [loadSettings]);

  // 未知 key（后端新增、前端未定义的配置项）
  const unknownKeys = useMemo(
    () => Object.keys(settings).filter((k) => !FIELD_DEFS.some((f) => f.key === k)),
    [settings]
  );

  const handleSave = async (values: SettingsMap) => {
    try {
      setSaving(true);
      const payload: SettingsMap = {};
      Object.entries(values ?? {}).forEach(([k, v]) => {
        if (v === undefined || v === null || v === "") return;
        if (typeof v === "number" && Number.isNaN(v)) return;
        payload[k] = v;
      });
      const res = await api.put<SettingsMap>("/api/v1/settings", { settings: payload });
      const data = res.data && typeof res.data === "object" ? res.data : payload;
      setSettings(data);
      form.setFieldsValue({ ...DEFAULTS, ...data });
      message.success("配置已保存");
    } catch (err) {
      const e = err as AxiosError<{ error?: string; message?: string }>;
      reportError(e, "保存失败");
    } finally {
      setSaving(false);
    }
  };

  const renderField = (def: FieldDef) => (
    <Col key={def.key} xs={24} sm={12} md={8} xl={6}>
      <Form.Item
        name={def.key}
        label={def.label}
        extra={def.extra}
        valuePropName={def.type === "switch" ? "checked" : "value"}
      >
        {def.type === "password" ? (
          <Input.Password placeholder={def.placeholder} autoComplete="new-password" />
        ) : def.type === "number" ? (
          <InputNumber min={1} style={{ width: "100%" }} placeholder={def.placeholder} />
        ) : def.type === "switch" ? (
          <Switch checkedChildren="开" unCheckedChildren="关" />
        ) : (
          <Input placeholder={def.placeholder} allowClear />
        )}
      </Form.Item>
    </Col>
  );

  const groupKeys = ["cloud", "ai", "scanner", "scan"];

  const tabItems = [
    ...groupKeys.map((group) => ({
      key: group,
      label: (
        <Space>
          {GROUP_META[group].icon}
          <span>{GROUP_META[group].label}</span>
        </Space>
      ),
      children: (
        <Card variant="borderless" styles={{ body: { padding: "12px 0" } }}>
          <Row gutter={[16, 12]}>{FIELD_DEFS.filter((f) => f.group === group).map(renderField)}</Row>
        </Card>
      ),
    })),
    {
      key: "others",
      label: (
        <Space>
          <EllipsisOutlined />
          <span>其他{unknownKeys.length > 0 ? `（${unknownKeys.length}）` : ""}</span>
        </Space>
      ),
      children: (
        <Card variant="borderless" styles={{ body: { padding: "12px 0" } }}>
          {unknownKeys.length === 0 ? (
            <Alert type="info" showIcon message="暂无其他配置项。后端新增的未知配置键会自动展示在这里。" />
          ) : (
            <>
              <Alert
                type="info"
                showIcon
                style={{ marginBottom: 16 }}
                message="以下配置项由后端定义，前端暂未提供专门表单，值原样提交。"
              />
              <Row gutter={[16, 12]}>
                {unknownKeys.map((key) => (
                  <Col key={key} xs={24} sm={12} md={8} xl={6}>
                    <Form.Item name={key} label={key}>
                      <Input placeholder="配置值" allowClear />
                    </Form.Item>
                  </Col>
                ))}
              </Row>
            </>
          )}
        </Card>
      ),
    },
  ];

  return (
    <div style={{ width: "100%", minWidth: 0 }}>
      <Card
        title={
          <Space>
            <SettingOutlined />
            <span>系统设置</span>
          </Space>
        }
        extra={
          <Space wrap>
            <Button icon={<ReloadOutlined />} onClick={loadSettings} loading={loading}>
              刷新
            </Button>
            <Button type="primary" icon={<SaveOutlined />} loading={saving} onClick={() => form.submit()}>
              保存配置
            </Button>
          </Space>
        }
      >
        <Form form={form} layout="vertical" onFinish={handleSave}>
          <Tabs defaultActiveKey="cloud" items={tabItems} />
          <Row>
            <Col span={24}>
              <Text type="secondary" style={{ fontSize: 12 }}>
                点击右上角「保存配置」将批量提交所有配置项；密码类字段留空表示不修改，将在保存时忽略。
              </Text>
            </Col>
          </Row>
        </Form>
      </Card>
    </div>
  );
}

export default PlatformSettingsPage;
