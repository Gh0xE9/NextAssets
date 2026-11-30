import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Alert, Button, Card, Col, Descriptions, Empty, Form, Input, InputNumber, Modal, Row, Select, Space, Switch, Table, Tag, Typography, message } from "antd";
import { PlayCircleOutlined, ReloadOutlined, SettingOutlined } from "@ant-design/icons";
import { type AssetChangeRow, type ProjectMonitor, getProjectMonitor, listAssetChanges, runProjectMonitor, updateProjectMonitor } from "../api/dist";
import { reportError } from "../api/client";

const { Text } = Typography;

export const CHANGE_TYPE_MAP: Record<string, { color: string; label: string }> = {
  new_port: { color: "green", label: "新增端口" },
  offline: { color: "red", label: "资产下线" },
  online: { color: "cyan", label: "资产恢复" },
  title_change: { color: "orange", label: "标题变化" },
};

const fmt = (v?: string | null) => (v ? new Date(v).toLocaleString("zh-CN", { hour12: false }) : "-");

function intervalText(min: number) {
  if (min % 1440 === 0) return `每 ${min / 1440} 天`;
  if (min % 60 === 0) return `每 ${min / 60} 小时`;
  return `每 ${min} 分钟`;
}

/** 变更记录表(项目内或全局) */
export function ChangeHistoryTable({ projectId, reloadKey }: { projectId?: number | string; reloadKey?: number }) {
  const navigate = useNavigate();
  const [rows, setRows] = useState<AssetChangeRow[]>([]);
  const [total, setTotal] = useState(0);
  const [stats, setStats] = useState<Record<string, number>>({});
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [type, setType] = useState<string>("");
  const [loading, setLoading] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listAssetChanges({ project_id: projectId, type: type || undefined, page, page_size: pageSize });
      setRows(res.data.items ?? []);
      setTotal(res.data.total ?? 0);
      setStats(res.data.stats ?? {});
    } catch (err) {
      reportError(err, "加载变更记录失败");
    } finally {
      setLoading(false);
    }
  }, [projectId, type, page, pageSize]);

  useEffect(() => {
    load();
  }, [load, reloadKey]);

  return (
    <div>
      <div style={{ display: "flex", justifyContent: "space-between", flexWrap: "wrap", gap: 12, marginBottom: 12 }}>
        <Space wrap size={6}>
          {Object.entries(CHANGE_TYPE_MAP).map(([k, v]) => (
            <Tag key={k} color={v.color}>
              {v.label} {stats[k] ?? 0}
            </Tag>
          ))}
        </Space>
        <Space wrap>
          <Select
            value={type}
            style={{ width: 140 }}
            onChange={(v) => {
              setType(v);
              setPage(1);
            }}
            options={[{ value: "", label: "全部类型" }, ...Object.entries(CHANGE_TYPE_MAP).map(([k, v]) => ({ value: k, label: v.label }))]}
          />
          <Button icon={<ReloadOutlined />} onClick={load} loading={loading}>
            刷新
          </Button>
        </Space>
      </div>
      <Table<AssetChangeRow>
        rowKey="id"
        size="middle"
        loading={loading}
        dataSource={rows}
        scroll={{ x: "max-content" }}
        locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无变更记录。开启定时复扫后,每次复扫完成会与上一次结果对比" /> }}
        pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (p, s) => { setPage(p); setPageSize(s); }, showTotal: (t) => `共 ${t} 条变更` }}
        columns={[
          { title: "时间", dataIndex: "created_at", width: 170, render: fmt },
          { title: "类型", dataIndex: "change_type", width: 100, render: (v: string) => <Tag color={CHANGE_TYPE_MAP[v]?.color}>{CHANGE_TYPE_MAP[v]?.label ?? v}</Tag> },
          {
            title: "资产",
            key: "asset",
            width: 200,
            render: (_: unknown, r) => (
              <a onClick={() => r.asset_id && navigate(`/assets/${r.asset_id}`)}>
                {r.port ? `${r.ip}:${r.port}` : r.ip}
                {r.domain ? ` (${r.domain})` : ""}
              </a>
            ),
          },
          {
            title: "变化",
            key: "diff",
            render: (_: unknown, r) => {
              if (r.change_type === "title_change")
                return (
                  <span>
                    <Text delete type="secondary">{r.old_value || "(空)"}</Text> → <Text strong>{r.new_value || "(空)"}</Text>
                  </span>
                );
              if (r.change_type === "offline") return <span>{r.old_value || "-"} → <Text type="danger">{r.new_value}</Text></span>;
              return <span>{r.new_value || "-"}</span>;
            },
          },
          { title: "任务", dataIndex: "task_id", width: 90, render: (v: number) => (v ? <a onClick={() => navigate(`/tasks/${v}`)}>#{v}</a> : "-") },
        ]}
      />
    </div>
  );
}

/** 项目定时复扫配置 + 变更记录 */
export default function ProjectMonitorPanel({ projectId }: { projectId: number | string }) {
  const [cfg, setCfg] = useState<ProjectMonitor | null>(null);
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [running, setRunning] = useState(false);
  const [reloadKey, setReloadKey] = useState(0);
  const [form] = Form.useForm();

  const load = useCallback(async () => {
    try {
      const res = await getProjectMonitor(projectId);
      setCfg(res.data);
    } catch (err) {
      reportError(err, "加载监控配置失败");
    }
  }, [projectId]);

  useEffect(() => {
    load();
    const t = window.setInterval(() => {
      load();
      setReloadKey((k) => k + 1);
    }, 15000);
    return () => window.clearInterval(t);
  }, [load]);

  const openEdit = () => {
    form.setFieldsValue({
      enabled: cfg?.enabled ?? true,
      interval_min: cfg?.interval_min || 1440,
      targets: (cfg?.targets ?? []).join("\n"),
      ports: cfg?.ports || "",
      slice: cfg?.slice ?? false,
    });
    setOpen(true);
  };

  const save = async () => {
    const v = await form.validateFields();
    setSaving(true);
    try {
      const res = await updateProjectMonitor(projectId, {
        enabled: v.enabled,
        interval_min: v.interval_min,
        targets: String(v.targets || "").split(/[\n,，\s]+/).map((s: string) => s.trim()).filter(Boolean),
        ports: v.ports || "",
        slice: v.slice,
      });
      setCfg(res.data);
      setOpen(false);
      message.success("监控配置已保存");
    } catch (err) {
      reportError(err, "保存失败");
    } finally {
      setSaving(false);
    }
  };

  const runNow = async () => {
    setRunning(true);
    try {
      const res = await runProjectMonitor(projectId);
      message.success(`已下发 ${res.data.count} 个复扫任务`);
      load();
    } catch (err) {
      reportError(err, "复扫失败");
    } finally {
      setRunning(false);
    }
  };

  return (
    <Row gutter={[16, 16]}>
      <Col span={24}>
        <Card
          size="small"
          title={
            <Space>
              定时复扫
              {cfg?.enabled ? <Tag color="green">已开启</Tag> : <Tag>未开启</Tag>}
            </Space>
          }
          extra={
            <Space>
              <Button icon={<SettingOutlined />} onClick={openEdit}>
                配置
              </Button>
              <Button type="primary" icon={<PlayCircleOutlined />} loading={running} disabled={!cfg?.targets?.length} onClick={runNow}>
                立即复扫
              </Button>
            </Space>
          }
        >
          <Descriptions size="small" column={{ xs: 1, sm: 2, lg: 4 }}>
            <Descriptions.Item label="周期">{cfg?.interval_min ? intervalText(cfg.interval_min) : "-"}</Descriptions.Item>
            <Descriptions.Item label="端口">{cfg?.ports || "-"}</Descriptions.Item>
            <Descriptions.Item label="上次复扫">{fmt(cfg?.last_run)}</Descriptions.Item>
            <Descriptions.Item label="下次复扫">{cfg?.enabled ? fmt(cfg?.next_run) : "-"}</Descriptions.Item>
            <Descriptions.Item label="目标" span={4}>
              {cfg?.targets?.length ? (
                <Space size={[4, 4]} wrap>
                  {cfg.targets.slice(0, 30).map((t) => (
                    <Tag key={t}>{t}</Tag>
                  ))}
                  {cfg.targets.length > 30 && <Text type="secondary">等 {cfg.targets.length} 个</Text>}
                </Space>
              ) : (
                <Text type="secondary">未配置</Text>
              )}
            </Descriptions.Item>
          </Descriptions>
        </Card>
      </Col>
      <Col span={24}>
        <Card size="small" title="变更记录">
          <ChangeHistoryTable projectId={projectId} reloadKey={reloadKey} />
        </Card>
      </Col>
      <Modal title="定时复扫配置" open={open} onOk={save} onCancel={() => setOpen(false)} okText="保存" cancelText="取消" confirmLoading={saving} destroyOnHidden width="min(620px, calc(100vw - 32px))">
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          message="每次复扫完成后与项目已有结果对比:新增端口、资产下线(本次端口范围内未再发现)、资产恢复、标题变化,并按「系统设置 - 通知」推送。"
        />
        <Form form={form} layout="vertical">
          <Form.Item name="enabled" label="开启定时复扫" valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="targets" label="监控目标" rules={[{ required: true, message: "请填写监控目标" }]} extra="每行一个 IP / CIDR / 域名">
            <Input.TextArea rows={5} placeholder={"192.168.1.10\n10.0.0.0/24"} />
          </Form.Item>
          <Form.Item name="ports" label="端口范围" rules={[{ required: true, message: "请填写端口范围" }]} extra="下线判定只在该端口范围内进行,例如 22,80,443,8000-8100">
            <Input placeholder="22,80,443,8080" />
          </Form.Item>
          <Form.Item name="interval_min" label="复扫间隔(分钟)" rules={[{ required: true }]} extra="5 分钟到 30 天;1440 = 每天">
            <InputNumber min={5} max={43200} style={{ width: 200 }} />
          </Form.Item>
          <Form.Item name="slice" label="按在线节点切片下发" valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </Row>
  );
}
