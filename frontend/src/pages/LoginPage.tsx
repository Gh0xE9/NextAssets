import { useState } from "react";
import { Alert, Button, Form, Input, Space, Tooltip, Typography } from "antd";
import {
  ClusterOutlined,
  LockOutlined,
  MoonOutlined,
  RadarChartOutlined,
  SafetyCertificateOutlined,
  SunOutlined,
  UserOutlined,
} from "@ant-design/icons";
import { login } from "../auth/session";
import { useThemeMode } from "../theme/ThemeProvider";
import { $t, $td } from "../i18n";
import LangSwitch from "../components/LangSwitch";

const { Title, Text } = Typography;

interface Props {
  onSuccess: () => Promise<void> | void;
}

const FEATURES = [
  {
    icon: <ClusterOutlined />,
    title: $t("分布式扫描"),
    desc: $t("多节点并行执行,任务按节点下发与切片"),
  },
  {
    icon: <RadarChartOutlined />,
    title: $t("资产测绘"),
    desc: $t("端口、服务、Web 指纹、证书与地理信息统一入库"),
  },
  {
    icon: <SafetyCertificateOutlined />,
    title: $t("项目与任务"),
    desc: $t("按项目组织任务,结果自动去重并保留来源"),
  },
];

export default function LoginPage({ onSuccess }: Props) {
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const { isDark, toggleTheme } = useThemeMode();

  const handleFinish = async (values: { username: string; password: string }) => {
    setSubmitting(true);
    setError(null);
    try {
      await login(values.username.trim(), values.password);
      await onSuccess();
    } catch (err) {
      const e = err as { response?: { status?: number; data?: { error?: string } } };
      setError($td(e.response?.data?.error) || (e.response ? $t("登录失败") : $t("无法连接到平台服务")));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="login-page">
      <div className="login-lang">
        <Space size={6}>
          <Tooltip title={isDark ? $t("切换到浅色模式") : $t("切换到深色模式")}>
            <Button
              type="text"
              size="small"
              icon={isDark ? <SunOutlined /> : <MoonOutlined />}
              onClick={toggleTheme}
              aria-label="toggle-theme"
            />
          </Tooltip>
          <LangSwitch />
        </Space>
      </div>

      <div className="login-brand">
        <div className="login-brand-inner">
          <img src="/img/logo.png" alt="NextAssets" className="login-logo" />
          <Title level={2} className="login-brand-title">
            {$t("NextAssets 资产测绘平台")}
          </Title>
          <Text className="login-brand-sub">{$t("面向安全团队的分布式资产发现与管理")}</Text>
          <div className="login-features">
            {FEATURES.map((f) => (
              <div key={f.title} className="login-feature">
                <div className="login-feature-title" style={{ display: "flex", alignItems: "center", gap: 8 }}>
                  <span style={{ color: "#60a5fa", fontSize: 15 }}>{f.icon}</span>
                  <span>{f.title}</span>
                </div>
                <div className="login-feature-desc">{f.desc}</div>
              </div>
            ))}
          </div>
        </div>
        <div className="login-brand-foot">NextAssets · Gh0xE9 Security Team</div>
      </div>

      <div className="login-panel">
        <div className="login-card">
          <Title level={3} style={{ marginBottom: 4 }}>
            {$t("登录")}
          </Title>
          <Text type="secondary">{$t("输入账号密码访问资产测绘控制台")}</Text>
          {error && <Alert type="error" showIcon title={error} style={{ marginTop: 20 }} />}
          <Form layout="vertical" onFinish={handleFinish} style={{ marginTop: 24 }} requiredMark={false} size="large">
            <Form.Item name="username" label={$t("用户名")} rules={[{ required: true, message: $t("请输入用户名") }]}>
              <Input prefix={<UserOutlined />} autoComplete="username" autoFocus placeholder="admin" />
            </Form.Item>
            <Form.Item name="password" label={$t("密码")} rules={[{ required: true, message: $t("请输入密码") }]}>
              <Input.Password prefix={<LockOutlined />} autoComplete="current-password" placeholder={$t("请输入密码")} />
            </Form.Item>
            <Button type="primary" htmlType="submit" block loading={submitting} style={{ marginTop: 6 }}>
              {$t("登录")}
            </Button>
          </Form>
          <div className="login-help">
            {$t("首次部署的初始密码见后端启动日志,或通过环境变量 NEXTASSETS_ADMIN_PASSWORD 指定。")}
          </div>
        </div>
      </div>
    </div>
  );
}
