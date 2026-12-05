import { useCallback, useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import {
  Alert,
  AutoComplete,
  Badge,
  Button,
  Card,
  Checkbox,
  Col,
  Dropdown,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Progress,
  Row,
  Segmented,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import type { FormInstance } from "antd/es/form";
import {
  ClusterOutlined,
  CloudServerOutlined,
  CopyOutlined,
  DeleteOutlined,
  EditOutlined,
  KeyOutlined,
  MoreOutlined,
  PlusOutlined,
  ReloadOutlined,
  UnorderedListOutlined,
  CheckCircleOutlined,
  ThunderboltOutlined,
  DeploymentUnitOutlined,
  PauseCircleOutlined,
  PlayCircleOutlined,
} from "@ant-design/icons";
import { reportError } from "../api/client";
import {
  type CloudAccount,
  type CloudAccountError,
  type CloudHostRule,
  type CloudInstance,
  type DistScanTask,
  type NodeConnectInfo,
  type ScanNode,
  createNode,
  deleteNode,
  batchDeleteNodes,
  getNodeTasks,
  listCloudAccounts,
  listCloudHostRules,
  listCloudInstances,
  listNodes,
  provisionCloud,
  revokeNodeToken,
  terminateCloud,
  updateNode,
  enableNode,
  disableNode,
} from "../api/dist";
import { useViewMode, ViewModeSegmented } from "../hooks/useViewMode";
import StatChips from "../components/StatChips";
import AutoScalePanel from "../components/AutoScalePanel";
import PageHeader from "../components/PageHeader";

import { TASK_STATUS_MAP } from "../components/TaskControls";
import { $t } from "../i18n";
import { usePerm } from "../hooks/usePerm";
import SelectionBar from "../components/SelectionBar";
import { useRowSelection } from "../hooks/useRowSelection";
import { formatDateTime, parseTimestamp } from "../utils/format";
const { Text, Paragraph } = Typography;

const REGION_OPTIONS = [
  { value: "ap-guangzhou", label: $t("华南 · 广州 (ap-guangzhou)") },
  { value: "ap-shanghai", label: $t("华东 · 上海 (ap-shanghai)") },
  { value: "ap-beijing", label: $t("华北 · 北京 (ap-beijing)") },
  { value: "ap-hongkong", label: $t("港澳台 · 香港 (ap-hongkong)") },
  { value: "ap-tokyo", label: $t("亚太 · 东京 (ap-tokyo)") },
  { value: "ap-singapore", label: $t("亚太 · 新加坡 (ap-singapore)") },
  { value: "ap-seoul", label: $t("亚太 · 首尔 (ap-seoul)") },
  { value: "na-siliconvalley", label: $t("北美 · 硅谷 (na-siliconvalley)") },
  { value: "eu-frankfurt", label: $t("欧洲 · 法兰克福 (eu-frankfurt)") },
];

const TASK_STATUS = TASK_STATUS_MAP;

function relTime(value?: string | null) {
  if (!value) return <Text type="secondary">{$t("从未")}</Text>;
  const t = parseTimestamp(value);
  if (!t) return <Text type="secondary">-</Text>;
  const secs = Math.max(0, Math.floor((Date.now() - t.getTime()) / 1000));
  let label = $t("刚刚");
  if (secs >= 86400) label = $t("{0} 天前", Math.floor(secs / 86400));
  else if (secs >= 3600) label = $t("{0} 小时前", Math.floor(secs / 3600));
  else if (secs >= 60) label = $t("{0} 分钟前", Math.floor(secs / 60));
  else if (secs >= 10) label = $t("{0} 秒前", secs);
  return (
    <Tooltip title={formatDateTime(t)}>
      <span>{label}</span>
    </Tooltip>
  );
}

function copyText(text: string) {
  if (navigator.clipboard?.writeText) {
    navigator.clipboard.writeText(text).then(
      () => message.success($t("已复制")),
      () => message.error($t("复制失败,请手动选择复制"))
    );
  } else {
    message.warning($t("当前环境不支持自动复制,请手动选择复制"));
  }
}

function nodeEnabled(n: ScanNode) {
  return n.enabled !== false && !n.disabled_at;
}

function statusBadge(status?: string, enabled = true) {
  if (!enabled && status !== "terminated") {
    return <Badge status="warning" text={$t("已停用")} />;
  }
  if (status === "online") return <Badge status="success" text={$t("在线")} />;
  if (status === "terminated") return <Badge status="default" text={$t("已销毁")} />;
  if (status === "offline") return <Badge status="error" text={$t("离线")} />;
  return <Badge status="default" text={$t("未接入")} />;
}

function engineTags(engines?: string) {
  const list = (engines ?? "").split(",").map((s) => s.trim()).filter(Boolean);
  if (!list.length) return <Text type="secondary">-</Text>;
  return (
    <Space size={4} wrap>
      {list.map((e) => (
        <Tag key={e} color={e === "fscan" ? "purple" : "geekblue"} style={{ marginInlineEnd: 0 }}>
          {e === "nextassets" ? $t("内置引擎") : e}
        </Tag>
      ))}
    </Space>
  );
}

function loadBar(n: ScanNode) {
  const active = n.active_tasks ?? 0;
  const max = n.max_tasks ?? 0;
  if (n.status !== "online") return <Text type="secondary">-</Text>;
  if (!max) return <Text>{active} {$t("个任务")}</Text>;
  return (
    <Tooltip title={$t("{0} / {1} 个并发任务", active, max)}>
      <Progress percent={Math.round((active / max) * 100)} size="small" format={() => `${active}/${max}`} style={{ width: 110, margin: 0 }} />
    </Tooltip>
  );
}

function ConnectInfoModal({ info, title, onClose }: { info: NodeConnectInfo | null; title: string; onClose: () => void }) {
  const [mode, setMode] = useState<"docker" | "binary">("docker");
  if (!info) return null;
  const natsURL = info.nats_url || $t("nats://<平台地址>:14222");
  const image = info.scanner_image || "nextassets-scanner:latest";
  const envLines = [
    `NEXTASSETS_NATS_URL=${natsURL}`,
    info.nats_token ? `NEXTASSETS_NATS_TOKEN=${info.nats_token}` : "",
    `NEXTASSETS_NODE_ID=${info.id}`,
    `NEXTASSETS_NODE_TOKEN=${info.token}`,
  ].filter(Boolean);
  const cmd =
    mode === "docker"
      ? [
          "docker run -d --name nextassets-scanner --restart always --network host \\",
          ...envLines.map((l) => `  -e ${l} \\`),
          `  ${image} agent`,
        ].join("\n")
      : [...envLines.map((l) => `export ${l}`), "./nextassets_scanner agent"].join("\n");
  return (
    <Modal
      open
      title={title}
      width="min(720px, calc(100vw - 32px))"
      onCancel={onClose}
      maskClosable={false}
      footer={
        <Button type="primary" onClick={onClose}>
          {$t("我已保存")}
        </Button>
      }
    >
      <Alert
        type="warning"
        showIcon
        style={{ marginBottom: 16 }}
        title={$t("Token 只显示这一次")}
        description={$t("平台只保存 Token 的哈希,关闭后无法再次查看。遗失后可在节点操作中重置 Token。")}
      />
      {info.nats_auth === "node" ? (
        <Alert
          type="success"
          showIcon
          style={{ marginBottom: 16 }}
          title={$t("NATS 节点级凭据:用户 {0},密码即节点 Token", info.nats_user || `node-${info.id}`)}
          description={$t("该凭据只能访问本节点自己的任务、结果、心跳与取消通道;删除节点或重置 Token 后平台会立即断开其现有连接。")}
        />
      ) : (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          title={$t("NATS 共享 Token 模式")}
          description={$t("平台未配置 NATS_CALLOUT_SEED,所有节点共用一个 NATS Token。建议按 README 开启节点级凭据。")}
        />
      )}
      {!info.nats_url && (
        <Alert
          type="info"
          showIcon
          style={{ marginBottom: 16 }}
          title={
            <span>
              {$t("尚未配置节点接入地址,命令中的 NATS 地址为占位符。可在")} <Link to="/settings?tab=scanner">{$t("系统设置 · 扫描节点")}</Link> {$t("中填写。")}
            </span>
          }
        />
      )}
      <Paragraph strong style={{ marginBottom: 6 }}>
        {$t("节点 Token")}
      </Paragraph>
      <Space.Compact style={{ width: "100%", marginBottom: 16 }}>
        <Input readOnly value={info.token} style={{ fontFamily: "monospace" }} />
        <Button icon={<CopyOutlined />} onClick={() => copyText(info.token)}>
          {$t("复制")}
        </Button>
      </Space.Compact>
      <Space style={{ marginBottom: 8, justifyContent: "space-between", width: "100%" }}>
        <Text strong>{$t("启动命令")}</Text>
        <Segmented
          size="small"
          value={mode}
          onChange={(v) => setMode(v as "docker" | "binary")}
          options={[
            { value: "docker", label: "Docker" },
            { value: "binary", label: $t("二进制") },
          ]}
        />
      </Space>
      <pre className="cmd-block">{cmd}</pre>
      <Button icon={<CopyOutlined />} onClick={() => copyText(cmd)} style={{ marginTop: 8 }}>
        {$t("复制命令")}
      </Button>
    </Modal>
  );
}



type HostRuleOption = {
  rule: string;
  cpu: number;
  memory_gib: number;
  accounts: CloudHostRule[];
};

function groupHostRules(items: CloudHostRule[]): HostRuleOption[] {
  const by = new Map<string, HostRuleOption>();
  for (const it of items) {
    if (!it.rule) continue;
    const cur = by.get(it.rule) ?? { rule: it.rule, cpu: it.cpu ?? 0, memory_gib: it.memory_gib ?? 0, accounts: [] };
    cur.accounts.push(it);
    by.set(it.rule, cur);
  }
  return Array.from(by.values()).sort((a, b) => a.cpu - b.cpu || a.memory_gib - b.memory_gib);
}

function CloudProvisionForm({
  form,
  accounts,
  disabled,
  provisioning,
  onFinish,
}: {
  form: FormInstance;
  accounts: CloudAccount[];
  disabled: boolean;
  provisioning: boolean;
  onFinish: (values: { account_ids?: number[]; host_rule?: string; count: number }) => void;
}) {
  const selectedIds = (Form.useWatch("account_ids", form) as number[] | undefined) ?? [];
  const selectedRule = Form.useWatch("host_rule", form) as string | undefined;
  const count = (Form.useWatch("count", form) as number | undefined) ?? 1;
  const [rules, setRules] = useState<HostRuleOption[]>([]);
  const [ruleLoading, setRuleLoading] = useState(false);
  const [ruleErrors, setRuleErrors] = useState<CloudAccountError[]>([]);
  const ready = accounts.filter((a) => a.configured);

  useEffect(() => {
    const ids = selectedIds.filter((id) => accounts.some((a) => a.id === id && a.configured));
    if (!ids.length) {
      setRules([]);
      setRuleErrors([]);
      form.setFieldValue("host_rule", undefined);
      return;
    }
    let cancelled = false;
    setRuleLoading(true);
    listCloudHostRules(ids)
      .then((res) => {
        if (cancelled) return;
        const grouped = groupHostRules(res.data.items ?? []);
        setRules(grouped);
        setRuleErrors(res.data.errors ?? []);
        const cur = form.getFieldValue("host_rule");
        if (cur && !grouped.some((r) => r.rule === cur)) {
          form.setFieldValue("host_rule", undefined);
        }
      })
      .catch((err) => {
        if (!cancelled) {
          setRules([]);
          reportError(err, $t("加载主机规则失败"));
        }
      })
      .finally(() => {
        if (!cancelled) setRuleLoading(false);
      });
    return () => {
      cancelled = true;
    };
  }, [accounts, form, selectedIds.join(",")]);

  const selected = rules.find((r) => r.rule === selectedRule);

  return (
    <Form form={form} layout="vertical" initialValues={{ count: 1 }} onFinish={onFinish} disabled={disabled}>
      <Row gutter={[16, 0]} align="top" className="form-grid">
        <Col xs={24} md={10}>
          <Form.Item
            name="account_ids"
            label={$t("下发账号")}
            rules={[{ required: true, type: "array", min: 1, message: $t("请选择用于下发节点的云账号") }]}
            extra={$t("选择账号后,系统会列出这些账号在云上当前可售的主机规则")}
          >
            <Select
              mode="multiple"
              allowClear
              placeholder={$t("选择用于下发节点的云账号")}
              options={accounts.map((a) => ({
                value: a.id,
                label: `${a.name} (${a.provider === "aws" ? "AWS" : $t("腾讯云")}${a.region ? " · " + a.region : ""})`,
                disabled: !a.configured,
              }))}
            />
          </Form.Item>
        </Col>
        <Col xs={24} md={8}>
          <Form.Item
            name="host_rule"
            label={$t("主机规则")}
            rules={[{ required: true, message: $t("请选择主机规则") }]}
            extra={$t("例如 2C2G 表示 2 核 2G 内存,来自云上真实可售规格")}
          >
            <Select
              showSearch
              loading={ruleLoading}
              placeholder={selectedIds.length ? $t("选择主机规则,例如 2C2G") : $t("请先选择云账号")}
              options={rules.map((r) => ({
                value: r.rule,
                label: `${r.rule} · ${$t("{0} 核 / {1} GB", r.cpu, r.memory_gib)}`,
                title: r.accounts.map((a) => `${a.account_name} (${a.instance_type})`).join(", "),
              }))}
              notFoundContent={ruleLoading ? $t("正在获取云上主机规格") : $t("所选账号暂无可用主机规则")}
            />
          </Form.Item>
        </Col>
        <Col xs={12} md={6}>
          <Form.Item name="count" label={$t("每账号数量")} rules={[{ required: true, message: $t("请输入数量") }]} extra={$t("每个账号创建的实例数量")}>
            <InputNumber min={1} max={10} style={{ width: "100%" }} />
          </Form.Item>
        </Col>
        {ruleErrors.length > 0 && (
          <Col span={24}>
            <Alert
              type="warning"
              showIcon
              style={{ marginBottom: 12 }}
              title={$t("部分账号无法列出主机规则")}
              description={
                <Space orientation="vertical" size={2}>
                  {ruleErrors.map((e) => (
                    <Text key={`${e.account_id}-${e.error}`} type="danger">
                      {$t("账号 {0}: {1}", e.account_name || e.account_id, e.error)}
                    </Text>
                  ))}
                </Space>
              }
            />
          </Col>
        )}
        {selected && (
          <Col span={24}>
            <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>
              {$t("系统将自动选择镜像与网络,并在以下账号下发 {0}: {1}", selected.rule, selected.accounts.map((a) => `${a.account_name} (${a.provider === "aws" ? "AWS" : $t("腾讯云")} · ${a.instance_type})`).join(" / "))}
            </Text>
          </Col>
        )}
        <Col xs={24}>
          <div className="form-actions">
            <Popconfirm
              title={$t("确认开通云节点?")}
              description={$t("将按所选账号分别创建 {0} 规格实例(每个账号 {1} 台),系统会自动配置扫描器,可能产生费用。", selectedRule || "-", count)}
              okText={$t("开通")}
              cancelText={$t("取消")}
              onConfirm={() => form.submit()}
              disabled={!ready.length}
            >
              <Button type="primary" loading={provisioning} icon={<CloudServerOutlined />} disabled={!ready.length}>
                {$t("开通云节点")}
              </Button>
            </Popconfirm>
          </div>
        </Col>
      </Row>
    </Form>
  );
}

function NodeListPage() {
  const perm = usePerm();
  const [nodes, setNodes] = useState<ScanNode[]>([]);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [viewMode, setViewMode] = useViewMode("nodes", "list");
  const [keyword, setKeyword] = useState("");
  const [statusFilter, setStatusFilter] = useState<string>("all");

  const [editing, setEditing] = useState<ScanNode | "new" | null>(null);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();
  const [connect, setConnect] = useState<{ info: NodeConnectInfo; title: string } | null>(null);

  const [nodeTasks, setNodeTasks] = useState<{ node: ScanNode; tasks: DistScanTask[]; loading: boolean } | null>(null);

  
  const [cloudForm] = Form.useForm();
  const [provisioning, setProvisioning] = useState(false);
  const [instances, setInstances] = useState<CloudInstance[]>([]);
  const [cloudConfigured, setCloudConfigured] = useState<boolean | null>(null);
  const [cloudErrors, setCloudErrors] = useState<CloudAccountError[]>([]);
  const [cloudAccounts, setCloudAccounts] = useState<CloudAccount[]>([]);
  const [instanceLoading, setInstanceLoading] = useState(false);
  const [selectedInstances, setSelectedInstances] = useState<string[]>([]);

  const [showArchived, setShowArchived] = useState(false);

  const loadNodes = useCallback(async (silent = false) => {
    try {
      if (!silent) setLoading(true);
      const res = await listNodes({ includeArchived: showArchived || statusFilter === "terminated" });
      setNodes(Array.isArray(res.data) ? res.data : []);
      setLoadError(null);
    } catch (err) {
      const e = err as { response?: { data?: { error?: string } }; message?: string };
      setLoadError(e.response?.data?.error ?? e.message ?? $t("加载节点失败"));
    } finally {
      setLoading(false);
    }
  }, [showArchived, statusFilter]);

  const instanceKey = (r: CloudInstance) => `${r.account_id ?? 0}:${r.instance_id ?? ""}`;

  const loadAccounts = useCallback(async () => {
    try {
      const res = await listCloudAccounts();
      setCloudAccounts(res.data.items ?? []);
    } catch (err) {
      reportError(err, $t("加载云账号失败"));
    }
  }, []);

  const loadInstances = useCallback(async () => {
    try {
      setInstanceLoading(true);
      const res = await listCloudInstances();
      setInstances(res.data?.items ?? []);
      setCloudErrors(res.data?.errors ?? []);
      setCloudConfigured(res.data?.configured !== false);
    } catch (err) {
      reportError(err, $t("查询云主机失败"));
    } finally {
      setInstanceLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadNodes();
    const t = window.setInterval(() => void loadNodes(true), 10000);
    return () => window.clearInterval(t);
  }, [loadNodes]);

  useEffect(() => {
    if (editing === null) return;
    if (editing === "new") {
      form.resetFields();
    } else {
      form.setFieldsValue({ name: editing.name, region: editing.region || undefined, remark: editing.remark });
    }
  }, [editing, form]);

  const stats = useMemo(() => {
    const online = nodes.filter((n) => n.status === "online");
    return {
      total: nodes.length,
      online: online.length,
      active: online.reduce((s, n) => s + (n.active_tasks ?? 0), 0),
      done: nodes.reduce((s, n) => s + (n.completed_tasks ?? 0), 0),
    };
  }, [nodes]);

  const filtered = useMemo(() => {
    const kw = keyword.trim().toLowerCase();
    return nodes.filter((n) => {
      if (statusFilter !== "all") {
        const st = n.status === "online" ? "online" : n.status === "terminated" || n.archived_at ? "terminated" : "offline";
        if (st !== statusFilter) return false;
      }
      if (!kw) return true;
      return [n.name, n.hostname, n.ip, n.region, n.remark].some((v) => (v ?? "").toLowerCase().includes(kw));
    });
  }, [nodes, keyword, statusFilter]);

  const openCreate = () => {
    setEditing("new");
  };
  const openEdit = (n: ScanNode) => {
    setEditing(n);
  };

  const submitNode = async () => {
    let values: Record<string, any>;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    try {
      setSaving(true);
      if (editing === "new") {
        const res = await createNode(values as { name: string; region?: string; remark?: string });
        setConnect({ info: res.data, title: $t("节点「{0}」已创建", res.data.name) });
      } else if (editing) {
        await updateNode(editing.id, { name: values.name, region: values.region ?? "", remark: values.remark ?? "" });
        message.success($t("节点已更新"));
      }
      setEditing(null);
      void loadNodes(true);
    } catch (err) {
      reportError(err, $t("保存节点失败"));
    } finally {
      setSaving(false);
    }
  };

  const handleRevoke = async (n: ScanNode) => {
    try {
      const res = await revokeNodeToken(n.id);
      setConnect({ info: res.data, title: $t("已重置「{0}」的 Token", n.name) });
      void loadNodes(true);
    } catch (err) {
      reportError(err, $t("重置 Token 失败"));
    }
  };

  const [deleteTarget, setDeleteTarget] = useState<ScanNode | null>(null);
  const [deleteForce, setDeleteForce] = useState(false);
  const [deleting, setDeleting] = useState(false);
  const [batchForce, setBatchForce] = useState(false);
  const [batchDeleteOpen, setBatchDeleteOpen] = useState(false);
  const [batchDeleting, setBatchDeleting] = useState(false);

  const handleDelete = async (n: ScanNode, force = false) => {
    try {
      await deleteNode(n.id, force);
      message.success(force ? $t("已强制删除节点「{0}」，未完成任务已重新排队", n.name) : $t("已删除节点「{0}」", n.name));
      void loadNodes(true);
    } catch (err) {
      reportError(err, $t("删除节点失败"));
    }
  };


  const openTasks = async (n: ScanNode) => {
    setNodeTasks({ node: n, tasks: [], loading: true });
    try {
      const res = await getNodeTasks(n.id);
      setNodeTasks({ node: n, tasks: Array.isArray(res.data) ? res.data : [], loading: false });
    } catch (err) {
      reportError(err, $t("加载节点任务失败"));
      setNodeTasks({ node: n, tasks: [], loading: false });
    }
  };


  const usableCount = () =>
    nodes.filter((x) => nodeEnabled(x) && x.status === "online" && !x.archived_at).length;

  const handleEnable = async (n: ScanNode) => {
    try {
      await enableNode(n.id);
      message.success($t("已启用节点「{0}」，恢复加入任务分配", n.name));
      await loadNodes();
    } catch (err) {
      reportError(err, $t("启用节点失败"));
    }
  };

  const confirmDisable = (n: ScanNode) => {
    const last = nodeEnabled(n) && n.status === "online" && usableCount() <= 1;
    Modal.confirm({
      title: $t("停用节点「{0}」?", n.name),
      content: (
        <div>
          <p>{$t("停用后该节点不再分配新的扫描任务。正在执行的任务会继续跑完；尚未开始的任务会回到队列，等待其他可用节点。")}</p>
          {last ? (
            <p style={{ color: "#b45309" }}>{$t("这是当前唯一可分配任务的节点。停用后新的扫描会排队，直到有节点被启用或重新上线。")}</p>
          ) : null}
        </div>
      ),
      okText: $t("停用"),
      okButtonProps: { danger: true, style: { borderRadius: 6, height: 32 } },
      cancelText: $t("取消"),
      onOk: async () => {
        try {
          const res = await disableNode(n.id);
          message.success(
            res.data?.warning
              ? $t("已停用节点「{0}」。{1}", n.name, res.data.warning)
              : $t("已停用节点「{0}」", n.name)
          );
          if (res.data?.warning) message.warning(res.data.warning);
          await loadNodes();
        } catch (err) {
          reportError(err, $t("停用节点失败"));
        }
      },
    });
  };

  const nodeActions = (n: ScanNode) => ({
    items: [
      { key: "tasks", icon: <UnorderedListOutlined />, label: $t("查看任务"), onClick: () => void openTasks(n) },
      ...(perm.canManageNodes
        ? [
            { key: "edit", icon: <EditOutlined />, label: $t("编辑"), onClick: () => openEdit(n) },
            ...(!n.archived_at
              ? [
                  nodeEnabled(n)
                    ? { key: "disable", icon: <PauseCircleOutlined />, label: $t("停用"), onClick: () => confirmDisable(n) }
                    : { key: "enable", icon: <PlayCircleOutlined />, label: $t("启用"), onClick: () => void handleEnable(n) },
                ]
              : []),
            {
              key: "revoke",
              icon: <KeyOutlined />,
              label: $t("重置 Token"),
              onClick: () =>
                Modal.confirm({
                  title: $t("重置「{0}」的 Token?", n.name),
                  content: $t("旧 Token 立即失效,正在运行的节点需要使用新 Token 重新启动。"),
                  okText: $t("重置"),
                  okButtonProps: { danger: true },
                  cancelText: $t("取消"),
                  onOk: () => handleRevoke(n),
                }),
            },
            { type: "divider" as const },
            {
              key: "delete",
              icon: <DeleteOutlined />,
              label: $t("删除"),
              danger: true,
              onClick: () => {
                setDeleteForce(false);
                setDeleteTarget(n);
              },
            },
          ]
        : []),
    ],
  });

  const columns: ColumnsType<ScanNode> = [
    {
      title: $t("节点"),
      key: "name",
      fixed: "left",
      render: (_, n) => (
        <Space orientation="vertical" size={0}>
          <Text strong>{n.name}</Text>
          {n.remark ? (
            <Text type="secondary" style={{ fontSize: 12 }}>
              {n.remark}
            </Text>
          ) : null}
        </Space>
      ),
    },
    { title: $t("状态"), dataIndex: "status", width: 120, render: (v, n) => statusBadge(v, nodeEnabled(n)) },
    {
      title: $t("主机"),
      key: "host",
      render: (_, n) =>
        n.hostname || n.ip ? (
          <Space orientation="vertical" size={0}>
            <Text>{n.hostname || "-"}</Text>
            <Text type="secondary" style={{ fontSize: 12, fontFamily: "var(--na-font-mono)" }}>
              {n.ip || "-"}
            </Text>
          </Space>
        ) : (
          <Text type="secondary">{$t("等待接入")}</Text>
        ),
    },
    { title: $t("区域"), dataIndex: "region", render: (v) => v || <Text type="secondary">-</Text> },
    { title: $t("引擎"), dataIndex: "engines", render: (v) => engineTags(v) },
    { title: $t("负载"), key: "load", render: (_, n) => loadBar(n) },
    {
      title: $t("任务"),
      key: "tasks",
      render: (_, n) => (
        <a onClick={() => void openTasks(n)}>
          <Space size={6}>
            <span>{n.total_tasks ?? 0}</span>
            {(n.completed_tasks ?? 0) > 0 && <Tag color="green">{n.completed_tasks} {$t("完成")}</Tag>}
            {(n.failed_tasks ?? 0) > 0 && <Tag color="red">{n.failed_tasks} {$t("失败")}</Tag>}
          </Space>
        </a>
      ),
    },
    { title: $t("版本"), dataIndex: "version", render: (v) => (v ? <Tag>{v}</Tag> : <Text type="secondary">-</Text>) },
    { title: $t("最后心跳"), dataIndex: "last_heartbeat", render: (v) => relTime(v) },
    {
      title: $t("操作"),
      key: "op",
      fixed: "right",
      width: 120,
      render: (_, n) => (
        <Space size={4}>
          {perm.canManageNodes && (
            <Button type="link" size="small" onClick={() => openEdit(n)}>
              {$t("编辑")}
            </Button>
          )}
          <Dropdown menu={nodeActions(n)} trigger={["click"]}>
            <Button type="text" size="small" icon={<MoreOutlined />} />
          </Dropdown>
        </Space>
      ),
    },
  ];

  const taskColumns: ColumnsType<DistScanTask> = [
    { title: "ID", dataIndex: "id", width: 70 },
    {
      title: $t("任务"),
      dataIndex: "name",
      render: (v, r) => <Link to={`/tasks/${r.id}`}>{v || $t("任务 #{0}", r.id)}</Link>,
    },
    {
      title: $t("状态"),
      dataIndex: "status",
      render: (v: string) => <Tag color={TASK_STATUS[v]?.color}>{TASK_STATUS[v]?.label ?? v}</Tag>,
    },
    { title: $t("进度"), dataIndex: "progress", render: (v) => <Progress percent={v ?? 0} size="small" style={{ width: 100, margin: 0 }} /> },
    { title: $t("引擎"), dataIndex: "engine", render: (v) => engineTags(v) },
    { title: $t("创建时间"), dataIndex: "created_at", render: (v) => relTime(v) },
  ];

  const instanceColumns: ColumnsType<CloudInstance> = [
    { title: $t("实例"), key: "id", render: (_, r) => <Space orientation="vertical" size={0}><Text>{r.instance_name}</Text><Text type="secondary" style={{ fontSize: 12 }}>{r.instance_id}</Text></Space> },
    { title: $t("账号"), key: "account", render: (_, r) => <Space orientation="vertical" size={0}><Text>{r.account_name || "-"}</Text><Text type="secondary" style={{ fontSize: 12 }}>{r.provider === "aws" ? "AWS" : r.provider === "tencent" ? $t("腾讯云") : r.provider || "-"}</Text></Space> },
    { title: $t("规格"), dataIndex: "instance_type" },
    { title: $t("状态"), dataIndex: "instance_state", render: (v: string) => {
      const s = (v || "").toLowerCase();
      return <Tag color={s === "running" || s === "pending" ? "green" : "default"}>{v || "-"}</Tag>;
    } },
    { title: $t("公网 IP"), dataIndex: "public_ip", render: (v) => v || "-" },
    { title: $t("内网 IP"), dataIndex: "private_ip", render: (v) => v || "-" },
    { title: $t("区域"), dataIndex: "region", render: (v) => v || "-" },
    { title: $t("创建时间"), dataIndex: "created_time", render: (v) => relTime(v) },
  ];

  const handleProvision = async (values: { account_ids?: number[]; host_rule?: string; count: number }) => {
    try {
      setProvisioning(true);
      const res = await provisionCloud({ ...values, account_ids: values.account_ids ?? [] });
      const results = (res.data?.nodes ?? []) as { node_id: number; error?: string }[];
      const ok = results.filter((r) => !r.error).length;
      const failed = results.filter((r) => r.error);
      if (failed.length) message.warning($t("成功 {0} 台,失败 {1} 台:{2}", ok, failed.length, failed[0].error));
      else message.success($t("已提交 {0} 台云节点,开机后会自动接入", ok));
      void loadNodes(true);
      void loadInstances();
    } catch (err) {
      reportError(err, $t("开通云节点失败"));
    } finally {
      setProvisioning(false);
    }
  };

  const handleTerminate = async () => {
    try {
      const items = instances
        .filter((r) => selectedInstances.includes(instanceKey(r)))
        .map((r) => ({ account_id: r.account_id, instance_id: r.instance_id || "", region: r.region }));
      await terminateCloud(items);
      message.success($t("销毁请求已提交"));
      setSelectedInstances([]);
      void loadInstances();
    } catch (err) {
      reportError(err, $t("销毁失败"));
    }
  };

  const nodeSel = useRowSelection(filtered, (n: ScanNode) => n.id);
  const handleBatchDeleteNodes = () => {
    if (!nodeSel.selected.length) return;
    setBatchForce(false);
    setBatchDeleteOpen(true);
  };

  const confirmBatchDelete = async () => {
    try {
      setBatchDeleting(true);
      const { data } = await batchDeleteNodes(nodeSel.selected, batchForce);
      const ok = data.ok ?? 0;
      const fail = data.failed ?? 0;
      const requeued = data.requeued ?? 0;
      if (fail === 0) message.success(requeued ? $t("已删除 {0} 个节点，{1} 个未完成任务已重新排队", ok, requeued) : $t("已删除 {0} 个节点", ok));
      else message.warning($t("已删除 {0} 个节点,{1} 个因仍有任务被跳过", ok, fail));
      nodeSel.clear();
      setBatchDeleteOpen(false);
      void loadNodes(true);
    } catch (err) {
      reportError(err, $t("删除节点失败"));
    } finally {
      setBatchDeleting(false);
    }
  };
  const nodeList = loadError ? (
    <Alert type="error" showIcon title={loadError} action={<Button size="small" onClick={() => void loadNodes()}>{$t("重试")}</Button>} />
  ) : !loading && nodes.length === 0 ? (
    <Empty
      image={Empty.PRESENTED_IMAGE_SIMPLE}
      description={
        <Space orientation="vertical" size={4}>
          <Text>{$t("还没有扫描节点")}</Text>
          <Text type="secondary">{$t("添加节点后,在任意主机上运行生成的启动命令即可接入")}</Text>
        </Space>
      }
    >
      {perm.canManageNodes && (
      <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
        {$t("添加节点")}
      </Button>
      )}
    </Empty>
  ) : viewMode === "list" ? (
    <>
    {perm.canManageNodes && (
      <SelectionBar count={nodeSel.selected.length} onClear={nodeSel.clear}>
        <Button size="small" danger icon={<DeleteOutlined />} onClick={handleBatchDeleteNodes}>{$t("删除")}</Button>
      </SelectionBar>
    )}
    <Table
      rowSelection={perm.canManageNodes ? nodeSel.rowSelection : undefined}
      dataSource={filtered}
      columns={columns}
      rowKey={(r) => r.id}
      loading={loading}
      pagination={filtered.length > 20 ? { pageSize: 20 } : false}
      scroll={{ x: "max-content" }}
      locale={{ emptyText: $t("没有匹配的节点") }}
    />
    </>
  ) : (
    <>
    {perm.canManageNodes && (
      <SelectionBar count={nodeSel.selected.length} onClear={nodeSel.clear}>
        <Button size="small" danger icon={<DeleteOutlined />} onClick={handleBatchDeleteNodes}>{$t("删除")}</Button>
      </SelectionBar>
    )}
    <Row gutter={[16, 16]}>
      {filtered.map((n) => (
        <Col key={n.id} xs={24} sm={12} xl={8} xxl={6}>
          <Card
            size="small"
            className="node-card"
            title={
              <Space>
                {perm.canManageNodes && (
                  <Checkbox
                    checked={nodeSel.selected.includes(n.id)}
                    onChange={(e) => nodeSel.rowSelection.onSelect(n, e.target.checked, [], e.nativeEvent)}
                    onClick={(e) => e.stopPropagation()}
                  />
                )}
                <ClusterOutlined />
                <span>{n.name}</span>
              </Space>
            }
            extra={
              <Dropdown menu={nodeActions(n)} trigger={["click"]}>
                <Button type="text" size="small" icon={<MoreOutlined />} />
              </Dropdown>
            }
          >
            <div className="node-card-row">{statusBadge(n.status, nodeEnabled(n))}<span>{relTime(n.last_heartbeat)}</span></div>
            <div className="node-card-row"><Text type="secondary">{$t("主机")}</Text><span>{n.hostname || "-"} {n.ip ? `· ${n.ip}` : ""}</span></div>
            <div className="node-card-row"><Text type="secondary">{$t("区域")}</Text><span>{n.region || "-"}</span></div>
            <div className="node-card-row"><Text type="secondary">{$t("引擎")}</Text>{engineTags(n.engines)}</div>
            <div className="node-card-row"><Text type="secondary">{$t("负载")}</Text>{loadBar(n)}</div>
            <div className="node-card-row">
              <Text type="secondary">{$t("任务")}</Text>
              <a onClick={() => void openTasks(n)}>{n.total_tasks ?? 0} {$t("个(完成")} {n.completed_tasks ?? 0})</a>
            </div>
          </Card>
        </Col>
      ))}
      {filtered.length === 0 && (
        <Col span={24}>
          <Empty description={$t("没有匹配的节点")} />
        </Col>
      )}
    </Row>
    </>
  );

  return (
    <div className="page-stack">
      <PageHeader
        icon={<ClusterOutlined />}
        title={$t("分布式节点")}
        extra={
          <Space wrap>
            <Button icon={<ReloadOutlined />} onClick={() => void loadNodes()} loading={loading}>
              {$t("刷新")}
            </Button>
            {perm.canManageNodes && (
              <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
                {$t("添加节点")}
              </Button>
            )}
          </Space>
        }
      />
      <StatChips
        loading={loading && nodes.length === 0}
        items={[
          { key: "total", title: $t("节点总数"), value: stats.total, icon: <ClusterOutlined /> },
          { key: "online", title: $t("在线节点"), value: stats.online, icon: <CheckCircleOutlined />, color: stats.online ? "#15803d" : undefined },
          { key: "active", title: $t("运行中任务"), value: stats.active, icon: <ThunderboltOutlined /> },
          { key: "done", title: $t("累计完成任务"), value: stats.done, icon: <UnorderedListOutlined /> },
        ]}
      />
      <Card styles={{ body: { paddingTop: 8 } }}>
        <Tabs
          defaultActiveKey="nodes"
          onChange={(k) => {
            if (k === "cloud" && cloudConfigured === null) {
              void loadAccounts();
              void loadInstances();
            }
          }}
          items={[
            {
              key: "nodes",
              label: (
                <Space>
                  <ClusterOutlined />
                  {$t("扫描节点")}
                </Space>
              ),
              children: (
                <>
                  {nodes.length > 0 && (
                    <div className="toolbar-row">
                      <Space wrap>
                        <Input.Search
                          allowClear
                          placeholder={$t("搜索名称 / 主机 / IP / 备注")}
                          style={{ width: 260 }}
                          onChange={(e) => setKeyword(e.target.value)}
                        />
                        <Segmented
                          value={statusFilter}
                          onChange={(v) => setStatusFilter(String(v))}
                          options={[
                            { value: "all", label: $t("全部 {0}", nodes.length) },
                            { value: "online", label: $t("在线 {0}", stats.online) },
                            { value: "offline", label: $t("离线 {0}", nodes.filter((n) => n.status !== "online" && n.status !== "terminated" && !n.archived_at).length) },
                            { value: "terminated", label: $t("已销毁 {0}", nodes.filter((n) => n.status === "terminated" || n.archived_at).length) },
                          ]}
                        />
                        <Switch
                          size="small"
                          checked={showArchived || statusFilter === "terminated"}
                          onChange={(v) => {
                            setShowArchived(v);
                            if (!v && statusFilter === "terminated") setStatusFilter("all");
                          }}
                        />
                        <span>{$t("显示已销毁")}</span>
                      </Space>
                      <ViewModeSegmented value={viewMode} onChange={setViewMode} />
                    </div>
                  )}
                  {nodeList}
                </>
              ),
            },
            ...(perm.canManageNodes
              ? [
                  {
                    key: "cloud",
                    label: (
                      <Space>
                        <CloudServerOutlined />
                        {$t("云节点")}
                      </Space>
                    ),
                    children: (
                      <>
                        {cloudConfigured === false && (
                          <Alert
                            type="info"
                            showIcon
                            style={{ marginBottom: 16 }}
                            title={<span>{$t("尚未配置云账号。请先在")} <Link to="/settings?tab=cloud">{$t("系统设置 · 云节点")}</Link> {$t("中添加腾讯云或 AWS 账号。")}</span>}
                          />
                        )}
                        {cloudErrors.length > 0 && (
                          <Alert
                            type="warning"
                            showIcon
                            style={{ marginBottom: 16 }}
                            title={$t("部分账号查询失败")}
                            description={
                              <Space orientation="vertical" size={2}>
                                {cloudErrors.map((e) => (
                                  <Text key={`${e.account_id}-${e.error}`} type="danger">
                                    {$t("账号 {0}: {1}", e.account_name || e.account_id, e.error)}
                                  </Text>
                                ))}
                              </Space>
                            }
                          />
                        )}
                        <CloudProvisionForm
                          form={cloudForm}
                          accounts={cloudAccounts}
                          disabled={cloudConfigured === false}
                          provisioning={provisioning}
                          onFinish={handleProvision}
                        />
                        <div className="toolbar-row cloud-instances-head">
                          <Space size={8} align="baseline" wrap>
                            <Text strong>{$t("云上实例")}</Text>
                            <Text type="secondary">{$t("名称以 nextassets-scanner 开头的实例")}</Text>
                          </Space>
                          <Space size={8}>
                            <Button icon={<ReloadOutlined />} onClick={() => void loadInstances()} loading={instanceLoading}>
                              {$t("刷新")}
                            </Button>
                          </Space>
                        </div>
                        <SelectionBar count={selectedInstances.length} onClear={() => setSelectedInstances([])}>
                          <Popconfirm
                            title={$t("销毁选中的 {0} 台实例?", selectedInstances.length)}
                            okText={$t("销毁")}
                            okButtonProps={{ danger: true }}
                            cancelText={$t("取消")}
                            onConfirm={() => void handleTerminate()}
                          >
                            <Button size="small" danger icon={<DeleteOutlined />}>{$t("销毁")}</Button>
                          </Popconfirm>
                        </SelectionBar>
                        <Table
                          dataSource={instances}
                          columns={instanceColumns}
                          rowKey={(r) => instanceKey(r)}
                          loading={instanceLoading}
                          pagination={false}
                          scroll={{ x: "max-content" }}
                          rowSelection={{ selectedRowKeys: selectedInstances, onChange: (k) => setSelectedInstances(k as string[]) }}
                          locale={{ emptyText: cloudConfigured === false ? $t("未配置云凭证") : $t("暂无云主机") }}
                        />
                      </>
                    ),
                  },
                  {
                    key: "autoscale",
                    label: (
                      <Space>
                        <DeploymentUnitOutlined />
                        {$t("伸缩策略")}
                      </Space>
                    ),
                    children: <AutoScalePanel />,
                  },
                ]
              : []),
          ]}
        />
      </Card>

      <Modal
        title={editing === "new" ? $t("添加扫描节点") : $t("编辑节点")}
        open={editing !== null}
        onCancel={() => setEditing(null)}
        onOk={() => void submitNode()}
        confirmLoading={saving}
        okText={editing === "new" ? $t("创建并生成接入命令") : $t("保存")}
        cancelText={$t("取消")}
        destroyOnHidden
        width="min(520px, calc(100vw - 32px))"
      >
        <Form form={form} layout="vertical" preserve={false}>
          <Form.Item
            name="name"
            label={$t("节点名称")}
            rules={[
              { required: true, whitespace: true, message: $t("请输入节点名称") },
              { max: 100, message: $t("不超过 100 个字符") },
            ]}
          >
            <Input placeholder={$t("例如:东京-01")} maxLength={100} />
          </Form.Item>
          <Form.Item name="region" label={$t("区域")} extra={$t("可选择或直接输入,例如 机房A")}>
            <AutoComplete
              allowClear
              placeholder={$t("节点所在区域")}
              options={REGION_OPTIONS}
              filterOption={(input, opt) => (opt?.label ?? "").toString().toLowerCase().includes(input.toLowerCase())}
            />
          </Form.Item>
          <Form.Item name="remark" label={$t("备注")} rules={[{ max: 500, message: $t("不超过 500 个字符") }]}>
            <Input.TextArea rows={2} placeholder={$t("用途、所在网络等")} maxLength={500} showCount />
          </Form.Item>
        </Form>
      </Modal>

      <ConnectInfoModal info={connect?.info ?? null} title={connect?.title ?? ""} onClose={() => setConnect(null)} />

      <Modal
        title={$t("节点任务 · {0}", nodeTasks?.node.name ?? "")}
        open={nodeTasks !== null}
        onCancel={() => setNodeTasks(null)}
        footer={null}
        width="min(860px, calc(100vw - 32px))"
      >
        <Table
          dataSource={nodeTasks?.tasks ?? []}
          columns={taskColumns}
          rowKey={(r) => String(r.id)}
          loading={nodeTasks?.loading}
          pagination={{ pageSize: 10, hideOnSinglePage: true }}
          scroll={{ x: "max-content" }}
          locale={{ emptyText: $t("该节点暂无任务") }}
        />
      </Modal>

      <Modal
        title={deleteTarget ? $t("删除节点「{0}」?", deleteTarget.name) : $t("删除节点")}
        open={!!deleteTarget}
        onCancel={() => setDeleteTarget(null)}
        okText={deleteForce ? $t("强制删除并重新排队") : $t("删除")}
        okButtonProps={{ danger: true }}
        confirmLoading={deleting}
        onOk={async () => {
          if (!deleteTarget) return;
          setDeleting(true);
          try {
            await handleDelete(deleteTarget, deleteForce);
            setDeleteTarget(null);
          } finally {
            setDeleting(false);
          }
        }}
      >
        <p>{$t("删除后该节点无法再接入平台。")}</p>
        <Checkbox checked={deleteForce} onChange={(e) => setDeleteForce(e.target.checked)}>
          {$t("强制删除：即使还有未完成任务也删除，并把未完成工作重新排队到其他节点")}
        </Checkbox>
      </Modal>

      <Modal
        title={$t("确认删除选中的 {0} 个节点?", nodeSel.selected.length)}
        open={batchDeleteOpen}
        onCancel={() => setBatchDeleteOpen(false)}
        okText={batchForce ? $t("强制删除并重新排队") : $t("删除")}
        okButtonProps={{ danger: true }}
        confirmLoading={batchDeleting}
        onOk={() => void confirmBatchDelete()}
      >
        <p>{$t("默认会跳过仍有未完成任务的节点。")}</p>
        <Checkbox checked={batchForce} onChange={(e) => setBatchForce(e.target.checked)}>
          {$t("强制删除这些节点，并把未完成工作重新排队")}
        </Checkbox>
      </Modal>
    </div>
  );
}

export default NodeListPage;
