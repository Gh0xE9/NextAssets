import { reportError } from "../api/client";
import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import EllipsisText from "../components/EllipsisText";
import { useCurrentProject, setCurrentProjectId } from "../utils/currentProject";
import {
  Button,
  Card,
  Empty,
  Form,
  Input,
  Modal,
  Progress,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import {
  ArrowLeftOutlined,
  CopyOutlined,
  DeleteOutlined,
  AimOutlined,
  EditOutlined,
  FolderOpenOutlined,
  GlobalOutlined,
  PlusOutlined,
  PauseOutlined,
  CaretRightOutlined,
  RedoOutlined,
  StopOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { type DistProject, type DistVuln, type ProjectStats, taskTargets, assetFirstSeen, countryLabel, isIntranetCountry, isUnknownCountry} from "../api/dist";
import PageHeader from "../components/PageHeader";
import { usePerm } from "../hooks/usePerm";
import TaskCreateModal, { TASK_CREATED_EVENT } from "../components/TaskCreateModal";
import StatChips from "../components/StatChips";
import ProjectMonitorPanel from "../components/ProjectMonitor";
import ReportExportButton from "../components/ReportExport";
import {
  type DistAsset,
  type DistScanTask,
  type SourceTaskRef,
  deleteProjectV1,
  listProjectsV1,
  listScanTasks,
  batchScanTasks,
  batchAssets,
  projectAssets,
  projectStats,
  projectVulns,
  updateProjectV1,
} from "../api/dist";

import { TASK_STATUS_MAP, ACTIVE_TASK_STATUS, TaskRowActions, CANCELLABLE, PAUSABLE, RESUMABLE, confirmDeleteTasks, taskIsActive } from "../components/TaskControls";
import SelectionBar from "../components/SelectionBar";
import { downloadCSV, useRowSelection } from "../hooks/useRowSelection";
import { $t, $td } from "../i18n";
import { EngineTags } from "../components/EngineTags";
import { formatDateTime } from "../utils/format";
import {
  ColumnPickerButton,
  InlineSourceTasks,
  pickColumns,
  resultCountColumns,
  useColumnPicker,
  type PickableColumn,
} from "../components/AssetTableKit";

const PROJECT_ASSET_PICKABLE: PickableColumn[] = [
  { key: "ip", title: "IP", locked: true },
  { key: "domain", title: $t("域名") },
  { key: "country", title: $t("国家") },
  { key: "ports", title: $t("端口") },
  { key: "source_tasks", title: $t("来源任务") },
  { key: "count_sensitive", title: $t("敏感信息") },
  { key: "count_api", title: $t("API 接口") },
  { key: "count_urls", title: "URL" },
  { key: "count_js", title: $t("JS 文件") },
  { key: "first_seen", title: $t("首次发现") },
];
const PROJECT_ASSET_DEFAULTS = ["domain", "country", "ports", "source_tasks", "count_sensitive", "count_api", "count_urls", "first_seen"];
const { Text, Paragraph } = Typography;

const STATUS_MAP = TASK_STATUS_MAP;

const VULN_LEVEL_MAP: Record<string, { color: string; label: string }> = {
  critical: { color: "magenta", label: $t("严重") },
  危急: { color: "magenta", label: $t("严重") },
  高: { color: "red", label: $t("高危") },
  中: { color: "orange", label: $t("中危") },
  低: { color: "gold", label: $t("低危") },
  高危: { color: "red", label: $t("高危") },
  high: { color: "red", label: $t("高危") },
  中危: { color: "orange", label: $t("中危") },
  medium: { color: "orange", label: $t("中危") },
  low: { color: "gold", label: $t("低危") },
  低危: { color: "gold", label: $t("低危") },
  info: { color: "blue", label: $t("信息") },
  信息: { color: "blue", label: $t("信息") },
};

function fmtTime(v?: string | null) {
  return formatDateTime(v);
}

function statusTag(status?: string) {
  const info = STATUS_MAP[status ?? ""] ?? { color: "default", label: status ?? "-" };
  return <Tag color={info.color}>{info.label}</Tag>;
}


function vulnLevelTag(v: DistVuln) {
  const key = String(v.level ?? v.severity ?? v.risk ?? "").toLowerCase();
  const info = VULN_LEVEL_MAP[key] ?? { color: "default", label: $td(v.level ?? v.severity ?? "-") };
  return <Tag color={info.color}>{info.label}</Tag>;
}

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
          {t.name || $t("任务 #{0}", t.task_id)}
        </Tag>
      ))}
    </Space>
  );
}

function ProjectDetailPage() {
  const { projectId } = useParams<{ projectId: string }>();
  const navigate = useNavigate();
  const perm = usePerm();
  const [currentProjectId, selectCurrentProject] = useCurrentProject();

  const [project, setProject] = useState<DistProject | null>(null);
  const [stats, setStats] = useState<ProjectStats | null>(null);
  const [statsLoading, setStatsLoading] = useState(false);

  const [tab, setTab] = useState("tasks");
  const [tasks, setTasks] = useState<DistScanTask[]>([]);
  const [tasksLoading, setTasksLoading] = useState(false);
  const [filterStatus, setFilterStatus] = useState<string[]>([]);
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

  const loadMeta = useCallback(async (silent = false) => {
    if (projectId == null) return;
    if (!silent) setStatsLoading(true);
    try {
      const s = await projectStats(projectId);
      setStats(s);
    } catch (err) {
      if (!silent) console.error($t("加载项目统计失败"), err);
    } finally {
      if (!silent) setStatsLoading(false);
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
      console.error($t("加载项目信息失败"), err);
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
        if (!silent) console.error($t("加载任务失败"), err);
      } finally {
        if (!silent) setTasksLoading(false);
      }
    },
    [projectId],
  );

  const loadAssets = useCallback(async (silent = false) => {
    if (projectId == null) return;
    if (!silent) setAssetsLoading(true);
    try {
      const list = await projectAssets(projectId);
      setAssets(Array.isArray(list) ? list : []);
    } catch (err) {
      if (!silent) console.error($t("加载资产失败"), err);
    } finally {
      if (!silent) setAssetsLoading(false);
    }
  }, [projectId]);

  const loadVulns = useCallback(async (silent = false) => {
    if (projectId == null) return;
    if (!silent) setVulnsLoading(true);
    try {
      const list = await projectVulns(projectId);
      setVulns(Array.isArray(list) ? list : []);
    } catch (err) {
      if (!silent) console.error($t("加载漏洞失败"), err);
    } finally {
      if (!silent) setVulnsLoading(false);
    }
  }, [projectId]);

  useEffect(() => {
    void loadProjectInfo();
    void loadMeta();
    void loadTasks();
    void loadAssets();
    void loadVulns();
  }, [loadProjectInfo, loadMeta, loadTasks, loadAssets, loadVulns]);

  useEffect(() => {
    const handler = () => {
      void loadTasks(true);
      void loadMeta(true);
      void loadAssets(true);
      void loadVulns(true);
    };
    window.addEventListener(TASK_CREATED_EVENT, handler);
    return () => window.removeEventListener(TASK_CREATED_EVENT, handler);
  }, [loadTasks, loadMeta, loadAssets, loadVulns]);

  const hasActive = tasks.some((t) => ACTIVE_TASK_STATUS.includes(t.status ?? ""));
  useEffect(() => {
    if (!hasActive) return;
    const timer = setInterval(() => {
      void loadTasks(true);
      void loadAssets(true);
      void loadVulns(true);
      void loadMeta(true);
    }, 5000);
    return () => clearInterval(timer);
  }, [hasActive, loadTasks, loadAssets, loadVulns, loadMeta]);

  useEffect(() => {
    if (!editOpen) return;
    editForm.setFieldsValue({ name: project?.name ?? "", description: project?.description ?? "" });
  }, [editOpen, project, editForm]);

  const handleEditSave = async () => {
    if (projectId == null) return;
    try {
      const values = await editForm.validateFields();
      setEditSaving(true);
      await updateProjectV1(projectId, values);
      message.success($t("项目已更新"));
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
      if (currentProjectId === Number(projectId)) {
        setCurrentProjectId(null);
      }
      message.success($t("项目已删除"));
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
      message.warning($t("暂无可复制的 IP"));
      return;
    }
    try {
      await navigator.clipboard.writeText(ips.join("\n"));
      message.success($t("已复制 {0} 个 IP", ips.length));
    } catch (err) {
      reportError(err, $t("复制失败，请检查浏览器权限"));
    }
  };

  const openEdit = () => {
    setEditOpen(true);
  };

  const filteredTasks = useMemo(
    () =>
      tasks.filter((t) => {
        if (filterStatus.length && !filterStatus.includes(t.status ?? "")) return false;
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

  const taskKey = (r: DistScanTask) => r.id;
  const taskSel = useRowSelection(filteredTasks, taskKey);
  const selectedTasks = filteredTasks.filter((x) => taskSel.selected.includes(x.id));
  const assetRowKey = (r: DistAsset) => String(r.id ?? r.unique_key ?? r.ip ?? r.domain ?? "");
  const assetSel = useRowSelection(filteredAssets, assetRowKey);
  const selectedAssetRows = filteredAssets.filter((a) => assetSel.selected.includes(assetRowKey(a)));
  const selectedAssetIds = selectedAssetRows.map((a) => a.id).filter((id): id is number | string => id != null);

  const runTaskBatch = async (action: "cancel" | "pause" | "resume" | "retry" | "delete") => {
    const ids = selectedTasks
      .filter((t) => {
        const s = t.status ?? "";
        if (action === "cancel") return CANCELLABLE.includes(s);
        if (action === "pause") return PAUSABLE.includes(s);
        if (action === "resume") return RESUMABLE.includes(s);
        if (action === "retry") return s === "failed";
        if (action === "delete") return true;
        return false;
      })
      .map((t) => t.id);
    if (!ids.length) return;
    try {
      const { data } = await batchScanTasks({ action, ids });
      const ok = data.ok ?? 0;
      const fail = data.failed ?? 0;
      if (action === "delete") {
        if (fail === 0) message.success($t("已删除 {0} 个任务", ok));
        else message.warning($t("已删除 {0} 个任务,{1} 个失败", ok, fail));
      } else if (fail === 0) message.success($t("已处理 {0} 个任务", ok));
      else message.warning($t("已处理 {0} 个任务,{1} 个跳过或失败", ok, fail));
      taskSel.clear();
      void loadTasks(true);
    } catch (err) {
      reportError(err, $t("操作失败"));
    }
  };

  const taskColumns = [
    { title: "ID", dataIndex: "id", key: "id", width: 80 },
    {
      title: $t("名称"),
      key: "name",
      width: 200,
      ellipsis: true,
      className: "cell-clip",
      render: (_: unknown, r: DistScanTask) => <EllipsisText value={r.name || $t("任务 #{0}", r.id)} />,
    },
    { title: $t("引擎"), dataIndex: "engine", key: "engine", width: 140, render: (v?: string) => <EngineTags engine={v} /> },
    { title: $t("状态"), dataIndex: "status", key: "status", className: "cell-nowrap", width: 100, render: (v?: string) => statusTag(v) },
    {
      title: $t("进度"),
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
      title: $t("节点"),
      dataIndex: "node_name",
      key: "node_name",
      width: 120,
      ellipsis: true,
      className: "cell-clip",
      render: (v?: string | null) => <EllipsisText value={v || $t("自动分配")} />,
    },
    {
      title: $t("目标"),
      key: "targets",
      width: 220,
      ellipsis: true,
      className: "cell-clip",
      render: (_: unknown, r: DistScanTask) => <EllipsisText value={taskTargets(r).join(", ")} />,
    },
    { title: $t("创建时间"), dataIndex: "created_at", key: "created_at", className: "cell-nowrap", width: 165, render: fmtTime },
    { title: $t("完成"), dataIndex: "finished_at", key: "finished_at", className: "cell-nowrap", width: 165, render: fmtTime },
    {
      title: $t("操作"),
      key: "actions",
      width: 200,
      fixed: "right" as const,
      className: "cell-nowrap",
      render: (_: unknown, r: DistScanTask) => (
        <TaskRowActions task={r} onChanged={() => void loadTasks(true)} onDetail={() => navigate(`/tasks/${r.id}`)} />
      ),
    },
  ];

  const assetPicker = useColumnPicker("project-assets", PROJECT_ASSET_DEFAULTS);
  const assetColumns = [
    {
      title: "IP",
      dataIndex: "ip",
      key: "ip",
      width: 150,
      ellipsis: { showTitle: false },
      render: (v?: string | null, r?: DistAsset) => (
        <EllipsisText value={v} to={r?.id != null ? `/assets/${r.id}` : undefined} />
      ),
    },
    {
      title: $t("域名"),
      dataIndex: "domain",
      key: "domain",
      width: 220,
      ellipsis: { showTitle: false },
      render: (v?: string | null, r?: DistAsset) => (
        <EllipsisText value={v} to={r?.id != null ? `/assets/${r.id}` : undefined} />
      ),
    },
    {
      title: $t("国家"),
      key: "country", className: "cell-nowrap",
      width: 110,
      render: (_: unknown, r: DistAsset) => <Text type={r.country && !isUnknownCountry(String(r.country ?? ""), r.country_code as string | undefined) && !isIntranetCountry(String(r.country ?? ""), r.country_code as string | undefined) ? undefined : "secondary"}>{countryLabel(r.country as string | undefined, r.country_code as string | undefined)}</Text>,
    },
    {
      title: $t("端口"),
      key: "ports",
      width: 220,
      render: (_: unknown, r: DistAsset) => {
        const ports = extractPorts(r);
        if (ports.length === 0) return <Text type="secondary">-</Text>;
        const shown = ports.slice(0, 3);
        return (
          <span className="inline-tags">
            {shown.map((p) => (
              <Tag key={p} color="blue" style={{ marginInlineEnd: 0 }}>{p}</Tag>
            ))}
            {ports.length > shown.length && (
              <Tooltip title={ports.slice(3).join(", ")}>
                <Tag style={{ marginInlineEnd: 0 }}>+{ports.length - shown.length}</Tag>
              </Tooltip>
            )}
          </span>
        );
      },
    },
    {
      title: $t("来源任务"),
      key: "source_tasks",
      width: 220,
      render: (_: unknown, r: DistAsset) => <InlineSourceTasks tasks={r.source_tasks} />,
    },
    ...resultCountColumns<DistAsset>(),
    {
      title: $t("首次发现"),
      key: "first_seen", className: "cell-nowrap",
      width: 165,
      render: (_: unknown, r: DistAsset) => fmtTime(assetFirstSeen(r)),
    },
  ];

  const vulnColumns = [
    { title: $t("等级"), key: "level", width: 90, render: (_: unknown, r: DistVuln) => vulnLevelTag(r) },
    {
      title: $t("名称"),
      key: "name",
      width: 240,
      ellipsis: true,
      render: (_: unknown, r: DistVuln) => $td(r.name || r.title || "-"),
    },
    {
      title: $t("描述"),
      dataIndex: "description",
      key: "description",
      width: 280,
      ellipsis: true,
      render: (v?: string | null) => (v ? $td(v) : <Text type="secondary">-</Text>),
    },
    {
      title: $t("来源任务"),
      key: "source_tasks",
      width: 240,
      render: (_: unknown, r: DistVuln) => <SourceTasksTags tasks={r.source_tasks} />,
    },
    {
      title: $t("时间"),
      key: "time",
      width: 165,
      render: (_: unknown, r: DistVuln) => fmtTime(r.created_at ?? r.first_seen),
    },
  ];

  const t = stats?.tasks;
  const statItems = [
    {
      key: "tasks",
      title: $t("任务"),
      icon: <ThunderboltOutlined style={{ color: "#64748b" }} />,
      value: t?.total ?? 0,
      suffix: (
        <Text type="secondary" style={{ fontSize: 12 }}>
          {$t("运行")} {t?.running ?? 0} {$t("/ 完成")} {t?.completed ?? 0} {$t("/ 失败")} {t?.failed ?? 0}
        </Text>
      ),
    },
    { key: "assets", title: $t("资产"), icon: <FolderOpenOutlined style={{ color: "#64748b" }} />, value: stats?.assets ?? 0 },
    { key: "domains", title: $t("域名"), icon: <GlobalOutlined style={{ color: "#64748b" }} />, value: stats?.domains ?? 0 },
    { key: "ips", title: "IP", icon: <GlobalOutlined style={{ color: "#64748b" }} />, value: stats?.ips ?? 0 },
    { key: "vulns", title: $t("漏洞"), icon: <ThunderboltOutlined style={{ color: "#b91c1c" }} />, color: "#b91c1c", value: stats?.vulns ?? 0 },
  ];

  return (
    <div className="page-fill">
      <PageHeader
        icon={<FolderOpenOutlined />}
        title={project?.name ?? $t("项目 #{0}", projectId)}
        subtitle={project?.description || $t("暂无项目描述")}
        extra={
          <Space wrap>
            <Button icon={<ArrowLeftOutlined />} onClick={() => navigate("/projects")}>
              {$t("项目列表")}
            </Button>
            <Button
              icon={<AimOutlined />}
              disabled={currentProjectId === Number(projectId)}
              onClick={() => {
                selectCurrentProject(Number(projectId));
                message.success($t("已设为当前项目"));
              }}
            >
              {currentProjectId === Number(projectId) ? $t("当前项目") : $t("设为当前项目")}
            </Button>
            {projectId != null && <ReportExportButton scope="project" id={projectId} />}
            {perm.canWrite && (
              <>
                <Button icon={<EditOutlined />} onClick={openEdit}>{$t("编辑")}</Button>
                <Button
                  danger
                  icon={<DeleteOutlined />}
                  onClick={() =>
                    Modal.confirm({
                      title: $t("确认删除该项目？"),
                      content: $t("项目及其扫描数据删除后将无法找回，此操作不可恢复。"),
                      okText: $t("删除"),
                      okType: "danger",
                      cancelText: $t("取消"),
                      onOk: handleDeleteProject,
                    })
                  }
                >
                  {$t("删除")}
                </Button>
              </>
            )}
          </Space>
        }
      />

      <StatChips items={statItems} loading={statsLoading} />

      <Card variant="outlined" className="page-fill-card">
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={[
            {
              key: "tasks",
              label: $t("任务列表（{0}）", tasks.length),
              children: (
                <>
                  <div className="toolbar-row" style={{ marginBottom: 12 }}>
                    <Space wrap>
                      <Select
                        mode="multiple"
                        allowClear
                        maxTagCount="responsive"
                        value={filterStatus}
                        onChange={(v) => setFilterStatus(v)}
                        style={{ minWidth: 180 }}
                        placeholder={$t("全部状态")}
                        options={Object.entries(STATUS_MAP).map(([k, v]) => ({ value: k, label: v.label }))}
                      />
                      <Input.Search
                        allowClear
                        placeholder={$t("按名称搜索任务")}
                        style={{ width: 220, maxWidth: "100%" }}
                        onChange={(e) => setTaskSearch(e.target.value)}
                      />
                    </Space>
                    <Space wrap>
                      <Button icon={<ReloadOutlined />} onClick={() => void loadTasks()} loading={tasksLoading}>{$t("刷新")}</Button>
                      {perm.canWrite && (
                        <Button type="primary" icon={<PlusOutlined />} onClick={() => setCreateOpen(true)}>{$t("创建任务")}</Button>
                      )}
                    </Space>
                  </div>
                  {perm.canWrite && (
                    <SelectionBar count={taskSel.selected.length} onClear={taskSel.clear}>
                      <Button size="small" icon={<PauseOutlined />} disabled={!selectedTasks.some((t) => PAUSABLE.includes(t.status ?? ""))} onClick={() => void runTaskBatch("pause")}>{$t("暂停")}</Button>
                      <Button size="small" icon={<CaretRightOutlined />} disabled={!selectedTasks.some((t) => RESUMABLE.includes(t.status ?? ""))} onClick={() => void runTaskBatch("resume")}>{$t("恢复")}</Button>
                      <Button size="small" icon={<RedoOutlined />} disabled={!selectedTasks.some((t) => (t.status ?? "") === "failed")} onClick={() => void runTaskBatch("retry")}>{$t("重试")}</Button>
                      <Button size="small" danger icon={<StopOutlined />} disabled={!selectedTasks.some((t) => CANCELLABLE.includes(t.status ?? ""))} onClick={() => void runTaskBatch("cancel")}>{$t("取消")}</Button>
                      <Button
                        size="small"
                        danger
                        icon={<DeleteOutlined />}
                        onClick={() =>
                          confirmDeleteTasks({
                            count: selectedTasks.length,
                            hasActive: selectedTasks.some((t) => taskIsActive(t.status)),
                            onOk: () => runTaskBatch("delete"),
                          })
                        }
                      >
                        {$t("删除")}
                      </Button>
                    </SelectionBar>
                  )}
                  <Table
                    rowSelection={perm.canWrite ? taskSel.rowSelection : undefined}
                    dataSource={filteredTasks}
                    columns={taskColumns}
                    rowKey={taskKey}
                    loading={tasksLoading}
                    tableLayout="fixed"
                    pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => $t("共 {0} 个任务", total) }}
                    locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无任务，点击右上角「创建任务」下发扫描")} /> }}
                    scroll={{ x: 1100 }}
                  />
                </>
              ),
            },
            {
              key: "assets",
              label: $t("资产（{0}）", stats?.assets ?? assets.length),
              children: (
                <>
                  <div className="toolbar-row" style={{ marginBottom: 12 }}>
                    <Input.Search
                      allowClear
                      placeholder={$t("搜索 IP / 域名")}
                      style={{ width: 240, maxWidth: "100%" }}
                      onChange={(e) => setAssetSearch(e.target.value)}
                    />
                    <Space wrap>
                      <Button icon={<CopyOutlined />} onClick={handleCopyIps}>{$t("批量复制 IP")}</Button>
                      <Button icon={<ReloadOutlined />} onClick={() => void loadAssets()} loading={assetsLoading}>{$t("刷新")}</Button>
                      <ColumnPickerButton
                        columns={PROJECT_ASSET_PICKABLE}
                        visible={assetPicker.visible}
                        onChange={assetPicker.setVisible}
                        onReset={assetPicker.reset}
                      />
                    </Space>
                  </div>
                  <SelectionBar count={assetSel.selected.length} onClear={assetSel.clear}>
                    <Button size="small" icon={<CopyOutlined />} onClick={() => {
                      const ips = Array.from(new Set(selectedAssetRows.map((a) => a.ip).filter((v): v is string => !!v)));
                      if (!ips.length) { message.warning($t("暂无可复制的 IP")); return; }
                      navigator.clipboard.writeText(ips.join("\n")).then(() => message.success($t("已复制 {0} 个 IP", ips.length))).catch((err) => reportError(err, $t("复制失败，请检查浏览器权限")));
                    }}>{$t("复制 IP")}</Button>
                    <Button size="small" onClick={() => {
                      downloadCSV("assets.csv", ["ID", "IP", $t("域名"), $t("国家")], selectedAssetRows.map((a) => [a.id, a.ip, a.domain, a.country]));
                    }}>{$t("导出选中")}</Button>
                    {perm.canWrite && (
                      <Button size="small" danger icon={<DeleteOutlined />} disabled={!selectedAssetIds.length} onClick={() => {
                        Modal.confirm({
                          title: $t("确认删除选中的 {0} 个资产?", selectedAssetIds.length),
                          content: $t("此操作不可恢复"),
                          okText: $t("删除"), okType: "danger", cancelText: $t("取消"),
                          onOk: async () => {
                            try {
                              const { data } = await batchAssets({ action: "delete", ids: selectedAssetIds });
                              message.success($t("已删除 {0} 个资产", data.ok ?? selectedAssetIds.length));
                              assetSel.clear();
                              void loadAssets();
                            } catch (err) {
                              reportError(err, $t("删除失败"));
                            }
                          },
                        });
                      }}>{$t("删除")}</Button>
                    )}
                  </SelectionBar>
                  <Table
                    rowSelection={assetSel.rowSelection}
                    dataSource={filteredAssets}
                    columns={pickColumns(assetColumns, PROJECT_ASSET_PICKABLE, assetPicker.visible)}
                    className="compact-table"
                    rowKey={assetRowKey}
                    loading={assetsLoading}
                    pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => $t("共 {0} 条资产", total) }}
                    locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无资产，请先下发扫描任务")} /> }}
                    scroll={{ x: "max-content" }}
                    onRow={(r) => ({
                      onClick: () => {
                        if (r.id != null) navigate(`/assets/${r.id}`);
                      },
                      style: r.id != null ? { cursor: "pointer" } : undefined,
                    })}
                  />
                </>
              ),
            },
            {
              key: "vulns",
              label: $t("漏洞（{0}）", stats?.vulns ?? vulns.length),
              children: (
                <>
                  <div style={{ display: "flex", justifyContent: "flex-end", marginBottom: 12 }}>
                    <Button icon={<ReloadOutlined />} onClick={() => void loadVulns()} loading={vulnsLoading}>{$t("刷新")}</Button>
                  </div>
                  <Table
                    dataSource={vulns}
                    columns={vulnColumns}
                    rowKey={(r, i) => String(r.id ?? i)}
                    loading={vulnsLoading}
                    pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => $t("共 {0} 条漏洞", total) }}
                    locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂未发现漏洞")} /> }}
                    scroll={{ x: "max-content" }}
                  />
                </>
              ),
            },
            {
              key: "monitor",
              label: $t("监控与变更"),
              children: projectId != null ? <ProjectMonitorPanel projectId={projectId} /> : null,
            },
          ]}
        />
      </Card>

      <TaskCreateModal
        open={createOpen}
        onClose={() => setCreateOpen(false)}
        fixedProjectId={projectId}
      />

      <Modal
        title={$t("编辑项目")}
        open={editOpen}
        width="min(560px, calc(100vw - 32px))"
        styles={{ body: { maxHeight: "65vh", overflowY: "auto" } }}
        onOk={handleEditSave}
        onCancel={() => setEditOpen(false)}
        okText={$t("保存")}
        cancelText={$t("取消")}
        confirmLoading={editSaving}
        destroyOnHidden
      >
        <Form form={editForm} layout="vertical" style={{ marginTop: 8 }}>
          <Form.Item name="name" label={$t("项目名称")} rules={[{ required: true, message: $t("请输入项目名称") }]}>
            <Input placeholder={$t("项目名称")} maxLength={64} />
          </Form.Item>
          <Form.Item name="description" label={$t("项目描述")}>
            <Input.TextArea rows={4} placeholder={$t("项目目标、范围说明等（可选）")} maxLength={500} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}

export default ProjectDetailPage;
