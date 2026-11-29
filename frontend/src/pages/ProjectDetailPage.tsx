import { reportError } from "../api/client";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { useCurrentProject, setCurrentProjectId } from "../utils/currentProject";
import {
  Button,
  Card,
  Empty,
  Form,
  Input,
  Modal,
  Popconfirm,
  Progress,
  Select,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import {
  CopyOutlined,
  DeleteOutlined,
  AimOutlined,
  EditOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  PlusOutlined,
  ReloadOutlined,
  StopOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { type DistProject, type DistVuln, type ProjectStats } from "../api/dist";
import TaskCreateModal, { TASK_CREATED_EVENT } from "../components/TaskCreateModal";
import StatChips from "../components/StatChips";
import {
  type DistAsset,
  type DistScanTask,
  type SourceTaskRef,
  cancelScanTask,
  deleteProjectV1,
  listProjectsV1,
  listScanTasks,
  projectAssets,
  projectStats,
  projectVulns,
  updateProjectV1,
} from "../api/dist";

const { Text, Paragraph } = Typography;

const STATUS_MAP: Record<string, { color: string; label: string }> = {
  pending: { color: "orange", label: "待执行" },
  dispatched: { color: "blue", label: "已下发" },
  running: { color: "blue", label: "运行中" },
  completed: { color: "green", label: "已完成" },
  failed: { color: "red", label: "失败" },
  cancelled: { color: "default", label: "已取消" },
};

const VULN_LEVEL_MAP: Record<string, { color: string; label: string }> = {
  critical: { color: "magenta", label: "严重" },
  高危: { color: "red", label: "高危" },
  high: { color: "red", label: "高危" },
  中危: { color: "orange", label: "中危" },
  medium: { color: "orange", label: "中危" },
  low: { color: "gold", label: "低危" },
  低危: { color: "gold", label: "低危" },
  info: { color: "blue", label: "信息" },
  信息: { color: "blue", label: "信息" },
};

function fmtTime(v?: string | null) {
  return v ? new Date(v).toLocaleString("zh-CN") : "-";
}

function statusTag(status?: string) {
  const info = STATUS_MAP[status ?? ""] ?? { color: "default", label: status ?? "-" };
  return <Tag color={info.color}>{info.label}</Tag>;
}

function engineTag(engine?: string) {
  if (engine === "fscan") return <Tag color="purple">fscan 引擎</Tag>;
  if (engine === "nextassets") return <Tag color="geekblue">NextAssets 引擎</Tag>;
  return <Tag>{engine ?? "-"}</Tag>;
}

function vulnLevelTag(v: DistVuln) {
  const key = String(v.level ?? v.severity ?? "").toLowerCase();
  const info = VULN_LEVEL_MAP[key] ?? { color: "default", label: v.level ?? v.severity ?? "-" };
  return <Tag color={info.color}>{info.label}</Tag>;
}

/** 提取资产端口列表：优先 ports 字段，其次 context JSON 中的端口信息 */
function extractPorts(asset: DistAsset): string[] {
  const out: string[] = [];
  const pushVal = (v: unknown) => {
    if (v == null) return;
    if (typeof v === "number" || typeof v === "string") {
      const s = String(v).trim();
      if (s) out.push(s);
    } else if (typeof v === "object") {
      const obj = v as Record<string, unknown>;
      const p = obj.port ?? obj.Port;
      if (p != null) out.push(String(p));
    }
  };
  if (Array.isArray(asset.ports)) asset.ports.forEach(pushVal);
  else pushVal(asset.ports ?? asset.port);
  if (out.length === 0 && asset.context != null) {
    try {
      const ctx =
        typeof asset.context === "string"
          ? JSON.parse(asset.context)
          : (asset.context as Record<string, unknown>);
      if (ctx && typeof ctx === "object") {
        const candidates = [ctx.ports, ctx.open_ports, ctx.port];
        candidates.forEach((c) => {
          if (Array.isArray(c)) c.forEach(pushVal);
          else pushVal(c);
        });
      }
    } catch (err) {
      /* context 不是合法 JSON，忽略 */
    }
  }
  return Array.from(new Set(out)).slice(0, 12);
}

function SourceTasksTags({ tasks }: { tasks?: SourceTaskRef[] }) {
  if (!Array.isArray(tasks) || tasks.length === 0) return <Text type="secondary">-</Text>;
  return (
    <Space wrap size={4}>
      {tasks.map((t, i) => (
        <Tag key={`${t.task_id}-${i}`} color="geekblue">
          {t.name || `任务 #${t.task_id}`}
        </Tag>
      ))}
    </Space>
  );
}

function ProjectDetailPage() {
  const { projectId } = useParams<{ projectId: string }>();
  const navigate = useNavigate();
  const [currentProjectId, selectCurrentProject] = useCurrentProject();

  const [project, setProject] = useState<DistProject | null>(null);
  const [stats, setStats] = useState<ProjectStats | null>(null);
  const [statsLoading, setStatsLoading] = useState(false);

  const [tab, setTab] = useState("tasks");
  const [tasks, setTasks] = useState<DistScanTask[]>([]);
  const [tasksLoading, setTasksLoading] = useState(false);
  const [filterStatus, setFilterStatus] = useState("all");
  const [taskSearch, setTaskSearch] = useState("");

  const [assets, setAssets] = useState<DistAsset[]>([]);
  const [assetsLoading, setAssetsLoading] = useState(false);
  const [assetSearch, setAssetSearch] = useState("");

  const [vulns, setVulns] = useState<DistVuln[]>([]);
  const [vulnsLoading, setVulnsLoading] = useState(false);

  const [createOpen, setCreateOpen] = useState(false);
  const [editOpen, setEditOpen] = useState(false);
  const [editSaving, setEditSaving] = useState(false);
  const [editForm] = Form.useForm();

  const loadMeta = useCallback(async () => {
    if (projectId == null) return;
    setStatsLoading(true);
    try {
      const s = await projectStats(projectId);
      setStats(s);
    } catch (err) {
      console.error("加载项目统计失败", err);
    } finally {
      setStatsLoading(false);
    }
  }, [projectId]);

  const loadProjectInfo = useCallback(async () => {
    if (projectId == null) return;
    try {
      const res = await listProjectsV1();
      const list = Array.isArray(res.data?.list) ? res.data.list : [];
      const found = list.find((p) => String(p.id) === String(projectId)) ?? null;
      setProject(found);
    } catch (err) {
      console.error("加载项目信息失败", err);
    }
  }, [projectId]);

  const loadTasks = useCallback(
    async (silent = false) => {
      if (projectId == null) return;
      if (!silent) setTasksLoading(true);
      try {
        const list = await listScanTasks({ project_id: projectId as string | number });
        setTasks(list);
      } catch (err) {
        if (!silent) console.error("加载任务失败", err);
      } finally {
        if (!silent) setTasksLoading(false);
      }
    },
    [projectId],
  );

  const loadAssets = useCallback(async () => {
    if (projectId == null) return;
    setAssetsLoading(true);
    try {
      const list = await projectAssets(projectId);
      setAssets(Array.isArray(list) ? list : []);
    } catch (err) {
      console.error("加载资产失败", err);
    } finally {
      setAssetsLoading(false);
    }
  }, [projectId]);

  const loadVulns = useCallback(async () => {
    if (projectId == null) return;
    setVulnsLoading(true);
    try {
      const list = await projectVulns(projectId);
      setVulns(Array.isArray(list) ? list : []);
    } catch (err) {
      console.error("加载漏洞失败", err);
    } finally {
      setVulnsLoading(false);
    }
  }, [projectId]);

  useEffect(() => {
    loadProjectInfo();
    loadMeta();
    loadTasks();
  }, [loadProjectInfo, loadMeta, loadTasks]);

  useEffect(() => {
    if (tab === "assets" && assets.length === 0 && !assetsLoading) loadAssets();
    if (tab === "vulns" && vulns.length === 0 && !vulnsLoading) loadVulns();
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tab]);

  useEffect(() => {
    const handler = () => {
      loadTasks(true);
      loadMeta();
    };
    window.addEventListener(TASK_CREATED_EVENT, handler);
    return () => window.removeEventListener(TASK_CREATED_EVENT, handler);
  }, [loadTasks, loadMeta]);

  // 运行中任务 5 秒自动刷新
  const hasActive = tasks.some((t) => ["pending", "dispatched", "running"].includes(t.status ?? ""));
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

  const handleEditSave = async () => {
    if (projectId == null) return;
    try {
      const values = await editForm.validateFields();
      setEditSaving(true);
      await updateProjectV1(projectId, values);
      message.success("项目已更新");
      setEditOpen(false);
      loadProjectInfo();
    } catch (err: unknown) {
      if (err && typeof err === "object" && "errorFields" in err) return;
      reportError(err);
    } finally {
      setEditSaving(false);
    }
  };

  const handleDeleteProject = async () => {
    if (projectId == null) return;
    try {
      await deleteProjectV1(projectId);
      message.success("项目已删除");
      navigate("/projects");
    } catch (err) {
      reportError(err);
    }
  };

  const handleCopyIps = async () => {
    const ips = Array.isArray(assets)
      ? Array.from(new Set(assets.map((a) => a.ip).filter((v): v is string => !!v)))
      : [];
    if (ips.length === 0) {
      message.warning("暂无可复制的 IP");
      return;
    }
    try {
      await navigator.clipboard.writeText(ips.join("\n"));
      message.success(`已复制 ${ips.length} 个 IP`);
    } catch (err) {
      reportError(err, "复制失败，请检查浏览器权限");
    }
  };

  const openEdit = () => {
    editForm.setFieldsValue({ name: project?.name, description: project?.description ?? "" });
    setEditOpen(true);
  };

  function getErrMsg(err: unknown): string {
    const e = err as { response?: { data?: { error?: string; message?: string } }; message?: string };
    return e?.response?.data?.error ?? e?.response?.data?.message ?? e?.message ?? "操作失败";
  }

  const filteredTasks = useMemo(
    () =>
      tasks.filter((t) => {
        if (filterStatus !== "all" && (t.status ?? "") !== filterStatus) return false;
        if (taskSearch.trim()) {
          const kw = taskSearch.trim().toLowerCase();
          const hay = `${t.name ?? ""} ${t.id}`.toLowerCase();
          if (!hay.includes(kw)) return false;
        }
        return true;
      }),
    [tasks, filterStatus, taskSearch],
  );

  const filteredAssets = useMemo(() => {
    if (!assetSearch.trim()) return assets;
    const kw = assetSearch.trim().toLowerCase();
    return assets.filter((a) =>
      `${a.ip ?? ""} ${a.domain ?? ""}`.toLowerCase().includes(kw),
    );
  }, [assets, assetSearch]);

  const taskColumns = [
    { title: "ID", dataIndex: "id", key: "id", width: 80 },
    {
      title: "名称",
      key: "name",
      width: 200,
      ellipsis: true,
      render: (_: unknown, r: DistScanTask) => r.name || `任务 #${r.id}`,
    },
    { title: "引擎", dataIndex: "engine", key: "engine", width: 140, render: (v?: string) => engineTag(v) },
    { title: "状态", dataIndex: "status", key: "status", width: 100, render: (v?: string) => statusTag(v) },
    {
      title: "进度",
      dataIndex: "progress",
      key: "progress",
      width: 150,
      render: (v?: number, r?: DistScanTask) => {
        const percent = typeof v === "number" ? Math.min(100, Math.max(0, Math.round(v))) : 0;
        const active = ["running", "dispatched", "pending"].includes(r?.status ?? "");
        return (
          <Progress
            percent={percent}
            size="small"
            status={r?.status === "failed" ? "exception" : active ? "active" : "normal"}
          />
        );
      },
    },
    {
      title: "节点",
      dataIndex: "node_name",
      key: "node_name",
      width: 120,
      render: (v?: string | null) => v || <Text type="secondary">自动分配</Text>,
    },
    {
      title: "目标",
      key: "targets",
      width: 220,
      ellipsis: true,
      render: (_: unknown, r: DistScanTask) =>
        Array.isArray(r.targets) && r.targets.length > 0 ? r.targets.join(", ") : "-",
    },
    { title: "创建", dataIndex: "created_at", key: "created_at", width: 165, render: fmtTime },
    { title: "完成", dataIndex: "finished_at", key: "finished_at", width: 165, render: fmtTime },
    {
      title: "操作",
      key: "actions",
      width: 180,
      render: (_: unknown, r: DistScanTask) => (
        <Space>
          <Button size="small" onClick={() => navigate(`/tasks/${r.id}`)}>详情</Button>
          {["pending", "running", "dispatched"].includes(r.status ?? "") && (
            <Popconfirm title="确认取消该任务？" onConfirm={() => handleCancel(r)} okText="取消任务" cancelText="返回">
              <Button size="small" danger icon={<StopOutlined />}>取消</Button>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  const assetColumns = [
    {
      title: "IP",
      dataIndex: "ip",
      key: "ip",
      width: 150,
      render: (v?: string | null) => v || <Text type="secondary">-</Text>,
    },
    {
      title: "域名",
      dataIndex: "domain",
      key: "domain",
      width: 220,
      ellipsis: true,
      render: (v?: string | null) => v || <Text type="secondary">-</Text>,
    },
    {
      title: "国家",
      key: "country",
      width: 110,
      render: (_: unknown, r: DistAsset) =>
        r.country ? (
          <span>
            {r.country_icon && <span style={{ marginRight: 6 }}>{r.country_icon}</span>}
            {r.country}
          </span>
        ) : (
          <Text type="secondary">-</Text>
        ),
    },
    {
      title: "端口",
      key: "ports",
      width: 220,
      render: (_: unknown, r: DistAsset) => {
        const ports = extractPorts(r);
        if (ports.length === 0) return <Text type="secondary">-</Text>;
        return (
          <Space wrap size={4}>
            {ports.map((p) => (
              <Tag key={p} color="blue">{p}</Tag>
            ))}
          </Space>
        );
      },
    },
    {
      title: "来源任务",
      key: "source_tasks",
      width: 220,
      render: (_: unknown, r: DistAsset) => <SourceTasksTags tasks={r.source_tasks} />,
    },
    {
      title: "首次发现",
      key: "first_seen",
      width: 165,
      render: (_: unknown, r: DistAsset) =>
        fmtTime(r.first_seen ?? (r as { last_seen?: string | null }).last_seen),
    },
  ];

  const vulnColumns = [
    { title: "等级", key: "level", width: 90, render: (_: unknown, r: DistVuln) => vulnLevelTag(r) },
    {
      title: "名称",
      key: "name",
      width: 240,
      ellipsis: true,
      render: (_: unknown, r: DistVuln) => r.name || r.title || "-",
    },
    {
      title: "描述",
      dataIndex: "description",
      key: "description",
      width: 280,
      ellipsis: true,
      render: (v?: string | null) => v || <Text type="secondary">-</Text>,
    },
    {
      title: "来源任务",
      key: "source_tasks",
      width: 240,
      render: (_: unknown, r: DistVuln) => <SourceTasksTags tasks={r.source_tasks} />,
    },
    {
      title: "时间",
      key: "time",
      width: 165,
      render: (_: unknown, r: DistVuln) => fmtTime(r.created_at ?? r.first_seen),
    },
  ];

  const t = stats?.tasks;
  const statItems = [
    {
      key: "tasks",
      title: "任务",
      icon: <ThunderboltOutlined style={{ color: "#1677ff" }} />,
      color: "#1677ff",
      value: t?.total ?? 0,
      suffix: (
        <Text type="secondary" style={{ fontSize: 12 }}>
          运行 {t?.running ?? 0} / 完成 {t?.completed ?? 0} / 失败 {t?.failed ?? 0}
        </Text>
      ),
    },
    { key: "assets", title: "资产", icon: <FolderOpenOutlined style={{ color: "#722ed1" }} />, color: "#722ed1", value: stats?.assets ?? 0 },
    { key: "domains", title: "域名", icon: <GlobalOutlined style={{ color: "#13c2c2" }} />, color: "#13c2c2", value: stats?.domains ?? 0 },
    { key: "ips", title: "IP", icon: <GlobalOutlined style={{ color: "#52c41a" }} />, color: "#52c41a", value: stats?.ips ?? 0 },
    { key: "vulns", title: "漏洞", icon: <ThunderboltOutlined style={{ color: "#fa541c" }} />, color: "#fa541c", value: stats?.vulns ?? 0 },
  ];

  return (
    <div style={{ width: "100%", minWidth: 0 }}>
      {/* 页头 */}
      <div
        style={{
          display: "flex",
          alignItems: "flex-start",
          justifyContent: "space-between",
          marginBottom: 16,
          flexWrap: "wrap",
          gap: 12,
        }}
      >
        <div style={{ minWidth: 0 }}>
          <Space align="center" size={8} wrap>
            <Button type="link" style={{ paddingLeft: 0 }} onClick={() => navigate("/projects")}>
              项目列表
            </Button>
            <Text type="secondary">/</Text>
            <FolderOpenOutlined style={{ fontSize: 22, color: "#1677ff" }} />
            <span style={{ fontSize: 20, fontWeight: 600 }}>{project?.name ?? `项目 #${projectId}`}</span>
          </Space>
          <div style={{ marginTop: 4 }}>
            <Paragraph type="secondary" style={{ marginBottom: 0 }}>
              {project?.description || "暂无项目描述"}
            </Paragraph>
          </div>
        </div>
        <Space wrap>
          <Button
            icon={<AimOutlined />}
            disabled={currentProjectId === Number(projectId)}
            onClick={() => {
              selectCurrentProject(Number(projectId));
              message.success("已设为当前项目");
            }}
          >
            {currentProjectId === Number(projectId) ? "当前项目" : "设为当前项目"}
          </Button>
          <Button icon={<EditOutlined />} onClick={openEdit}>编辑</Button>
          <Button
            danger
            icon={<DeleteOutlined />}
            onClick={() =>
              Modal.confirm({
                title: "确认删除该项目？",
                content: "项目及其扫描数据删除后将无法找回，此操作不可恢复。",
                okText: "删除",
                okType: "danger",
                cancelText: "取消",
                onOk: handleDeleteProject,
              })
            }
          >
            删除
          </Button>
        </Space>
      </div>

      {/* 统计卡片 */}
      <StatChips items={statItems} loading={statsLoading} />

      {/* Tabs */}
      <Card variant="outlined" style={{ minWidth: 0 }}>
        <div
          style={{
            marginBottom: 16,
            display: "flex",
            justifyContent: "space-between",
            alignItems: "center",
            width: "100%",
            flexWrap: "wrap",
            gap: 12,
          }}
        >
          <Space wrap size={4}>
            {[
              { key: "tasks", label: `任务列表（${tasks.length}）` },
              { key: "assets", label: `资产（${stats?.assets ?? assets.length}）` },
              { key: "vulns", label: `漏洞（${stats?.vulns ?? vulns.length}）` },
            ].map((item) => (
              <Button
                key={item.key}
                type={tab === item.key ? "primary" : "text"}
                size="small"
                onClick={() => setTab(item.key)}
              >
                {item.label}
              </Button>
            ))}
          </Space>
          {tab === "tasks" && (
            <Space wrap>
              <Select
                value={filterStatus}
                onChange={(v) => setFilterStatus(v)}
                style={{ minWidth: 130 }}
                options={[
                  { value: "all", label: "全部状态" },
                  ...Object.entries(STATUS_MAP).map(([k, v]) => ({ value: k, label: v.label })),
                ]}
              />
              <Input.Search
                allowClear
                placeholder="按名称搜索任务"
                style={{ width: 220, maxWidth: "100%" }}
                onChange={(e) => setTaskSearch(e.target.value)}
              />
              <Button icon={<ReloadOutlined />} onClick={() => loadTasks()} loading={tasksLoading}>刷新</Button>
              <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>创建任务</Button>
            </Space>
          )}
          {tab === "assets" && (
            <Space wrap>
              <Input.Search
                allowClear
                placeholder="搜索 IP / 域名"
                style={{ width: 220, maxWidth: "100%" }}
                onChange={(e) => setAssetSearch(e.target.value)}
              />
              <Button icon={<CopyOutlined />} onClick={handleCopyIps}>批量复制 IP</Button>
              <Button icon={<ReloadOutlined />} onClick={loadAssets} loading={assetsLoading}>刷新</Button>
            </Space>
          )}
          {tab === "vulns" && (
            <Button icon={<ReloadOutlined />} onClick={loadVulns} loading={vulnsLoading}>刷新</Button>
          )}
        </div>

        {tab === "tasks" && (
          <Table
            dataSource={filteredTasks}
            columns={taskColumns}
            rowKey={(r) => String(r.id)}
            loading={tasksLoading}
            pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => `共 ${total} 个任务` }}
            locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无任务，点击右上角「创建任务」下发扫描" /> }}
            scroll={{ x: "max-content" }}
          />
        )}
        {tab === "assets" && (
          <Table
            dataSource={filteredAssets}
            columns={assetColumns}
            rowKey={(r, i) => String(r.unique_key ?? r.ip ?? r.domain ?? i)}
            loading={assetsLoading}
            pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => `共 ${total} 条资产` }}
            locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无资产，请先下发扫描任务" /> }}
            scroll={{ x: "max-content" }}
          />
        )}
        {tab === "vulns" && (
          <Table
            dataSource={vulns}
            columns={vulnColumns}
            rowKey={(r, i) => String(r.id ?? i)}
            loading={vulnsLoading}
            pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => `共 ${total} 条漏洞` }}
            locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂未发现漏洞" /> }}
            scroll={{ x: "max-content" }}
          />
        )}
      </Card>

      {/* 创建任务（固定当前项目） */}
      <TaskCreateModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        fixedProjectId={projectId}
      />

      {/* 编辑项目 */}
      <Modal
        title="编辑项目"
        open={editOpen}
        width="min(560px, calc(100vw - 32px))"
        styles={{ body: { maxHeight: "65vh", overflowY: "auto" } }}
        onOk={handleEditSave}
        onCancel={() => setEditOpen(false)}
        okText="保存"
        cancelText="取消"
        confirmLoading={editSaving}
        destroyOnClose
      >
        <Form form={editForm} layout="vertical" style={{ marginTop: 8 }}>
          <Form.Item name="name" label="项目名称" rules={[{ required: true, message: "请输入项目名称" }]}>
            <Input placeholder="项目名称" maxLength={64} />
          </Form.Item>
          <Form.Item name="description" label="项目描述">
            <Input.TextArea rows={4} placeholder="项目目标、范围说明等（可选）" maxLength={500} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}

export default ProjectDetailPage;
