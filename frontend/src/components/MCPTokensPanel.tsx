import { useEffect, useMemo, useState } from "react";
import { Alert, Button, Form, Input, InputNumber, Modal, Popconfirm, Space, Table, Tag, Typography, message } from "antd";
import { CopyOutlined, PlusOutlined } from "@ant-design/icons";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";
import { reportError } from "../api";
import { createMCPToken, listMCPTokens, revokeMCPToken, type CreatedMCPToken, type MCPToken } from "../api/product";

const { Text, Paragraph, Title } = Typography;

export default function MCPTokensPanel() {
  const [tokens, setTokens] = useState<MCPToken[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [open, setOpen] = useState(false);
  const [created, setCreated] = useState<CreatedMCPToken | null>(null);
  const [form] = Form.useForm();
  const endpoint = useMemo(() => `${window.location.origin}/mcp`, []);

  const load = async () => {
    setLoading(true);
    try {
      const res = await listMCPTokens();
      setTokens(res.data.items || []);
    } catch (err) {
      reportError(err, $t("加载 MCP 令牌失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { void load(); }, []);

  const copy = async (text: string, ok: string) => {
    try {
      await navigator.clipboard.writeText(text);
      message.success(ok);
    } catch {
      message.error($t("复制失败，请手动选择文本"));
    }
  };

  const save = async () => {
    let v: any;
    try {
      v = await form.validateFields();
    } catch {
      return;
    }
    setSaving(true);
    try {
      const res = await createMCPToken({
        name: v.name,
        expires_in_days: v.expires_in_days || undefined,
      });
      setOpen(false);
      form.resetFields();
      setCreated(res.data);
      message.success($t("令牌已创建，请立即复制，关闭后无法再查看"));
      await load();
    } catch (err) {
      reportError(err, $t("创建失败"));
    } finally {
      setSaving(false);
    }
  };

  const cursorConfig = `{
  "mcpServers": {
    "nextassets": {
      "url": "${endpoint}",
      "headers": {
        "Authorization": "Bearer ${created?.token || "na_mcp_your_token"}"
      }
    }
  }
}`;

  const stdioConfig = `{
  "mcpServers": {
    "nextassets": {
      "command": "nextassets-mcp",
      "env": {
        "NEXTASSETS_URL": "${window.location.origin}",
        "NEXTASSETS_MCP_TOKEN": "${created?.token || "na_mcp_your_token"}"
      }
    }
  }
}`;

  return (
    <div>
      <Paragraph type="secondary">
        {$t("为当前账号签发 MCP / API 个人访问令牌，让 AI 客户端通过官方 Model Context Protocol 操作本平台。权限与控制台相同：只读令牌只能查询；项目成员只能访问被分配的项目；管理员可下发和部署节点、创建任务等。结果中不会返回云密钥、NATS 令牌、口令或供应商 Key。")}
      </Paragraph>
      <Title level={5} style={{ marginTop: 8 }}>{$t("连接信息")}</Title>
      <Paragraph style={{ marginBottom: 8 }}>
        <Text type="secondary">{$t("端点")}: </Text>
        <Text code>{endpoint}</Text>
        <Button type="link" size="small" icon={<CopyOutlined />} onClick={() => void copy(endpoint, $t("已复制端点"))}>
          {$t("复制")}
        </Button>
      </Paragraph>
      <Paragraph type="secondary" style={{ marginBottom: 16 }}>
        {$t("在请求头中加入 Authorization: Bearer 令牌。桌面客户端也可使用仓库中的 nextassets-mcp 通过标准输入输出转发到该端点。")}
      </Paragraph>
      <div className="page-toolbar" style={{ marginBottom: 12 }}>
        <Text type="secondary">{$t("{0} 个令牌", tokens.length)}</Text>
        <Button type="primary" icon={<PlusOutlined />} onClick={() => { setCreated(null); form.resetFields(); setOpen(true); }}>
          {$t("新建令牌")}
        </Button>
      </div>
      {created && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          title={$t("请立即复制令牌，只显示这一次")}
          description={
            <Space orientation="vertical" size={8} style={{ width: "100%" }}>
              <Text copyable={{ text: created.token }} code style={{ wordBreak: "break-all" }}>{created.token}</Text>
              <Text type="secondary">{$t("Cursor / Claude Desktop 远程 MCP 示例（将令牌换成上面的值）")}</Text>
              <pre style={{ margin: 0, whiteSpace: "pre-wrap" }}>{cursorConfig}</pre>
              <Button size="small" icon={<CopyOutlined />} onClick={() => void copy(cursorConfig, $t("已复制配置"))}>{$t("复制 Cursor 配置")}</Button>
              <Text type="secondary">{$t("使用 stdio 助手时的示例")}</Text>
              <pre style={{ margin: 0, whiteSpace: "pre-wrap" }}>{stdioConfig}</pre>
            </Space>
          }
        />
      )}
      <Table
        rowKey="id"
        size="small"
        loading={loading}
        dataSource={tokens}
        pagination={false}
        columns={[
          { title: $t("名称"), dataIndex: "name" },
          { title: $t("前缀"), dataIndex: "token_prefix", render: (v: string) => <Text code>{v}…</Text> },
          { title: $t("创建时间"), dataIndex: "created_at", width: 200, render: (v: string) => formatDateTime(v, false) },
          { title: $t("最近使用"), dataIndex: "last_used_at", width: 200, render: (v: string) => v ? formatDateTime(v, false) : "—" },
          { title: $t("过期"), dataIndex: "expires_at", width: 200, render: (v: string) => v ? formatDateTime(v, false) : $t("不过期") },
          { title: $t("状态"), dataIndex: "revoked", width: 90, render: (v: boolean) => v ? <Tag>{$t("已撤销")}</Tag> : <Tag color="green">{$t("有效")}</Tag> },
          { title: $t("操作"), width: 100, render: (_: unknown, r: MCPToken) => !r.revoked && (
            <Popconfirm title={$t("撤销令牌 {0}?", r.name)} onConfirm={() => revokeMCPToken(r.id).then(() => { message.success($t("已撤销")); void load(); }).catch((e) => reportError(e, $t("撤销失败")))}>
              <Button size="small" type="link" danger>{$t("撤销")}</Button>
            </Popconfirm>
          ) },
        ]}
      />
      <Modal
        title={$t("新建 MCP 令牌")}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => void save()}
        confirmLoading={saving}
        okText={$t("创建")}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" initialValues={{ name: "MCP token" }}>
          <Form.Item name="name" label={$t("名称")} rules={[{ required: true, message: $t("请输入名称") }]}>
            <Input maxLength={100} placeholder={$t("例如 Cursor 或 Claude Desktop")} />
          </Form.Item>
          <Form.Item name="expires_in_days" label={$t("有效期（天）")} extra={$t("留空表示不过期")}>
            <InputNumber min={1} max={3650} style={{ width: "100%" }} placeholder={$t("可选")} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
