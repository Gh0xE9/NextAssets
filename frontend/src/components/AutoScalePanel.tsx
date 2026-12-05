import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Col,
  Descriptions,
  Empty,
  Flex,
  Form,
  Input,
  InputNumber,
  Modal,
  Row,
  Select,
  Switch,
  Table,
  Tag,
  TimePicker,
  Tooltip,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  ExperimentOutlined,
  ReloadOutlined,
  SaveOutlined,
} from "@ant-design/icons";
import dayjs, { type Dayjs } from "dayjs";
import customParseFormat from "dayjs/plugin/customParseFormat";
import { reportError } from "../api/client";

dayjs.extend(customParseFormat);
import { type CloudAccount, type CloudHostRule, listCloudAccounts, listCloudHostRules } from "../api/dist";
import {
  type AutoscaleDryRun,
  type AutoscaleEvent,
  type AutoscaleManagedNode,
  type AutoscalePolicy,
  type AutoscaleStatus,
  dryRunAutoscale,
  getAutoscaleStatus,
  listAutoscaleEvents,
  saveAutoscalePolicy,
} from "../api/autoscale";
import { $t, $td } from "../i18n";
import { formatDateTime } from "../utils/format";

const { Text, Paragraph } = Typography;

type FormValues = {
  enabled: boolean;
  account_id?: number;
  region?: string;
  host_rule?: string;
  min_nodes: number;
  max_nodes: number;
  max_instances: number;
  scale_up_cooldown_min: number;
  scale_down_enabled: boolean;
  idle_timeout_min: number;
  schedule?: [Dayjs, Dayjs] | null;
};

const ACTION_META: Record<string, { color: string; label: string }> = {
  scale_up: { color: "green", label: "扩容" },
  scale_down: { color: "blue", label: "缩容" },
  replace: { color: "orange", label: "替换" },
  lost: { color: "volcano", label: "节点失联" },
  error: { color: "red", label: "错误" },
  policy: { color: "default", label: "策略变更" },
};

const NODE_STATUS: Record<string, { color: string; label: string }> = {
  online: { color: "green", label: "在线" },
  offline: { color: "default", label: "离线" },
  unknown: { color: "processing", label: "启动中" },
};

function toForm(p: AutoscalePolicy): FormValues {
  const s = p.schedule_start && p.schedule_end ? ([dayjs(p.schedule_start, "HH:mm"), dayjs(p.schedule_end, "HH:mm")] as [Dayjs, Dayjs]) : null;
  return {
    enabled: p.enabled,
    account_id: p.account_id || undefined,
    region: p.region || undefined,
    host_rule: p.host_rule || undefined,
    min_nodes: p.min_nodes,
    max_nodes: p.max_nodes,
    max_instances: p.max_instances,
    scale_up_cooldown_min: p.scale_up_cooldown_min,
    scale_down_enabled: p.scale_down_enabled,
    idle_timeout_min: p.idle_timeout_min,
    schedule: s,
  };
}

function Metric({ label, value, color, hint }: { label: string; value: number | string; color?: string; hint?: string }) {
  return (
    <div className="autoscale-metric">
      <Text type="secondary" className="autoscale-metric-label">
        {hint ? <Tooltip title={hint}>{label}</Tooltip> : label}
      </Text>
      <span className="autoscale-metric-value" style={{ color }}>
        {value}
      </span>
    </div>
  );
}

function PlanSummary({ plan, listError }: { plan: AutoscaleDryRun["plan"]; listError?: string }) {
  const nothing = plan.scale_up === 0 && plan.terminate.length === 0 && plan.lost.length === 0;
  return (
    <Flex vertical gap={12}>
      <Descriptions size="small" column={{ xs: 1, sm: 2 }} bordered>
        <Descriptions.Item label={$t("在线节点")}>{plan.online}</Descriptions.Item>
        <Descriptions.Item label={$t("启动中")}>{plan.booting}</Descriptions.Item>
        <Descriptions.Item label={$t("目标节点数")}>{plan.desired}</Descriptions.Item>
        <Descriptions.Item label={$t("排队任务")}>{plan.queued_tasks}</Descriptions.Item>
      </Descriptions>
      {listError && <Alert type="warning" showIcon title={$t("读取云主机列表失败: {0}", $td(listError))} />}
      {nothing ? (
        <Alert type="success" showIcon title={$t("当前无需操作")} />
      ) : (
        <Flex vertical gap={8}>
          {plan.scale_up > 0 && (
            <Alert type="info" showIcon title={$t("将新开 {0} 台节点", plan.scale_up)} description={plan.scale_up_reason ? $td(plan.scale_up_reason) : undefined} />
          )}
          {plan.lost.map((n) => (
            <Alert key={`l${n.node_id}`} type="warning" showIcon title={$t("节点 {0} 失联,未完成任务将重新排队", n.name || n.node_id)} description={$td(n.reason)} />
          ))}
          {plan.terminate.map((n) => (
            <Alert key={`t${n.node_id}`} type="error" showIcon title={$t("将销毁实例 {0}", n.instance_id)} description={$td(n.reason)} />
          ))}
        </Flex>
      )}
      {plan.notes.length > 0 && (
        <div>
          {plan.notes.map((s, i) => (
            <Paragraph key={i} type="secondary" style={{ marginBottom: 4 }}>
              · {$td(s)}
            </Paragraph>
          ))}
        </div>
      )}
    </Flex>
  );
}

export default function AutoScalePanel() {
  const [form] = Form.useForm<FormValues>();
  const [status, setStatus] = useState<AutoscaleStatus | null>(null);
  const [events, setEvents] = useState<AutoscaleEvent[]>([]);
  const [accounts, setAccounts] = useState<CloudAccount[]>([]);
  const [rules, setRules] = useState<CloudHostRule[]>([]);
  const [rulesLoading, setRulesLoading] = useState(false);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [dryRunning, setDryRunning] = useState(false);
  const [dryRun, setDryRun] = useState<AutoscaleDryRun | null>(null);
  const [dirty, setDirty] = useState(false);
  const accountId = Form.useWatch("account_id", form);
  const scaleDown = Form.useWatch("scale_down_enabled", form);

  const refresh = useCallback(
    async (resetForm = false) => {
      setLoading(true);
      try {
        const [st, ev] = await Promise.all([getAutoscaleStatus(), listAutoscaleEvents()]);
        setStatus(st.data);
        setEvents(ev.data.items ?? []);
        if (resetForm) {
          form.setFieldsValue(toForm(st.data.policy));
          setDirty(false);
        }
      } catch (err) {
        reportError(err, $t("加载伸缩策略失败"));
      } finally {
        setLoading(false);
      }
    },
    [form],
  );

  useEffect(() => {
    void refresh(true);
    listCloudAccounts()
      .then((r) => setAccounts(r.data.items ?? []))
      .catch(() => setAccounts([]));
    const t = window.setInterval(() => void refresh(false), 15000);
    return () => window.clearInterval(t);
  }, [refresh]);

  useEffect(() => {
    const acct = accounts.find((a) => a.id === accountId);
    if (!acct || !acct.configured) {
      setRules([]);
      return;
    }
    let cancelled = false;
    setRulesLoading(true);
    listCloudHostRules([acct.id])
      .then((r) => {
        if (cancelled) return;
        const seen = new Set<string>();
        const list = (r.data.items ?? [])
          .filter((x) => x.rule && !seen.has(x.rule) && seen.add(x.rule))
          .sort((a, b) => (a.cpu ?? 0) - (b.cpu ?? 0) || (a.memory_gib ?? 0) - (b.memory_gib ?? 0));
        setRules(list);
      })
      .catch((err) => {
        if (!cancelled) {
          setRules([]);
          reportError(err, $t("加载主机规则失败"));
        }
      })
      .finally(() => {
        if (!cancelled) setRulesLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [accountId, accounts]);

  const ruleOptions = useMemo(() => {
    const opts = rules.map((r) => ({
      value: r.rule,
      label: `${r.rule} · ${$t("{0} 核 / {1} GB", r.cpu ?? "-", r.memory_gib ?? "-")}${r.instance_type ? ` · ${r.instance_type}` : ""}`,
    }));
    const cur = status?.policy.host_rule;
    if (cur && !opts.some((o) => o.value === cur)) opts.unshift({ value: cur, label: cur });
    return opts;
  }, [rules, status?.policy.host_rule]);

  const onSave = async (v: FormValues) => {
    setSaving(true);
    try {
      const res = await saveAutoscalePolicy({
        enabled: !!v.enabled,
        account_id: v.account_id ?? 0,
        region: v.region?.trim() ?? "",
        host_rule: v.host_rule ?? "",
        min_nodes: v.min_nodes,
        max_nodes: v.max_nodes,
        max_instances: v.max_instances,
        scale_up_cooldown_min: v.scale_up_cooldown_min,
        scale_down_enabled: !!v.scale_down_enabled,
        idle_timeout_min: v.idle_timeout_min,
        schedule_start: v.schedule?.[0]?.format("HH:mm") ?? "",
        schedule_end: v.schedule?.[1]?.format("HH:mm") ?? "",
      });
      message.success(res.data.policy.enabled ? $t("伸缩策略已保存并启用") : $t("伸缩策略已保存"));
      await refresh(true);
    } catch (err) {
      reportError(err, $t("保存伸缩策略失败"));
    } finally {
      setSaving(false);
    }
  };

  const onDryRun = async () => {
    setDryRunning(true);
    try {
      const res = await dryRunAutoscale();
      setDryRun(res.data);
    } catch (err) {
      reportError(err, $t("预演失败"));
    } finally {
      setDryRunning(false);
    }
  };

  const policy = status?.policy;
  const plan = status?.plan;
  const ready = accounts.filter((a) => a.configured);

  const eventColumns: ColumnsType<AutoscaleEvent> = [
    { title: $t("时间"), dataIndex: "created_at", width: 180, render: (v: string) => formatDateTime(v) },
    {
      title: $t("动作"),
      dataIndex: "action",
      width: 110,
      render: (v: string) => {
        const m = ACTION_META[v] ?? { color: "default", label: v };
        return <Tag color={m.color}>{$t(m.label)}</Tag>;
      },
    },
    { title: $t("数量"), dataIndex: "count", width: 72, align: "right", render: (v: number) => v || "-" },
    {
      title: $t("原因"),
      dataIndex: "reason",
      ellipsis: { showTitle: false },
      render: (v: string, r) => (
        <Tooltip title={[$td(v), r.error ? $td(r.error) : ""].filter(Boolean).join(" · ")}>
          <span>
            {$td(v) || "-"}
            {r.error && (
              <Text type="danger" style={{ marginLeft: 8 }}>
                {$td(r.error)}
              </Text>
            )}
          </span>
        </Tooltip>
      ),
    },
    {
      title: $t("实例"),
      dataIndex: "instance_ids",
      width: 220,
      ellipsis: true,
      render: (v: string) => (v ? <Text code>{v.split(",").join(", ")}</Text> : "-"),
    },
  ];

  const managedColumns: ColumnsType<AutoscaleManagedNode> = [
    { title: $t("节点"), dataIndex: "name", ellipsis: true, render: (v: string, r) => v || `#${r.node_id}` },
    {
      title: $t("状态"),
      dataIndex: "status",
      width: 90,
      render: (v: string) => {
        const m = NODE_STATUS[v] ?? { color: "default", label: v || "-" };
        return <Tag color={m.color}>{$t(m.label)}</Tag>;
      },
    },
    { title: $t("实例"), dataIndex: "instance_id", width: 150, ellipsis: true, render: (v: string) => v || "-" },
  ];

  return (
    <Flex vertical gap={16} className="autoscale-panel">
      {status?.test_mode && <Alert type="info" showIcon title={$t("测试模式: 当前使用模拟云,不会创建真实云主机")} />}
      {policy?.last_error && (
        <Alert
          type="error"
          showIcon
          title={$t("最近一次伸缩失败")}
          description={
            <Flex vertical gap={2}>
              <span>{$td(policy.last_error)}</span>
              {policy.next_attempt_at && (
                <Text type="secondary">{$t("将在 {0} 后重试;修复后保存策略可立即重试", formatDateTime(policy.next_attempt_at))}</Text>
              )}
            </Flex>
          }
        />
      )}
      <Row gutter={[16, 16]} align="stretch">
        <Col xs={24} xl={14}>
          <Card
            size="small"
            title={$t("策略配置")}
            style={{ height: "100%" }}
            extra={
              <Flex gap={8}>
                <Button icon={<ExperimentOutlined />} onClick={() => void onDryRun()} loading={dryRunning}>
                  {$t("预演")}
                </Button>
                <Button type="primary" icon={<SaveOutlined />} onClick={() => form.submit()} loading={saving} disabled={!dirty && !!policy}>
                  {$t("保存")}
                </Button>
              </Flex>
            }
          >
            <Form
              form={form}
              layout="vertical"
              onFinish={(v) => void onSave(v)}
              onValuesChange={() => setDirty(true)}
              requiredMark={false}
              className="autoscale-form"
            >
              <Form.Item name="enabled" valuePropName="checked" label={$t("启用伸缩策略")} extra={$t("启用后,平台每 45 秒检查一次在线节点,按规则自动开机或销毁,并让新节点接着跑未完成的任务")}>
                <Switch checkedChildren={$t("开")} unCheckedChildren={$t("关")} />
              </Form.Item>
              <Row gutter={16}>
                <Col xs={24} md={12}>
                  <Form.Item
                    name="account_id"
                    label={$t("云账号")}
                    rules={[
                      ({ getFieldValue }) => ({
                        validator: (_, v) => (!getFieldValue("enabled") || v ? Promise.resolve() : Promise.reject(new Error($t("请选择用于下发节点的云账号")))),
                      }),
                    ]}
                  >
                    <Select
                      allowClear
                      placeholder={ready.length ? $t("选择用于下发节点的云账号") : $t("未配置云凭证")}
                      options={accounts.map((a) => ({
                        value: a.id,
                        label: `${a.name} (${a.provider === "aws" ? "AWS" : $t("腾讯云")}${a.region ? " · " + a.region : ""})`,
                        disabled: !a.configured,
                      }))}
                      onChange={() => form.setFieldValue("host_rule", undefined)}
                    />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item name="region" label={$t("地域")} extra={$t("留空使用账号默认地域")} rules={[{ pattern: /^[A-Za-z0-9._-]*$/, message: $t("地域格式不正确") }]}>
                    <Input allowClear placeholder={accounts.find((a) => a.id === accountId)?.region || "ap-guangzhou"} />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item
                    name="host_rule"
                    label={$t("主机规则")}
                    rules={[
                      ({ getFieldValue }) => ({
                        validator: (_, v) => (!getFieldValue("enabled") || v ? Promise.resolve() : Promise.reject(new Error($t("请选择主机规则")))),
                      }),
                    ]}
                  >
                    <Select
                      showSearch
                      allowClear
                      loading={rulesLoading}
                      placeholder={accountId ? $t("选择主机规则,例如 2C2G") : $t("请先选择云账号")}
                      options={ruleOptions}
                    />
                  </Form.Item>
                </Col>
                <Col xs={24} md={12}>
                  <Form.Item name="schedule" label={$t("生效时段")} extra={$t("留空表示全天生效;时段外不自动开机")}>
                    <TimePicker.RangePicker format="HH:mm" minuteStep={5} allowClear style={{ width: "100%" }} order={false} />
                  </Form.Item>
                </Col>
              </Row>
              <Row gutter={16}>
                <Col xs={24} sm={8}>
                  <Form.Item
                    name="min_nodes"
                    label={$t("最少节点")}
                    dependencies={["max_nodes"]}
                    rules={[
                      { required: true, message: $t("请输入数量") },
                      ({ getFieldValue }) => ({
                        validator: (_, v) => (v == null || v <= getFieldValue("max_nodes") ? Promise.resolve() : Promise.reject(new Error($t("不能大于最多节点")))),
                      }),
                    ]}
                  >
                    <InputNumber min={0} max={20} precision={0} style={{ width: "100%" }} suffix={$t("台")} />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={8}>
                  <Form.Item
                    name="max_nodes"
                    label={$t("最多节点")}
                    dependencies={["max_instances"]}
                    rules={[
                      { required: true, message: $t("请输入数量") },
                      ({ getFieldValue }) => ({
                        validator: (_, v) => (v == null || v <= getFieldValue("max_instances") ? Promise.resolve() : Promise.reject(new Error($t("不能大于实例上限")))),
                      }),
                    ]}
                  >
                    <InputNumber min={1} max={20} precision={0} style={{ width: "100%" }} suffix={$t("台")} />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={8}>
                  <Form.Item name="max_instances" label={$t("实例上限")} tooltip={$t("策略最多同时持有的云主机数量,防止意外产生费用")} rules={[{ required: true, message: $t("请输入数量") }]}>
                    <InputNumber min={1} max={20} precision={0} style={{ width: "100%" }} suffix={$t("台")} />
                  </Form.Item>
                </Col>
              </Row>
              <Row gutter={16} align="bottom">
                <Col xs={24} sm={8}>
                  <Form.Item name="scale_up_cooldown_min" label={$t("扩容冷却")} tooltip={$t("两次自动开机之间至少间隔的时间;失败后会按指数退避延长")} rules={[{ required: true, message: $t("请输入时间") }]}>
                    <InputNumber min={1} max={1440} precision={0} style={{ width: "100%" }} suffix={$t("分钟")} />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={8}>
                  <Form.Item name="scale_down_enabled" valuePropName="checked" label={$t("空闲自动缩容")}>
                    <Switch />
                  </Form.Item>
                </Col>
                <Col xs={24} sm={8}>
                  <Form.Item name="idle_timeout_min" label={$t("空闲超时")} tooltip={$t("策略创建的节点空闲超过该时间且高于最少节点时销毁")} rules={[{ required: true, message: $t("请输入时间") }]}>
                    <InputNumber min={5} max={1440} precision={0} style={{ width: "100%" }} suffix={$t("分钟")} disabled={!scaleDown} />
                  </Form.Item>
                </Col>
              </Row>
              <Text type="secondary" className="autoscale-footnote">
                {$t("只会销毁本策略创建且空闲的节点,手动下发的节点和本地节点不受影响。")}
              </Text>
            </Form>
          </Card>
        </Col>
        <Col xs={24} xl={10}>
          <Card
            size="small"
            title={
              <Flex align="center" gap={8}>
                {$t("当前状态")}
                {policy && <Tag color={policy.enabled ? "green" : "default"}>{policy.enabled ? $t("已启用") : $t("未启用")}</Tag>}
              </Flex>
            }
            extra={<Button size="small" type="text" icon={<ReloadOutlined />} loading={loading} onClick={() => void refresh(false)} aria-label={$t("刷新")} />}
            style={{ height: "100%" }}
          >
            {plan ? (
              <Flex vertical gap={16}>
                <div className="autoscale-metrics">
                  <Metric label={$t("在线节点")} value={plan.online} color="#15803d" hint={$t("在线的云节点(含手动下发)")} />
                  <Metric label={$t("启动中")} value={plan.booting} />
                  <Metric label={$t("策略托管")} value={`${plan.managed_live}/${policy?.max_instances ?? "-"}`} />
                  <Metric label={$t("排队任务")} value={plan.queued_tasks} hint={$t("已中断或等待重试的任务,新节点上线后自动接续")} />
                </div>
                <Descriptions size="small" column={1} colon={false} className="autoscale-desc">
                  <Descriptions.Item label={$t("目标节点数")}>
                    {plan.desired}
                    {!plan.in_window && <Tag style={{ marginLeft: 8 }}>{$t("时段外")}</Tag>}
                  </Descriptions.Item>
                  <Descriptions.Item label={$t("最近操作")}>
                    {policy?.last_action ? `${$td(policy.last_action)} · ${formatDateTime(policy.last_action_at)}` : "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label={$t("最近错误")}>
                    {policy?.last_error ? <Text type="danger">{$td(policy.last_error)}</Text> : "-"}
                  </Descriptions.Item>
                  <Descriptions.Item label={$t("下一步")}>
                    {plan.scale_up > 0
                      ? $t("将新开 {0} 台节点", plan.scale_up)
                      : plan.terminate.length > 0
                        ? $t("将销毁 {0} 台实例", plan.terminate.length)
                        : plan.notes.length
                          ? $td(plan.notes[plan.notes.length - 1])
                          : $t("当前无需操作")}
                  </Descriptions.Item>
                </Descriptions>
                <Table
                  size="small"
                  rowKey="node_id"
                  dataSource={status?.managed ?? []}
                  columns={managedColumns}
                  pagination={false}
                  locale={{ emptyText: $t("暂无策略托管的节点") }}
                  scroll={{ y: 200 }}
                />
              </Flex>
            ) : (
              <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} />
            )}
          </Card>
        </Col>
      </Row>
      <Card size="small" title={$t("伸缩事件")} extra={<Text type="secondary">{$t("最近 100 条")}</Text>}>
        <Table
          size="small"
          rowKey="id"
          dataSource={events}
          columns={eventColumns}
          loading={loading && !events.length}
          pagination={{ pageSize: 10, hideOnSinglePage: true, showSizeChanger: false }}
          scroll={{ x: 760 }}
          locale={{ emptyText: $t("暂无伸缩事件") }}
        />
      </Card>
      <Modal open={!!dryRun} title={$t("预演结果")} onCancel={() => setDryRun(null)} footer={<Button onClick={() => setDryRun(null)}>{$t("关闭")}</Button>} width={640}>
        {dryRun && (
          <Flex vertical gap={12}>
            <Text type="secondary">{$t("按已保存的策略计算,不会创建或销毁任何实例。")}</Text>
            {!dryRun.policy.enabled && <Alert type="warning" showIcon title={$t("策略未启用,以下仅为启用后的预计操作")} />}
            <PlanSummary plan={dryRun.plan} listError={dryRun.list_error} />
          </Flex>
        )}
      </Modal>
    </Flex>
  );
}
