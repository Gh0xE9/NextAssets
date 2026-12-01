import { useCallback, useEffect, useState } from "react";
import { Button, Input, Space, Table, Tag, Typography } from "antd";
import { ReloadOutlined } from "@ant-design/icons";
import { agentApi, type AuditRow } from "../../api/agent";
import { $t } from "../../i18n";
import { formatDateTime } from "../../utils/format";
import EllipsisText from "../EllipsisText";

const { Paragraph } = Typography;

const STATUS_COLOR: Record<string, string> = { ok: "success", error: "error", denied: "warning", pending: "blue", cancelled: "default" };
const STATUS_TEXT: Record<string, string> = { ok: $t("成功"), error: $t("失败"), denied: $t("已拦截"), pending: $t("等待处理"), cancelled: $t("已取消") };
const GATE_TEXT: Record<string, string> = { none: $t("直接执行"), confirm: $t("需确认"), secret: $t("安全输入") };
const DECISION_TEXT: Record<string, string> = {
  auto: $t("自动"),
  approved: $t("用户确认"),
  rejected: $t("用户拒绝"),
  submitted: $t("用户提交"),
  cancelled: $t("用户取消"),
  awaiting: $t("等待用户"),
  blocked: $t("策略拦截"),
};

export default function AIAuditPanel() {
  const [rows, setRows] = useState<AuditRow[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [size, setSize] = useState(20);
  const [username, setUsername] = useState("");
  const [tool, setTool] = useState("");
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const { data } = await agentApi.audit({ limit: size, offset: (page - 1) * size, username: username || undefined, tool: tool || undefined });
      setRows(data.items || []);
      setTotal(data.total || 0);
    } catch {
      setRows([]);
    } finally {
      setLoading(false);
    }
  }, [page, size, username, tool]);

  useEffect(() => {
    void load();
  }, [load]);

  return (
    <div>
      <Paragraph type="secondary">
        {$t("记录 AI 助手发起的每一次工具调用:操作人、工具、脱敏后的参数、确认方式与结果。密钥类参数只记录是否已配置。")}
      </Paragraph>
      <Space wrap style={{ marginBottom: 12 }}>
        <Input.Search allowClear placeholder={$t("按用户名筛选")} style={{ width: 200 }} onSearch={(v) => { setPage(1); setUsername(v.trim()); }} />
        <Input.Search allowClear placeholder={$t("按工具名筛选")} style={{ width: 220 }} onSearch={(v) => { setPage(1); setTool(v.trim()); }} />
        <Button icon={<ReloadOutlined />} onClick={() => void load()}>
          {$t("刷新")}
        </Button>
      </Space>
      <Table<AuditRow>
        size="small"
        rowKey="id"
        loading={loading}
        dataSource={rows}
        scroll={{ x: 1000 }}
        pagination={{ current: page, pageSize: size, total, showSizeChanger: true, onChange: (p, s) => { setPage(p); setSize(s); } }}
        columns={[
          { title: $t("时间"), dataIndex: "created_at", width: 170, render: (v: string) => formatDateTime(v) },
          { title: $t("用户"), dataIndex: "username", width: 120, render: (v: string, r) => <span>{v} <Tag style={{ marginLeft: 4 }}>{r.role}</Tag></span> },
          { title: $t("工具"), dataIndex: "tool", width: 200, render: (v: string) => <code>{v}</code> },
          { title: $t("参数(已脱敏)"), dataIndex: "args", render: (v: string) => <EllipsisText value={v === "{}" ? "" : v} /> },
          { title: $t("确认方式"), dataIndex: "gate", width: 100, render: (v: string) => GATE_TEXT[v] || v },
          { title: $t("决定"), dataIndex: "decision", width: 100, render: (v: string) => DECISION_TEXT[v] || v },
          { title: $t("结果"), dataIndex: "status", width: 90, render: (v: string) => <Tag color={STATUS_COLOR[v] || "default"}>{STATUS_TEXT[v] || v}</Tag> },
          { title: $t("说明"), dataIndex: "result", width: 220, render: (v: string) => <EllipsisText value={v} /> },
          { title: $t("耗时"), dataIndex: "duration_ms", width: 80, render: (v: number) => (v ? `${v} ms` : "-") },
        ]}
      />
    </div>
  );
}
