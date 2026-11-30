import { useState } from "react";
import { Alert, Button, Form, Input, Typography } from "antd";
import { LockOutlined, UserOutlined } from "@ant-design/icons";
import { login } from "../auth/session";

const { Title, Text } = Typography;

interface Props {
  onSuccess: () => Promise<void> | void;
}

const FEATURES = [
  { title: "分布式扫描", desc: "多节点并行执行,任务按节点下发与切片" },
  { title: "资产测绘", desc: "端口、服务、Web 指纹、证书与地理信息统一入库" },
  { title: "项目与任务", desc: "按项目组织任务,结果自动去重并保留来源" },
];

export default function LoginPage({ onSuccess }: Props) {
  const [submitting, setSubmitting] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleFinish = async (values: { username: string; password: string }) => {
    setSubmitting(true);
    setError(null);
    try {
      await login(values.username.trim(), values.password);
      await onSuccess();
    } catch (err) {
      const e = err as { response?: { status?: number; data?: { error?: string } } };
      setError(e.response?.data?.error ?? (e.response ? "登录失败" : "无法连接到平台服务"));
    } finally {
      setSubmitting(false);
    }
  };

  return (
    <div className="login-page">
      <div className="login-brand">
        <div className="login-brand-inner">
          <img src="/img/logo.png" alt="NextAssets" className="login-logo" />
          <Title level={2} className="login-brand-title">
            NextAssets 资产测绘平台
          </Title>
          <Text className="login-brand-sub">面向安全团队的分布式资产发现与管理</Text>
          <div className="login-features">
            {FEATURES.map((f) => (
              <div key={f.title} className="login-feature">
                <div className="login-feature-title">{f.title}</div>
                <div className="login-feature-desc">{f.desc}</div>
              </div>
            ))}
          </div>
        </div>
        <div className="login-brand-foot">Gh0xE9 Security Team</div>
      </div>

      <div className="login-panel">
        <div className="login-card">
          <Title level={3} style={{ marginBottom: 4 }}>
            登录
          </Title>
          <Text type="secondary">使用管理员账号登录平台</Text>
          {error && <Alert type="error" showIcon message={error} style={{ marginTop: 20 }} />}
          <Form layout="vertical" size="large" onFinish={handleFinish} style={{ marginTop: 24 }} requiredMark={false}>
            <Form.Item name="username" label="用户名" rules={[{ required: true, message: "请输入用户名" }]}>
              <Input prefix={<UserOutlined />} autoComplete="username" autoFocus placeholder="admin" />
            </Form.Item>
            <Form.Item name="password" label="密码" rules={[{ required: true, message: "请输入密码" }]}>
              <Input.Password prefix={<LockOutlined />} autoComplete="current-password" placeholder="请输入密码" />
            </Form.Item>
            <Button type="primary" htmlType="submit" block loading={submitting}>
              登录
            </Button>
          </Form>
          <div className="login-help">
            首次部署的初始密码见后端启动日志,或通过环境变量 NEXTASSETS_ADMIN_PASSWORD 指定。
          </div>
        </div>
      </div>
    </div>
  );
}
