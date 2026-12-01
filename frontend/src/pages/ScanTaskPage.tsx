import { reportError } from "../api/client";
import { useCallback, useEffect, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  Button,
  Card,
  Col,
  Input,
  Progress,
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
  PauseOutlined,
  CaretRightOutlined,
  RedoOutlined,
  ThunderboltOutlined,
  DeleteOutlined,
} from "@ant-design/icons";
import {
  type DistProject,
  type DistScanTask,
  type ScanNode,
  listNodes,
  listProjectsV1,
  listScanTasks,
  batchScanTasks,
  taskTargets,
} from "../api/dist";
import TaskCreateModal, { TASK_CREATED_EVENT } from "../components/TaskCreateModal";

import { TASK_STATUS_MAP, ACTIVE_TASK_STATUS, TaskRowActions, CANCELLABLE, PAUSABLE, RESUMABLE, confirmDeleteTasks, taskIsActive } from "../components/TaskControls";
import SelectionBar from "../components/SelectionBar";
import EllipsisText from "../components/EllipsisText";
import { downloadCSV, useRowSelection } from "../hooks/useRowSelection";
import { $t } from "../i18n";
import { EngineTags } from "../components/EngineTags";
import { usePerm } from "../hooks/usePerm";
import { formatDateTime } from "../utils/format";
const { Text } = Typography;

const STATUS_MAP = TASK_STATUS_MAP;

function statusTag(status?: string) {
  const info =
    STATUS_MAP[status ?? ""] ?? { color: "default", label: status ?? "-" };
  return <Tag color={info.color}>{info.label}</Tag>;
}


function getErrMsg(err: unknown): string {
  const e = err as { response?: { data?: { error?: string; message?: string } }; message?: string };
  return e?.response?.data?.error ?? e?.response?.data?.message ?? e?.message ?? $t("操作失败");
}

function ScanTaskPage() {
  const perm = usePerm();
  const navigate = useNavigate();

  const [nodes, setNodes] = useState<ScanNode[]>([]);
  const [projects, setProjects] = useState<DistProject[]>([]);
  const [tasks, setTasks] = useState<DistScanTask[]>([]);
  const [loading, setLoading] = useState(false);

  const [filterProject, setFilterProject] = useState<string[]>([]);
  const [filterStatus, setFilterStatus] = useState<string[]>([]);
  const [filterNode, setFilterNode] = useState<string[]>([]);
  const [nameSearch, setNameSearch] = useState("");

  const [wizardOpen, setWizardOpen] = useState(false);

  const loadNodes = useCallback(async () => {
    try {
      const res = await listNodes();
      setNodes(Array.isArray(res.data) ? res.data : []);
    } catch (err) {
      console.error($t("加载节点失败"), err);
    }
  }, []);

  const loadProjects = useCallback(async () => {
    try {
      const res = await listProjectsV1();
      setProjects(Array.isArray(res.data?.list) ? res.data.list : []);
    } catch (err) {
      console.error($t("加载项目失败"), err);
    }
  }, []);

  const loadTasks = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const list = await listScanTasks(filterProject.length ? { project_id: filterProject } : undefined);
      setTasks(list);
    } catch (err) {
      if (!silent) console.error($t("加载任务中心失败"), err);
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

  
  useEffect(() => {
    const handler = () => loadTasks(true);
    window.addEventListener(TASK_CREATED_EVENT, handler);
    return () => window.removeEventListener(TASK_CREATED_EVENT, handler);
  }, [loadTasks]);

  
  const hasActive = tasks.some((t) =>
    ACTIVE_TASK_STATUS.includes(t.status ?? "")
  );
  useEffect(() => {
    if (!hasActive) return;
    const timer = setInterval(() => loadTasks(true), 5000);
    return () => clearInterval(timer);
  }, [hasActive, loadTasks]);

  const filteredTasks = tasks.filter((t) => {
    if (filterStatus.length && !filterStatus.includes(t.status ?? "")) return false;
    if (filterNode.length && !filterNode.includes(String(t.node_id ?? ""))) return false;
    if (nameSearch.trim()) {
      const kw = nameSearch.trim().toLowerCase();
      const hay = `${t.name ?? ""} ${t.id}`.toLowerCase();
      if (!hay.includes(kw)) return false;
    }
    return true;
  });

  const taskKey = (r: DistScanTask) => r.id;
  const taskSel = useRowSelection(filteredTasks, taskKey);
  const selectedTasks = filteredTasks.filter((t) => taskSel.selected.includes(t.id));
  const canCancel = selectedTasks.some((t) => CANCELLABLE.includes(t.status ?? ""));
  const canPause = selectedTasks.some((t) => PAUSABLE.includes(t.status ?? ""));
  const canResume = selectedTasks.some((t) => RESUMABLE.includes(t.status ?? ""));
  const canRetry = selectedTasks.some((t) => (t.status ?? "") === "failed");

  const runBatch = async (action: "cancel" | "pause" | "resume" | "retry" | "delete") => {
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
  };

  const exportSelectedTasks = () => {
    downloadCSV(
      "tasks.csv",
      ["ID", $t("名称"), $t("项目"), $t("状态"), $t("进度"), $t("节点"), $t("引擎"), $t("目标"), $t("创建时间")],
      selectedTasks.map((t) => [t.id, t.name, t.project_name, t.status, t.progress, t.node_name, t.engine, taskTargets(t).join("; "), t.created_at]),
    );
  };

  const columns = [
    { title: $t("任务 ID"), dataIndex: "id", key: "id", width: 90 },
    {
      title: $t("名称"),
      key: "name",
      width: 200,
      ellipsis: true,
      className: "cell-clip",
      render: (_: unknown, r: DistScanTask) => <EllipsisText value={r.name || $t("任务 #{0}", r.id)} />,
    },
    {
      title: $t("项目"),
      key: "project",
      width: 150,
      ellipsis: true,
      className: "cell-clip",
      render: (_: unknown, r: DistScanTask) =>
        r.project_id != null ? (
          <EllipsisText value={r.project_name || $t("项目 #{0}", r.project_id)} to={`/projects/${r.project_id}`} />
        ) : (
          <EllipsisText value="" />
        ),
    },
    { title: $t("状态"), dataIndex: "status", key: "status", className: "cell-nowrap", width: 100, render: (v?: string) => statusTag(v) },
    {
      title: $t("进度"),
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
      title: $t("节点"),
      dataIndex: "node_name",
      key: "node_name",
      width: 130,
      ellipsis: true,
      className: "cell-clip",
      render: (v?: string | null) => <EllipsisText value={v || $t("自动分配")} />,
    },
    {
      title: $t("引擎"),
      dataIndex: "engine",
      key: "engine",
      width: 140,
      render: (v?: string) => <EngineTags engine={v} />,
    },
    {
      title: $t("目标"),
      key: "targets",
      width: 220,
      ellipsis: true,
      className: "cell-clip",
      render: (_: unknown, r: DistScanTask) => <EllipsisText value={taskTargets(r).join(", ")} />,
    },
    {
      title: $t("创建时间"),
      dataIndex: "created_at",
      key: "created_at", className: "cell-nowrap",
      width: 160,
      render: (v?: string | null) => formatDateTime(v),
    },
    {
      title: $t("完成时间"),
      dataIndex: "finished_at",
      key: "finished_at", className: "cell-nowrap",
      width: 160,
      render: (v?: string | null) => formatDateTime(v),
    },
    {
      title: $t("操作"),
      key: "actions",
      width: 200,
      fixed: "right" as const,
      className: "cell-nowrap",
      render: (_: unknown, record: DistScanTask) => (
        <TaskRowActions task={record} onChanged={() => loadTasks(true)} onDetail={() => navigate(`/tasks/${record.id}`)} />
      ),
    },
  ];

  return (
    <div className="page-fill">
      <div className="page-toolbar">
        <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <ThunderboltOutlined style={{ fontSize: 20, color: "#64748b" }} />
          <span style={{ fontSize: 20, fontWeight: 600 }}>{$t("任务中心")}</span>
          {hasActive && (
            <Tag color="processing">{$t("运行中，每 5 秒自动刷新")}</Tag>
          )}
        </div>
        <Space wrap>
          <Button icon={<ReloadOutlined />} onClick={() => loadTasks()} loading={loading}>
            {$t("刷新")}
          </Button>
          {perm.canWrite && (
            <Button type="primary" icon={<PlusOutlined />} onClick={() => setWizardOpen(true)}>
              {$t("新建扫描")}
            </Button>
          )}
        </Space>
      </div>

      {}
      <Card size="small" className="page-static">
        <Row gutter={[16, 12]} align="middle">
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>{$t("项目：")}</Text>
              <Select
                mode="multiple"
                allowClear
                maxTagCount="responsive"
                value={filterProject}
                onChange={(v) => setFilterProject(v)}
                style={{ flex: 1, minWidth: 0 }}
                placeholder={$t("全部项目")}
                options={projects.map((p) => ({
                  value: String(p.id),
                  label: p.name,
                }))}
              />
            </div>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>{$t("状态：")}</Text>
              <Select
                mode="multiple"
                allowClear
                maxTagCount="responsive"
                value={filterStatus}
                onChange={(v) => setFilterStatus(v)}
                style={{ flex: 1, minWidth: 0 }}
                placeholder={$t("全部状态")}
                options={Object.entries(STATUS_MAP).map(([k, v]) => ({
                  value: k,
                  label: v.label,
                }))}
              />
            </div>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>{$t("节点：")}</Text>
              <Select
                mode="multiple"
                allowClear
                maxTagCount="responsive"
                value={filterNode}
                onChange={(v) => setFilterNode(v)}
                style={{ flex: 1, minWidth: 0 }}
                placeholder={$t("全部节点")}
                options={nodes.map((n) => ({
                  value: String(n.id),
                  label: `${n.name}${n.status === "online" ? $t("（在线）") : $t("（离线）")}`,
                }))}
              />
            </div>
          </Col>
          <Col xs={24} sm={12} md={6}>
            <div style={{ display: "flex", alignItems: "center", gap: 8 }}>
              <Text type="secondary" style={{ flexShrink: 0 }}>{$t("名称：")}</Text>
              <Input
                allowClear
                value={nameSearch}
                onChange={(e) => setNameSearch(e.target.value)}
                placeholder={$t("按名称 / ID 搜索")}
                style={{ flex: 1, minWidth: 0 }}
              />
            </div>
          </Col>
        </Row>
      </Card>

      {}
      <Card className="page-fill-card">
        <SelectionBar count={taskSel.selected.length} onClear={taskSel.clear}>
          <Button size="small" onClick={exportSelectedTasks}>{$t("导出选中")}</Button>
          <Button size="small" icon={<PauseOutlined />} disabled={!canPause} onClick={() => void runBatch("pause")}>{$t("暂停")}</Button>
          <Button size="small" icon={<CaretRightOutlined />} disabled={!canResume} onClick={() => void runBatch("resume")}>{$t("恢复")}</Button>
          <Button size="small" icon={<RedoOutlined />} disabled={!canRetry} onClick={() => void runBatch("retry")}>{$t("重试")}</Button>
          <Button size="small" danger icon={<StopOutlined />} disabled={!canCancel} onClick={() => void runBatch("cancel")}>{$t("取消")}</Button>
          {perm.canWrite && (
            <Button
              size="small"
              danger
              icon={<DeleteOutlined />}
              onClick={() =>
                confirmDeleteTasks({
                  count: selectedTasks.length,
                  hasActive: selectedTasks.some((t) => taskIsActive(t.status)),
                  onOk: () => runBatch("delete"),
                })
              }
            >
              {$t("删除")}
            </Button>
          )}
        </SelectionBar>
        <Table
          rowSelection={taskSel.rowSelection}
          dataSource={filteredTasks}
          columns={columns}
          rowKey={taskKey}
          loading={loading}
          tableLayout="fixed"
          pagination={{
            pageSizeOptions: [10, 20, 50],
            showSizeChanger: true,
            showTotal: (total) => $t("共 {0} 个任务", total),
          }}
          locale={{
            emptyText: (
              <Button type="text" icon={<PlusOutlined />} onClick={() => setWizardOpen(true)}>
                {$t("暂无扫描任务，点击创建")}
              </Button>
            ),
          }}
          scroll={{ x: 1280 }}
        />
      </Card>

      {}
      <TaskCreateModal open={wizardOpen} onClose={() => setWizardOpen(false)} />
    </div>
  );
}

export default ScanTaskPage;
