import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import { Alert, Button, Card, Col, Descriptions, Empty, Form, Input, InputNumber, Modal, Row, Select, Space, Switch, Table, Tag, Typography, message } from "antd";
import { PlayCircleOutlined, ReloadOutlined, SettingOutlined } from "@ant-design/icons";
import { type AssetChangeRow, type ProjectMonitor, getProjectMonitor, listAssetChanges, runProjectMonitor, updateProjectMonitor } from "../api/dist";
import { reportError } from "../api/client";

import { $t, $td } from "../i18n";
import { formatDateTime } from "../utils/format";
import { usePerm } from "../hooks/usePerm";
const { Text } = Typography;

export const CHANGE_TYPE_MAP: Record<string, { color: string; label: string }> = {
  new_port: { color: "green", label: $t("新增端口") },
  offline: { color: "red", label: $t("资产下线") },
  online: { color: "cyan", label: $t("资产恢复") },
  title_change: { color: "orange", label: $t("标题变化") },
};

const fmt = (v?: string | null) => formatDateTime(v);

function intervalText(min: number) {
  if (min % 1440 === 0) return $t("每 {0} 天", min / 1440);
  if (min % 60 === 0) return $t("每 {0} 小时", min / 60);
  return $t("每 {0} 分钟", min);
}

export function ChangeHistoryTable({ projectId, reloadKey }: { projectId?: number | string; reloadKey?: number }) {
  const navigate = useNavigate();
  const [rows, setRows] = useState<AssetChangeRow[]>([]);
  const [total, setTotal] = useState(0);
  const [stats, setStats] = useState<Record<string, number>>({});
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [type, setType] = useState<string[]>([]);
  const [loading, setLoading] = useState(false);

  const load = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const res = await listAssetChanges({ project_id: projectId, type: type.length ? type : undefined, page, page_size: pageSize });
      setRows(res.data.items ?? []);
      setTotal(res.data.total ?? 0);
      setStats(res.data.stats ?? {});
    } catch (err) {
      if (!silent) reportError(err, $t("加载变更记录失败"));
    } finally {
      if (!silent) setLoading(false);
    }
  }, [projectId, type, page, pageSize]);

  useEffect(() => {
    void load(Boolean(reloadKey));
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
            mode="multiple"
            allowClear
            maxTagCount="responsive"
            value={type}
            style={{ minWidth: 180 }}
            placeholder={$t("全部类型")}
            onChange={(v) => {
              setType(v);
              setPage(1);
            }}
            options={Object.entries(CHANGE_TYPE_MAP).map(([k, v]) => ({ value: k, label: v.label }))}
          />
          <Button icon={<ReloadOutlined />} onClick={() => void load(false)} loading={loading}>
            {$t("刷新")}
          </Button>
        </Space>
      </div>
      <Table<AssetChangeRow>
        rowKey="id"
        size="middle"
        loading={loading}
        dataSource={rows}
        scroll={{ x: "max-content" }}
        locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无变更记录。开启定时复扫后,每次复扫完成会与上一次结果对比")} /> }}
        pagination={{ current: page, pageSize, total, showSizeChanger: true, onChange: (p, s) => { setPage(p); setPageSize(s); }, showTotal: (t) => $t("共 {0} 条变更", t) }}
        columns={[
          { title: $t("时间"), dataIndex: "created_at", width: 170, render: fmt },
          { title: $t("类型"), dataIndex: "change_type", width: 100, render: (v: string) => <Tag color={CHANGE_TYPE_MAP[v]?.color}>{CHANGE_TYPE_MAP[v]?.label ?? v}</Tag> },
          {
            title: $t("资产"),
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
            title: $t("变化"),
            key: "diff",
            render: (_: unknown, r) => {
              if (r.change_type === "title_change")
                return (
                  <span>
                    <Text delete type="secondary">{r.old_value || $t("(空)")}</Text> → <Text strong>{r.new_value ? $td(r.new_value) : $t("(空)")}</Text>
                  </span>
                );
              if (r.change_type === "offline") return <span>{r.old_value || "-"} → <Text type="danger">{$td(r.new_value)}</Text></span>;
              return <span>{r.new_value ? $td(r.new_value) : "-"}</span>;
            },
          },
          { title: $t("任务"), dataIndex: "task_id", width: 90, render: (v: number) => (v ? <a onClick={() => navigate(`/tasks/${v}`)}>#{v}</a> : "-") },
        ]}
      />
    </div>
  );
}

export default function ProjectMonitorPanel({ projectId }: { projectId: number | string }) {
  const perm = usePerm();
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
      reportError(err, $t("加载监控配置失败"));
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
    setOpen(true);
  };

  useEffect(() => {
    if (!open) return;
    form.setFieldsValue({
      enabled: cfg?.enabled ?? true,
      interval_min: cfg?.interval_min || 1440,
      targets: (cfg?.targets ?? []).join("\n"),
      ports: cfg?.ports || "",
      slice: cfg?.slice ?? false,
    });
  }, [open, cfg, form]);

  const save = async () => {
    let v: any;
    try {
      v = await form.validateFields();
    } catch {
      return;
    }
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
      message.success($t("监控配置已保存"));
    } catch (err) {
      reportError(err, $t("保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const runNow = async () => {
    setRunning(true);
    try {
      const res = await runProjectMonitor(projectId);
      message.success($t("已下发 {0} 个复扫任务", res.data.count));
      load();
    } catch (err) {
      reportError(err, $t("复扫失败"));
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
              {$t("定时复扫")}
              {cfg?.enabled ? <Tag color="green">{$t("已开启")}</Tag> : <Tag>{$t("未开启")}</Tag>}
            </Space>
          }
          extra={
            perm.canWrite ? (
              <Space>
                <Button icon={<SettingOutlined />} onClick={openEdit}>
                  {$t("配置")}
                </Button>
                <Button type="primary" icon={<PlayCircleOutlined />} loading={running} disabled={!cfg?.targets?.length} onClick={runNow}>
                  {$t("立即复扫")}
                </Button>
              </Space>
            ) : null
          }
        >
          <Descriptions size="small" column={{ xs: 1, sm: 2, lg: 4 }}>
            <Descriptions.Item label={$t("周期")}>{cfg?.interval_min ? intervalText(cfg.interval_min) : "-"}</Descriptions.Item>
            <Descriptions.Item label={$t("端口")}>{cfg?.ports || "-"}</Descriptions.Item>
            <Descriptions.Item label={$t("上次复扫")}>{fmt(cfg?.last_run)}</Descriptions.Item>
            <Descriptions.Item label={$t("下次复扫")}>{cfg?.enabled ? fmt(cfg?.next_run) : "-"}</Descriptions.Item>
            <Descriptions.Item label={$t("目标")} span={4}>
              {cfg?.targets?.length ? (
                <Space size={[4, 4]} wrap>
                  {cfg.targets.slice(0, 30).map((t) => (
                    <Tag key={t}>{t}</Tag>
                  ))}
                  {cfg.targets.length > 30 && <Text type="secondary">{$t("等 {0} 个", cfg.targets.length)}</Text>}
                </Space>
              ) : (
                <Text type="secondary">{$t("未配置")}</Text>
              )}
            </Descriptions.Item>
          </Descriptions>
        </Card>
      </Col>
      <Col span={24}>
        <Card size="small" title={$t("变更记录")}>
          <ChangeHistoryTable projectId={projectId} reloadKey={reloadKey} />
        </Card>
      </Col>
      <Modal title={$t("定时复扫配置")} open={open} onOk={save} onCancel={() => setOpen(false)} okText={$t("保存")} cancelText={$t("取消")} confirmLoading={saving} destroyOnHidden width="min(620px, calc(100vw - 32px))">
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 12 }}
          title={$t("每次复扫完成后与项目已有结果对比:新增端口、资产下线(本次端口范围内未再发现)、资产恢复、标题变化,并按「系统设置 - 通知」推送。")}
        />
        <Form form={form} layout="vertical">
          <Form.Item name="enabled" label={$t("开启定时复扫")} valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="targets" label={$t("监控目标")} rules={[{ required: true, message: $t("请填写监控目标") }]} extra={$t("每行一个 IP / CIDR / 域名")}>
            <Input.TextArea rows={5} placeholder={"192.168.1.10\n10.0.0.0/24"} />
          </Form.Item>
          <Form.Item name="ports" label={$t("端口范围")} rules={[{ required: true, message: $t("请填写端口范围") }]} extra={$t("下线判定只在该端口范围内进行,例如 22,80,443,8000-8100")}>
            <Input placeholder="22,80,443,8080" />
          </Form.Item>
          <Form.Item name="interval_min" label={$t("复扫间隔(分钟)")} rules={[{ required: true }]} extra={$t("5 分钟到 30 天;1440 = 每天")}>
            <InputNumber min={5} max={43200} style={{ width: 200 }} />
          </Form.Item>
          <Form.Item name="slice" label={$t("按在线节点切片下发")} valuePropName="checked">
            <Switch />
          </Form.Item>
        </Form>
      </Modal>
    </Row>
  );
}
