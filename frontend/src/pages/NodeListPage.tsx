import { reportError } from "../api/client";
import { useCallback, useEffect, useState } from "react";
import {
  Badge,
  Button,
  Card,
  Col,
  Empty,
  Form,
  Input,
  InputNumber,
  Modal,
  Popconfirm,
  Row,
  Select,
  Space,
  Spin,
  Table,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import {
  ClusterOutlined,
  CloudServerOutlined,
  CopyOutlined,
  DeleteOutlined,
  PlusOutlined,
  ReloadOutlined,
  RollbackOutlined,
  UnorderedListOutlined,
} from "@ant-design/icons";
import type { AxiosError } from "axios";
import {
  type CloudInstance,
  type DistScanTask,
  type ScanNode,
  createNode,
  deleteNode,
  getNodeTasks,
  listCloudInstances,
  listNodes,
  provisionCloud,
  revokeNodeToken,
  terminateCloud,
} from "../api/dist";
import { useViewMode, ViewModeSegmented } from "../hooks/useViewMode";

const { Text, Paragraph } = Typography;

const REGION_OPTIONS = [
  { value: "ap-guangzhou", label: "华南 · 广州 (ap-guangzhou)" },
  { value: "ap-shanghai", label: "华东 · 上海 (ap-shanghai)" },
  { value: "ap-beijing", label: "华北 · 北京 (ap-beijing)" },
  { value: "ap-tokyo", label: "亚太 · 东京 (ap-tokyo)" },
  { value: "ap-singapore", label: "亚太 · 新加坡 (ap-singapore)" },
  { value: "ap-seoul", label: "亚太 · 首尔 (ap-seoul)" },
  { value: "ap-frankfurt", label: "欧洲 · 法兰克福 (ap-frankfurt)" },
];

function getErrMsg(err: unknown): string {
  const e = err as AxiosError<{ error?: string; message?: string }>;
  return e?.response?.data?.error ?? e?.response?.data?.message ?? (e as Error)?.message ?? "操作失败";
}

function renderRelativeTime(value?: string | null) {
  if (!value) return <Text type="secondary">-</Text>;
  const t = new Date(value);
  if (isNaN(t.getTime())) return <Text type="secondary">{value}</Text>;
  const diffMs = Date.now() - t.getTime();
  const mins = Math.floor(diffMs / 60000);
  const hours = Math.floor(mins / 60);
  const days = Math.floor(hours / 24);
  let label = "刚刚";
  if (days > 0) label = `${days}天前`;
  else if (hours > 0) label = `${hours}小时前`;
  else if (mins > 0) label = `${mins}分钟前`;
  return (
    <Tooltip title={t.toLocaleString("zh-CN")}>
      <Text>{label}</Text>
    </Tooltip>
  );
}

function copyText(text: string) {
  if (navigator.clipboard?.writeText) {
    navigator.clipboard.writeText(text).then(
      () => message.success("已复制到剪贴板"),
      () => message.error("复制失败，请手动复制")
    );
  } else {
    message.error("当前环境不支持自动复制，请手动复制");
  }
}

function NodeListPage() {
  const [nodes, setNodes] = useState<ScanNode[]>([]);
  const [loading, setLoading] = useState(false);
  const [createOpen, setCreateOpen] = useState(false);
  const [creating, setCreating] = useState(false);
  const [form] = Form.useForm();
  const [viewMode, setViewMode] = useViewMode("nodes", "list");

  // 云主机
  const [cloudForm] = Form.useForm();
  const [provisioning, setProvisioning] = useState(false);
  const [instances, setInstances] = useState<CloudInstance[]>([]);
  const [instanceLoading, setInstanceLoading] = useState(false);
  const [nodeTasks, setNodeTasks] = useState<{ open: boolean; node: ScanNode | null; tasks: DistScanTask[] }>({
    open: false,
    node: null,
    tasks: [],
  });

  const loadNodes = useCallback(async () => {
    try {
      setLoading(true);
      const res = await listNodes();
      setNodes(Array.isArray(res.data) ? res.data : ((res.data as any)?.items ?? []));
    } catch (err) {
      console.error("加载节点列表失败", err);
    } finally {
      setLoading(false);
    }
  }, []);

  const loadInstances = useCallback(async () => {
    try {
      setInstanceLoading(true);
      const res = await listCloudInstances();
      setInstances(Array.isArray(res.data) ? res.data : ((res.data as any)?.items ?? []));
    } catch (err) {
      console.error("加载云主机失败", err);
    } finally {
      setInstanceLoading(false);
    }
  }, []);

  useEffect(() => {
    loadNodes();
    loadInstances();
  }, [loadNodes, loadInstances]);

  const handleCreateNode = async (values: { name: string; region?: string }) => {
    try {
      setCreating(true);
      const res = await createNode({ name: values.name, region: values.region });
      setCreateOpen(false);
      form.resetFields();
      loadNodes();
      const node = res.data ?? ({} as ScanNode);
      const cmd = `docker run -d --network host -e NEXTASSETS_NATS_URL=<NATS_URL> -e NEXTASSETS_NODE_ID=${node.id ?? "<id>"} -e NEXTASSETS_NODE_TOKEN=${node.token ?? "<token>"} gh0xe9/nextassets-scanner:latest agent`;
      Modal.success({
        title: "节点创建成功",
        width: "min(640px, calc(100vw - 32px))",
        okText: "我已保存",
        content: (
          <div style={{ marginTop: 16 }}>
            <Paragraph>
              <Text strong>节点 Token（仅显示一次，请立即保存）：</Text>
            </Paragraph>
            <Space.Compact style={{ width: "100%" }}>
              <Input readOnly value={node.token ?? "-"} />
              <Button icon={<CopyOutlined />} onClick={() => node.token && copyText(node.token)}>
                复制
              </Button>
            </Space.Compact>
            <Paragraph style={{ marginTop: 16 }}>
              <Text strong>启动 Agent 命令：</Text>
            </Paragraph>
            <Space.Compact style={{ width: "100%" }}>
              <Input.TextArea readOnly rows={3} value={cmd} style={{ fontFamily: "monospace", fontSize: 12 }} />
              <Button icon={<CopyOutlined />} onClick={() => copyText(cmd)}>
                复制
              </Button>
            </Space.Compact>
          </div>
        ),
      });
    } catch (err) {
      reportError(err);
    } finally {
      setCreating(false);
    }
  };

  const handleRevoke = async (node: ScanNode) => {
    try {
      const res = await revokeNodeToken(node.id);
      loadNodes();
      const token = res.data?.token;
      if (token) {
        Modal.success({
          title: `已重置节点 ${node.name} 的 Token`,
          width: "min(640px, calc(100vw - 32px))",
          content: (
            <div style={{ marginTop: 16 }}>
              <Paragraph>
                <Text strong>新 Token（仅显示一次，请立即保存）：</Text>
              </Paragraph>
              <Space.Compact style={{ width: "100%" }}>
                <Input readOnly value={token} />
                <Button icon={<CopyOutlined />} onClick={() => copyText(token)}>
                  复制
                </Button>
              </Space.Compact>
            </div>
          ),
        });
      } else {
        message.success("Token 已重置");
      }
    } catch (err) {
      reportError(err);
    }
  };

  const handleDelete = async (node: ScanNode) => {
    try {
      await deleteNode(node.id);
      message.success("节点已删除");
      loadNodes();
    } catch (err) {
      reportError(err);
    }
  };

  const showNodeTasks = async (node: ScanNode) => {
    setNodeTasks({ open: true, node, tasks: [] });
    try {
      const res = await getNodeTasks(node.id);
      setNodeTasks({ open: true, node, tasks: Array.isArray(res.data) ? res.data : [] });
    } catch (err) {
      reportError(err);
    }
  };

  const handleProvision = async (values: { region: string; instance_type: string; count: number }) => {
    try {
      setProvisioning(true);
      await provisionCloud({
        region: values.region,
        instance_type: values.instance_type,
        count: values.count,
      });
      message.success("云主机下发请求已提交");
      setTimeout(loadInstances, 1500);
    } catch (err) {
      reportError(err);
    } finally {
      setProvisioning(false);
    }
  };

  const handleTerminate = async (inst: CloudInstance) => {
    const id = inst.instance_id ?? inst.id;
    if (!id) {
      message.error("实例 ID 缺失，无法销毁");
      return;
    }
    try {
      await terminateCloud([id]);
      message.success("销毁请求已提交");
      setTimeout(loadInstances, 1500);
    } catch (err) {
      reportError(err);
    }
  };

  const nodeColumns = [
    {
      title: "节点名称",
      dataIndex: "name",
      key: "name",
      width: 180,
      render: (v: string, record: ScanNode) => (
        <Space>
          <ClusterOutlined />
          <Text strong>{v ?? "-"}</Text>
          <Text type="secondary" style={{ fontSize: 12 }}>#{record.id}</Text>
        </Space>
      ),
    },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      width: 100,
      render: (v?: string) =>
        v === "online" ? <Tag color="success">在线</Tag> : <Tag color="default">离线</Tag>,
    },
    { title: "区域", dataIndex: "region", key: "region", width: 140, render: (v?: string) => v || "-" },
    { title: "IP", dataIndex: "ip", key: "ip", width: 140, render: (v?: string) => v || "-" },
    { title: "版本", dataIndex: "version", key: "version", width: 100, render: (v?: string) => v || "-" },
    {
      title: "活跃任务",
      dataIndex: "active_tasks",
      key: "active_tasks",
      width: 90,
      render: (v?: number) => v ?? 0,
    },
    {
      title: "最后心跳",
      dataIndex: "last_heartbeat",
      key: "last_heartbeat",
      width: 120,
      render: (v?: string | null) => renderRelativeTime(v),
    },
    {
      title: "操作",
      key: "actions",
      width: 240,
      render: (_: unknown, record: ScanNode) => (
        <Space>
          <Button size="small" icon={<UnorderedListOutlined />} onClick={() => showNodeTasks(record)}>
            查看任务
          </Button>
          <Popconfirm
            title="确认重置该节点的 Token？"
            description="旧 Token 将立即失效"
            onConfirm={() => handleRevoke(record)}
          >
            <Button size="small" icon={<RollbackOutlined />}>重置Token</Button>
          </Popconfirm>
          <Popconfirm
            title="确认删除该节点？"
            description="此操作不可恢复"
            okText="删除"
            okButtonProps={{ danger: true }}
            onConfirm={() => handleDelete(record)}
          >
            <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const instanceColumns = [
    {
      title: "实例 ID",
      key: "instance_id",
      width: 220,
      render: (_: unknown, r: CloudInstance) => <Text copyable>{r.instance_id ?? r.id ?? "-"}</Text>,
    },
    { title: "名称", dataIndex: "name", key: "name", width: 180, render: (v?: string) => v || "-" },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      width: 120,
      render: (v?: string) => {
        const map: Record<string, string> = {
          running: "green",
          pending: "orange",
          stopping: "blue",
          stopped: "default",
          terminating: "red",
          terminated: "red",
        };
        return <Tag color={map[v ?? ""] ?? "default"}>{v || "-"}</Tag>;
      },
    },
    { title: "公网 IP", key: "public_ip", width: 160, render: (_: unknown, r: CloudInstance) => r.public_ip || "-" },
    { title: "区域", dataIndex: "region", key: "region", width: 140, render: (v?: string) => v || "-" },
    {
      title: "操作",
      key: "actions",
      width: 120,
      render: (_: unknown, r: CloudInstance) => (
        <Popconfirm title="确认销毁该实例？" description="实例上的节点将下线" onConfirm={() => handleTerminate(r)}>
          <Button size="small" danger icon={<DeleteOutlined />}>销毁</Button>
        </Popconfirm>
      ),
    },
  ];

  const taskColumns = [
    { title: "任务 ID", dataIndex: "id", key: "id", width: 90 },
    {
      title: "状态",
      dataIndex: "status",
      key: "status",
      width: 110,
      render: (v?: string) => {
        const map: Record<string, { color: string; label: string }> = {
          pending: { color: "orange", label: "待执行" },
          dispatched: { color: "blue", label: "已下发" },
          running: { color: "blue", label: "运行中" },
          completed: { color: "green", label: "已完成" },
          failed: { color: "red", label: "失败" },
          cancelled: { color: "default", label: "已取消" },
        };
        const info = map[v ?? ""] ?? { color: "default", label: v ?? "-" };
        return <Tag color={info.color}>{info.label}</Tag>;
      },
    },
    { title: "节点", dataIndex: "node_name", key: "node_name", width: 120, render: (v?: string) => v || "-" },
    {
      title: "目标",
      key: "targets",
      width: 240,
      ellipsis: true,
      render: (_: unknown, r: DistScanTask) =>
        Array.isArray(r.targets) ? r.targets.join(", ") : "-",
    },
    {
      title: "创建时间",
      dataIndex: "created_at",
      key: "created_at",
      width: 170,
      render: (v?: string | null) => (v ? new Date(v).toLocaleString("zh-CN") : "-"),
    },
  ];

  return (
    <div style={{ width: "100%", minWidth: 0 }}>
      <Card
        title="扫描节点管理"
        style={{ marginBottom: 16, minWidth: 0 }}
        extra={
          <Space wrap>
            <ViewModeSegmented value={viewMode} onChange={setViewMode} />
            <Button icon={<ReloadOutlined />} onClick={() => { loadNodes(); loadInstances(); }} loading={loading}>
              刷新
            </Button>
            <Button
              type="primary"
              icon={<PlusOutlined />}
              onClick={() => setCreateOpen(true)}
            >
              添加节点
            </Button>
          </Space>
        }
      >
        {viewMode === "list" ? (
          <Table
            dataSource={nodes}
            columns={nodeColumns}
            rowKey={(r) => String(r.id)}
            loading={loading}
            pagination={{ pageSize: 10, showTotal: (total) => `共 ${total} 个节点` }}
            scroll={{ x: "max-content" }}
          />
        ) : (
          <Spin spinning={loading}>
            {nodes.length === 0 ? (
              <Empty description="暂无扫描节点" style={{ padding: 40 }} />
            ) : (
              <Row gutter={[16, 16]}>
                {nodes.map((record) => (
                  <Col key={String(record.id)} xs={24} sm={12} xl={8} xxl={6}>
                    <Card
                      size="small"
                      style={{ height: "100%", minWidth: 0 }}
                      title={
                        <Space size={8}>
                          <Badge
                            status={record.status === "online" ? "success" : "default"}
                            text={<Text strong>{record.name ?? "-"}</Text>}
                          />
                          <Text type="secondary" style={{ fontSize: 12 }}>#{record.id}</Text>
                        </Space>
                      }
                    >
                      <Space direction="vertical" size={6} style={{ width: "100%" }}>
                        <Space wrap size={4}>
                          <Tag color={record.status === "online" ? "success" : "default"}>
                            {record.status === "online" ? "在线" : "离线"}
                          </Tag>
                          <Tag>{record.region || "区域未知"}</Tag>
                        </Space>
                        <Text type="secondary" ellipsis style={{ maxWidth: "100%" }}>
                          IP：{record.ip || "-"}
                        </Text>
                        <Text type="secondary">版本：{record.version || "-"}</Text>
                        <Text type="secondary">最后心跳：{renderRelativeTime(record.last_heartbeat)}</Text>
                        <Space wrap size={4} style={{ marginTop: 4 }}>
                          <Button size="small" icon={<UnorderedListOutlined />} onClick={() => showNodeTasks(record)}>
                            任务
                          </Button>
                          <Popconfirm
                            title="确认重置该节点的 Token？"
                            description="旧 Token 将立即失效"
                            onConfirm={() => handleRevoke(record)}
                          >
                            <Button size="small" icon={<RollbackOutlined />}>重置Token</Button>
                          </Popconfirm>
                          <Popconfirm
                            title="确认删除该节点？"
                            description="此操作不可恢复"
                            okText="删除"
                            okButtonProps={{ danger: true }}
                            onConfirm={() => handleDelete(record)}
                          >
                            <Button size="small" danger icon={<DeleteOutlined />}>删除</Button>
                          </Popconfirm>
                        </Space>
                      </Space>
                    </Card>
                  </Col>
                ))}
              </Row>
            )}
          </Spin>
        )}
      </Card>

      <Card
        style={{ minWidth: 0 }}
        title={
          <Space>
            <CloudServerOutlined />
            <span>弹性云节点</span>
          </Space>
        }
        extra={
          <Button size="small" onClick={loadInstances} loading={instanceLoading}>
            刷新实例
          </Button>
        }
      >
        <Form
          form={cloudForm}
          layout="vertical"
          initialValues={{ region: "ap-guangzhou", instance_type: "S5.MEDIUM4", count: 1 }}
          onFinish={handleProvision}
          style={{ marginBottom: 16 }}
        >
          <Row gutter={[16, 12]} align="bottom">
            <Col xs={24} sm={12} md={8} xl={6}>
              <Form.Item name="region" label="区域" rules={[{ required: true, message: "请选择区域" }]} style={{ marginBottom: 0 }}>
                <Select options={REGION_OPTIONS} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
            <Col xs={24} sm={12} md={6} xl={6}>
              <Form.Item name="instance_type" label="实例规格" rules={[{ required: true, message: "请输入实例规格" }]} style={{ marginBottom: 0 }}>
                <Input placeholder="S5.MEDIUM4" style={{ width: "100%" }} />
              </Form.Item>
            </Col>
            <Col xs={24} sm={12} md={4} xl={4}>
              <Form.Item name="count" label="数量" rules={[{ required: true, message: "请输入数量" }]} style={{ marginBottom: 0 }}>
                <InputNumber min={1} max={10} style={{ width: "100%" }} />
              </Form.Item>
            </Col>
            <Col xs={24} sm={12} md={6} xl={6}>
              <Form.Item style={{ marginBottom: 0 }}>
                <Button type="primary" htmlType="submit" loading={provisioning} icon={<CloudServerOutlined />}>
                  一键下发弹性节点
                </Button>
              </Form.Item>
            </Col>
          </Row>
        </Form>

        <Table
          dataSource={instances}
          columns={instanceColumns}
          rowKey={(r) => r.instance_id ?? r.id ?? Math.random().toString()}
          loading={instanceLoading}
          pagination={false}
          scroll={{ x: "max-content" }}
        />
      </Card>

      {/* 添加节点 */}
      <Modal
        title="添加节点"
        open={createOpen}
        width="min(520px, calc(100vw - 32px))"
        styles={{ body: { maxHeight: "65vh", overflowY: "auto" } }}
        onCancel={() => setCreateOpen(false)}
        onOk={() => form.submit()}
        confirmLoading={creating}
        okText="创建"
        cancelText="取消"
        destroyOnClose
      >
        <Form form={form} layout="vertical" onFinish={handleCreateNode}>
          <Form.Item name="name" label="节点名称" rules={[{ required: true, message: "请输入节点名称" }]}>
            <Input placeholder="例如：广州节点-01" />
          </Form.Item>
          <Form.Item name="region" label="区域">
            <Select options={REGION_OPTIONS} placeholder="选择节点所在区域" allowClear />
          </Form.Item>
        </Form>
      </Modal>

      {/* 节点任务 */}
      <Modal
        title={`节点任务 - ${nodeTasks.node?.name ?? ""}`}
        open={nodeTasks.open}
        onCancel={() => setNodeTasks({ open: false, node: null, tasks: [] })}
        footer={null}
        width="min(860px, calc(100vw - 32px))"
        styles={{ body: { maxHeight: "65vh", overflowY: "auto" } }}
      >
        <Table
          dataSource={nodeTasks.tasks}
          columns={taskColumns}
          rowKey={(r) => String(r.id)}
          pagination={{ pageSize: 10 }}
          scroll={{ x: "max-content" }}
          locale={{ emptyText: "该节点暂无任务" }}
        />
      </Modal>
    </div>
  );
}

export default NodeListPage;
