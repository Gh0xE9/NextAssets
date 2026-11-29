import { reportError } from "../api/client";
import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  Button,
  Card,
  Col,
  Input,
  Progress,
  Popconfirm,
  Row,
  Select,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import {
  PlusOutlined,
  ReloadOutlined,
  StopOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import {
  type DistProject,
  type DistScanTask,
  type ScanNode,
  cancelScanTask,
  listNodes,
  listProjectsV1,
  listScanTasks,
} from "../api/dist";
import TaskCreateModal, { TASK_CREATED_EVENT } from "../components/TaskCreateModal";

const { Text } = Typography;

const STATUS_MAP: Record<string, { color: string; label: string }> = {
  pending: { color: "orange", label: "待执行" },
  dispatched: { color: "blue", label: "已下发" },
  running: { color: "blue", label: "运行中" },
  completed: { color: "green", label: "已完成" },
  failed: { color: "red", label: "失败" },
  cancelled: { color: "default", label: "已取消" },
};

function statusTag(status?: string) {
  const info =
    STATUS_MAP[status ?? ""] ?? { color: "default", label: status ?? "-" };
  return <Tag color={info.color}>{info.label}</Tag>;
}

function engineTag(engine?: string) {
  if (engine === "fscan") return <Tag color="purple">fscan 引擎</Tag>;
  if (engine === "nextassets") return <Tag color="geekblue">NextAssets 引擎</Tag>;
  return <Tag>{engine ?? "-"}</Tag>;
}

function getErrMsg(err: unknown): string {
  const e = err as { response?: { data?: { error?: string; message?: string } }; message?: string };
  return e?.response?.data?.error ?? e?.response?.data?.message ?? e?.message ?? "操作失败";
}

function ScanTaskPage() {
  const navigate = useNavigate();

  const [nodes, setNodes] = useState<ScanNode[]>([]);
  const [projects, setProjects] = useState<DistProject[]>([]);
  const [tasks, setTasks] = useState<DistScanTask[]>([]);
  const [loading, setLoading] = useState(false);

  const [filterProject, setFilterProject] = useState<string>("all");
  const [filterStatus, setFilterStatus] = useState<string>("all");
  const [filterNode, setFilterNode] = useState<string>("all");
  const [nameSearch, setNameSearch] = useState("");

  const [wizardOpen, setWizardOpen] = useState(false);

  const loadNodes = useCallback(async () => {
    try {
      const res = await listNodes();
      setNodes(Array.isArray(res.data) ? res.data : []);
    } catch (err) {
      console.error("加载节点失败", err);
    }
  }, []);

  const loadProjects = useCallback(async () => {
    try {
      const res = await listProjectsV1();
      setProjects(Array.isArray(res.data?.list) ? res.data.list : []);
    } catch (err) {
      console.error("加载项目失败", err);
    }
  }, []);

  const loadTasks = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const params =
        filterProject !== "all" ? { project_id: Number(filterProject) } : undefined;
      const list = await listScanTasks(params);
      setTasks(list);
    } catch (err) {
      if (!silent) console.error("加载扫描任务失败", err);
    } finally {
      if (!silent) setLoading(false);
    }
  }, [filterProject]);

  useEffect(() => {
    loadNodes();
    loadProjects();
  }, [loadNodes, loadProjects]);

  useEffect(() => {
    loadTasks();
  }, [loadTasks]);

  // 新任务创建后自动刷新
  useEffect(() => {
    const handler = () => loadTasks(true);
    window.addEventListener(TASK_CREATED_EVENT, handler);
    return () => window.removeEventListener(TASK_CREATED_EVENT, handler);
  }, [loadTasks]);

  // 存在运行中任务时每 5 秒自动刷新
  const hasActive = tasks.some((t) =>
    ["pending", "dispatched", "running"].includes(t.status ?? "")
  );
  useEffect(() => {
    if (!hasActive) return;
    const timer = setInterval(() => loadTasks(true), 5000);
    return () => clearInterval(timer);
  }, [hasActive, loadTasks]);

  const handleCancel = async (task: DistScanTask) => {
    try {
      await cancelScanTask(task.id);
      message.success("取消请求已提交");
      loadTasks(true);
    } catch (err) {
      reportError(err);
    }
  };

  const filteredTasks = tasks.filter((t) => {
    if (filterStatus !== "all" && (t.status ?? "") !== filterStatus) return false;
    if (filterNode !== "all" && String(t.node_id ?? "") !== filterNode) return false;
    if (nameSearch.trim()) {
      const kw = nameSearch.trim().toLowerCase();
      const hay = `${t.name ?? ""} ${t.id}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });

  const columns = [
    { title: "任务 ID", dataIndex: "id", key: "id", width: 90 },
    {
      title: "名称",
      key: "name",
      width: 200,
      ellipsis: true,
      render: (_: unknown, r: DistScanTask) => r.name || `任务 #${r.id}`,
    },
    {
      title: "项目",
      key: "project",
      width: 150,
      ellipsis: true,
      render: (_: unknown, r: DistScanTask) =>
        r.project_id != null ? (
          <Button
            type="link"
            size="small"
            style={{ paddingLeft: 0 }}
            onClick={() => navigate(`/projects/${r.project_id}`)}
          >
            {r.project_name || `项目 #${r.project_id}`}
          </Button>
        ) : (
          <Text type="secondary">-</Text>
        ),
    },
    { title: "状态", dataIndex: "status", key: "status", width: 100, render: (v?: string) => statusTag(v) },
    {
      title: "进度",
      dataIndex: "progress",
      key: "progress",
      width: 150,
      render: (v?: number, record?: DistScanTask) => {
        const percent = typeof v === "number" ? Math.min(100, Math.max(0, Math.round(v))) : 0;
        const active = ["running", "dispatched", "pending"].includes(record?.status ?? "");
        return (
          <Progress
            percent={percent}
            size="small"
            status={record?.status === "failed" ? "exception" : active ? "active" : "normal"}
          />
        );
      },
    },
    {
      title: "节点",
      dataIndex: "node_name",
      key: "node_name",
      width: 130,
      render: (v?: string | null) => v || <Text type="secondary">自动分配</Text>,
    },
    {
      title: "引擎",
      dataIndex: "engine",
      key: "engine",
      width: 140,
      render: (v?: string) => engineTag(v),
    },
    {
      title: "目标",
      key: "targets",
      width: 220,
      ellipsis: true,
      render: (_: unknown, r: DistScanTask) =>
        Array.isArray(r.targets) && r.targets.length > 0 ? r.targets.join(", ") : "-",
    },
    {
      title: "创建时间",
      dataIndex: "created_at",
      key: "created_at",
      width: 160,
      render: (v?: string | null) => (v ? new Date(v).toLocaleString("zh-CN") : "-"),
    },
    {
      title: "完成时间",
      dataIndex: "finished_at",
      key: "finished_at",
      width: 160,
      render: (v?: string | null) => (v ? new Date(v).toLocaleString("zh-CN") : "-"),
    },
    {
      title: "操作",
      key: "actions",
      width: 180,
      render: (_: unknown, record: DistScanTask) => (
        <Space>
          <Button size="small" onClick={() => navigate(`/tasks/${record.id}`)}>
            详情
          </Button>
          {["pending", "running", "dispatched"].includes(record.status ?? "") && (
            <Popconfirm
              title="确认取消该任务？"
              onConfirm={() => handleCancel(record)}
              okText="取消任务"
              cancelText="返回"
            >
              <Button size="small" danger icon={<StopOutlined />}>
                取消
              </Button>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  return (
    <div style={{ width: "100%", minWidth: 0 }}>
      {/* 页头 */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          marginBottom: 16,
          flexWrap: "wrap",
          gap: 12,
        }}
      >
        <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <ThunderboltOutlined style={{ fontSize: 22, color: "#1677ff" }} />
          <span style={{ fontSize: 20, fontWeight: 600 }}>扫描任务</span>
          {hasActive && (
            <Tag color="processing">运行中，每 5 秒自动刷新</Tag>
          )}
        </div>
        <Space wrap>
          <Button icon={<ReloadOutlined />} onClick={() => loadTasks()} loading={loading}>
            刷新
          </Button>
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setWizardOpen(true)}>
            新建扫描
          </Button>
        </Space>
      </div>

      {/* 快速筛选行 */}
      <Card size="small" style={{ marginBottom: 16 }}>
        <Row gutter={[16, 12]} align="middle">
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>项目：</Text>
              <Select
                value={filterProject}
                onChange={(v) => setFilterProject(v)}
                style={{ flex: 1, minWidth: 0 }}
                options={[
                  { value: "all", label: "全部项目" },
                  ...projects.map((p) => ({
                    value: String(p.id),
                    label: p.name,
                  })),
                ]}
              />
            </div>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>状态：</Text>
              <Select
                value={filterStatus}
                onChange={(v) => setFilterStatus(v)}
                style={{ flex: 1, minWidth: 0 }}
                options={[
                  { value: "all", label: "全部状态" },
                  ...Object.entries(STATUS_MAP).map(([k, v]) => ({
                    value: k,
                    label: v.label,
                  })),
                ]}
              />
            </div>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>节点：</Text>
              <Select
                value={filterNode}
                onChange={(v) => setFilterNode(v)}
                style={{ flex: 1, minWidth: 0 }}
                allowClear={false}
                options={[
                  { value: "all", label: "全部节点" },
                  ...nodes.map((n) => ({
                    value: String(n.id),
                    label: `${n.name}${n.status === "online" ? "（在线）" : "（离线）"}`,
                  })),
                ]}
              />
            </div>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>名称：</Text>
              <Input
                allowClear
                value={nameSearch}
                onChange={(e) => setNameSearch(e.target.value)}
                placeholder="按名称 / ID 搜索"
                style={{ flex: 1, minWidth: 0 }}
              />
            </div>
          </Col>
        </Row>
      </Card>

      {/* 任务列表 */}
      <Card style={{ minWidth: 0 }}>
        <Table
          dataSource={filteredTasks}
          columns={columns}
          rowKey={(r) => String(r.id)}
          loading={loading}
          pagination={{
            pageSizeOptions: [10, 20, 50],
            showSizeChanger: true,
            showTotal: (total) => `共 ${total} 个任务`,
          }}
          locale={{
            emptyText: (
              <Button type="text" icon={<PlusOutlined />} onClick={() => setWizardOpen(true)}>
                暂无扫描任务，点击创建
              </Button>
            ),
          }}
          scroll={{ x: "max-content" }}
        />
      </Card>

      {/* 新建扫描（共享组件） */}
      <TaskCreateModal open={wizardOpen} onClose={() => setWizardOpen(false)} />
    </div>
  );
}

export default ScanTaskPage;
