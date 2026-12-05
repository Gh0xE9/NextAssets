import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import {
  Alert,
  Button,
  Card,
  Descriptions,
  message,
  Modal,
  Empty,
  Progress,
  Space,
  Spin,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import { ArrowLeftOutlined, CopyOutlined, DeleteOutlined, ReloadOutlined, ThunderboltOutlined } from "@ant-design/icons";
import PageHeader from "../components/PageHeader";
import { reportError } from "../api/client";
import SelectionBar from "../components/SelectionBar";
import { downloadCSV, useRowSelection } from "../hooks/useRowSelection";
import StatChips from "../components/StatChips";
import {
  type DistAsset,
  type DistScanTask,
  type DistTaskLog,
  type SourceTaskRef,
  type DistVuln,
  getScanTask,
  deleteScanTask,
  taskAssets,
  taskVulns, assetBrief, assetFirstSeen, countryLabel, batchAssets, isIntranetCountry, isUnknownCountry} from "../api/dist";

import { TASK_STATUS_MAP, ACTIVE_TASK_STATUS, TaskControlButtons, confirmDeleteTasks, taskIsActive } from "../components/TaskControls";
import { usePerm } from "../hooks/usePerm";
import ReportExportButton from "../components/ReportExport";
import { $t, $td } from "../i18n";
import { EngineTags } from "../components/EngineTags";
import { formatDateTime } from "../utils/format";
import { summarizePortList } from "../utils/ports";
import EllipsisText from "../components/EllipsisText";
import {
  ColumnPickerButton,
  InlineSourceTasks,
  pickColumns,
  resultCountColumns,
  useColumnPicker,
  type PickableColumn,
} from "../components/AssetTableKit";

const TASK_ASSET_PICKABLE: PickableColumn[] = [
  { key: "ip", title: "IP", locked: true },
  { key: "domain", title: $t("域名") },
  { key: "brief_port", title: $t("端口 / 服务") },
  { key: "brief_title", title: $t("标题") },
  { key: "country", title: $t("国家") },
  { key: "source_tasks", title: $t("来源任务") },
  { key: "count_sensitive", title: $t("敏感信息") },
  { key: "count_api", title: $t("API 接口") },
  { key: "count_urls", title: "URL" },
  { key: "count_js", title: $t("JS 文件") },
  { key: "first_seen", title: $t("首次发现") },
];
const TASK_ASSET_DEFAULTS = ["domain", "brief_port", "brief_title", "country", "source_tasks", "count_sensitive", "count_api", "count_urls", "first_seen"];
const { Text } = Typography;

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

const EMPTY = <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无数据")} />;

function parseTaskParams(raw: unknown): Record<string, unknown> {
  if (typeof raw === "string" && raw.trim()) {
    try {
      const obj = JSON.parse(raw) as unknown;
      if (obj && typeof obj === "object" && !Array.isArray(obj)) {
        return obj as Record<string, unknown>;
      }
    } catch {
      
    }
    return {};
  }
  if (raw && typeof raw === "object" && !Array.isArray(raw)) {
    return raw as Record<string, unknown>;
  }
  return {};
}

function TaskDetailPage() {
  const { taskId } = useParams<{ taskId: string }>();
  const navigate = useNavigate();
  const perm = usePerm();

  const [task, setTask] = useState<DistScanTask | null>(null);
  const [loading, setLoading] = useState(false);
  const [tab, setTab] = useState("assets");

  const [assets, setAssets] = useState<DistAsset[]>([]);
  const [assetsLoading, setAssetsLoading] = useState(false);
  const [vulns, setVulns] = useState<DistVuln[]>([]);
  const [vulnsLoading, setVulnsLoading] = useState(false);
  const [detailLogs, setDetailLogs] = useState<DistTaskLog[]>([]);

  const logs: DistTaskLog[] =
    Array.isArray(task?.logs) && task.logs.length > 0
      ? (task.logs as DistTaskLog[])
      : detailLogs;
  const logBoxRef = useRef<HTMLDivElement | null>(null);

  const refresh = useCallback(
    async (silent = false) => {
      if (taskId == null) return;
      if (!silent) setLoading(true);
      try {
        const { task: fetchedTask, logs: fetchedLogs } = await getScanTask(taskId);
        setTask(fetchedTask ?? null);
        if (Array.isArray(fetchedLogs) && fetchedLogs.length > 0) {
          setDetailLogs(
            fetchedLogs.map((l) =>
              typeof l === "string" ? { message: l } : (l as unknown as DistTaskLog),
            ),
          );
        }
      } catch (err) {
        if (!silent) console.error($t("加载任务失败"), err);
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [taskId],
  );

  const loadAssets = useCallback(async (silent = false) => {
    if (taskId == null) return;
    if (!silent) setAssetsLoading(true);
    try {
      const list = await taskAssets(taskId);
      setAssets(Array.isArray(list) ? list : []);
    } catch (err) {
      if (!silent) console.error($t("加载任务资产失败"), err);
    } finally {
      if (!silent) setAssetsLoading(false);
    }
  }, [taskId]);

  const loadVulns = useCallback(async (silent = false) => {
    if (taskId == null) return;
    if (!silent) setVulnsLoading(true);
    try {
      const list = await taskVulns(taskId);
      setVulns(Array.isArray(list) ? list : []);
    } catch (err) {
      if (!silent) console.error($t("加载任务漏洞失败"), err);
    } finally {
      if (!silent) setVulnsLoading(false);
    }
  }, [taskId]);

  useEffect(() => {
    void refresh();
    void loadAssets();
    void loadVulns();
  }, [refresh, loadAssets, loadVulns]);

  const status = task?.status ?? "";
  const isRunning = ACTIVE_TASK_STATUS.includes(status);
  useEffect(() => {
    if (!isRunning) return;
    const timer = setInterval(() => {
      void refresh(true);
      void loadAssets(true);
      void loadVulns(true);
    }, 5000);
    return () => clearInterval(timer);
  }, [isRunning, refresh, loadAssets, loadVulns]);

  
  useEffect(() => {
    if (tab === "logs" && logBoxRef.current) {
      logBoxRef.current.scrollTop = logBoxRef.current.scrollHeight;
    }
  }, [logs.length, tab]);

  const assetRowKey = (r: DistAsset) => String(r.id ?? r.unique_key ?? r.ip ?? r.domain ?? "");
  const assetSel = useRowSelection(assets, assetRowKey);
  const selectedAssetRows = assets.filter((a) => assetSel.selected.includes(assetRowKey(a)));
  const selectedAssetIds = selectedAssetRows.map((a) => a.id).filter((id): id is number | string => id != null);
  const assetPicker = useColumnPicker("task-assets", TASK_ASSET_DEFAULTS);
  const assetColumns = [
    {
      title: "IP",
      dataIndex: "ip",
      key: "ip",
      width: 160,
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
      title: $t("端口 / 服务"),
      key: "brief_port",
      width: 130,
      render: (_: unknown, r: DistAsset) => {
        const b = assetBrief(r);
        return b.port ? <Space size={4}><Tag color="blue">{b.port}</Tag>{b.service && <Text type="secondary">{b.service}</Text>}</Space> : <Text type="secondary">-</Text>;
      },
    },
    {
      title: $t("标题"),
      key: "brief_title",
      width: 200,
      ellipsis: { showTitle: false },
      render: (_: unknown, r: DistAsset) => <EllipsisText value={assetBrief(r).title} />,
    },
    {
      title: $t("国家"),
      key: "country", className: "cell-nowrap",
      width: 150,
      render: (_: unknown, r: DistAsset) => <Text type={r.country && !isUnknownCountry(String(r.country ?? ""), r.country_code as string | undefined) && !isIntranetCountry(String(r.country ?? ""), r.country_code as string | undefined) ? undefined : "secondary"}>{countryLabel(r.country as string | undefined, r.country_code as string | undefined)}</Text>,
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
      width: 170,
      render: (_: unknown, r: DistAsset) => fmtTime(assetFirstSeen(r)),
    },
  ];

  const vulnColumns = [
    {
      title: $t("等级"),
      key: "level",
      width: 90,
      render: (_: unknown, r: DistVuln) => {
        const key = String(r.level ?? r.severity ?? r.risk ?? "").toLowerCase();
        const info = VULN_LEVEL_MAP[key] ?? { color: "default", label: $td(r.level ?? r.severity ?? "-") };
        return <Tag color={info.color}>{info.label}</Tag>;
      },
    },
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

  const percent = typeof task?.progress === "number" ? Math.min(100, Math.max(0, Math.round(task.progress))) : 0;

  
  const taskParams = useMemo(() => parseTaskParams(task?.params), [task?.params]);

  const paramValue = (key: string): unknown => {
    const v = taskParams[key] ?? (task as unknown as Record<string, unknown> | undefined)?.[key];
    return v === "" ? undefined : v;
  };
  const paramText = (key: string): string => {
    const v = paramValue(key);
    return v === undefined || v === null ? "-" : String(v);
  };
  const paramBool = (key: string): boolean => paramValue(key) === true || paramValue(key) === "true";
  const paramTags = (): string[] => {
    const v = paramValue("tags");
    return Array.isArray(v) ? v.map(String) : [];
  };
  const paramFscanOpts = (): Record<string, string> => {
    const v = paramValue("fscan_opts");
    return v && typeof v === "object" && !Array.isArray(v)
      ? (v as Record<string, string>)
      : {};
  };

  const summary = task?.result_summary;
  const summaryEntries: Array<[string, unknown]> =
    summary && typeof summary === "object" ? Object.entries(summary) : [];

  const portsSummary = summarizePortList(paramText("ports") === "-" ? "" : paramText("ports"));

  return (
    <div className="page-fill">
      <PageHeader
        icon={<ThunderboltOutlined />}
        title={task?.name || $t("任务 #{0}", taskId)}
        badge={
          <Space size={6}>
            {statusTag(status)}
            {isRunning && <Tag color="processing">{$t("每 5 秒自动刷新")}</Tag>}
          </Space>
        }
        extra={
          <Space wrap>
            <Button icon={<ArrowLeftOutlined />} onClick={() => navigate("/scan-tasks")}>
              {$t("返回")}
            </Button>
            {task && <TaskControlButtons task={task} size="middle" onChanged={() => void refresh()} />}
            {task && <ReportExportButton scope="task" id={task.id} />}
            {task && perm.canWrite && (
              <Button
                danger
                icon={<DeleteOutlined />}
                onClick={() =>
                  confirmDeleteTasks({
                    count: 1,
                    hasActive: taskIsActive(task.status),
                    onOk: async () => {
                      try {
                        await deleteScanTask(task.id);
                        message.success($t("任务已删除"));
                        navigate("/scan-tasks");
                      } catch (err) {
                        reportError(err, $t("删除失败"));
                      }
                    },
                  })
                }
              >
                {$t("删除")}
              </Button>
            )}
            <Button icon={<ReloadOutlined />} onClick={() => { void refresh(); void loadAssets(); void loadVulns(); }} loading={loading}>
              {$t("刷新")}
            </Button>
          </Space>
        }
      />

      <Spin spinning={loading} className="page-fill-spin">
        {}
        <Card size="small" variant="outlined" className="page-static">
          <div style={{ display: "flex", flexWrap: "wrap", alignItems: "center", gap: 24 }}>
            <div style={{ flex: "0 0 auto" }}>
              <Progress
                type="circle"
                size={88}
                percent={percent}
                status={status === "failed" ? "exception" : isRunning ? "active" : "normal"}
              />
            </div>
            <div style={{ flex: "1 1 280px", minWidth: 0 }}>
              <Descriptions column={{ xs: 1, sm: 2, md: 3 }} size="small" bordered={false}>
                <Descriptions.Item label={$t("引擎")}>
                  {<EngineTags engine={(paramValue("engine") as string | undefined) ?? task?.engine} />}
                </Descriptions.Item>
                <Descriptions.Item label={$t("节点")}>{task?.node_name ?? $t("自动分配")}</Descriptions.Item>
                <Descriptions.Item label={$t("项目")}>
                  {task?.project_id != null ? (
                    <Button
                      type="link"
                      size="small"
                      style={{ paddingLeft: 0 }}
                      onClick={() => navigate(`/projects/${task.project_id}`)}
                    >
                      {task.project_name || $t("项目 #{0}", task.project_id)}
                    </Button>
                  ) : (
                    "-"
                  )}
                </Descriptions.Item>
                <Descriptions.Item label={$t("端口")}>
                  {portsSummary.count === 0 ? (
                    "-"
                  ) : portsSummary.full && portsSummary.preview !== portsSummary.full ? (
                    <Tooltip
                      title={
                        <div style={{ maxWidth: 420, maxHeight: 240, overflow: "auto", whiteSpace: "pre-wrap", wordBreak: "break-word" }}>
                          {portsSummary.full}
                        </div>
                      }
                    >
                      <span style={{ wordBreak: "break-word" }}>
                        {portsSummary.preview} {$t("（共 {0} 个端口）", portsSummary.count)}
                      </span>
                    </Tooltip>
                  ) : (
                    <span style={{ wordBreak: "break-word" }}>{portsSummary.preview}</span>
                  )}
                </Descriptions.Item>
                <Descriptions.Item label={$t("状态")}>{statusTag(status)}</Descriptions.Item>
                <Descriptions.Item label={$t("创建时间")}>{fmtTime(task?.created_at)}</Descriptions.Item>
                <Descriptions.Item label={$t("开始")}>{fmtTime(task?.started_at)}</Descriptions.Item>
                <Descriptions.Item label={$t("完成")}>{fmtTime(task?.finished_at)}</Descriptions.Item>
                <Descriptions.Item label={$t("执行次数")}>
                  {$t("第")} {task?.attempt || 1} {$t("次")}{(task?.retry_count ?? 0) > 0 ? $t(" · 已自动重试 {0} 次", task?.retry_count) : ""}
                </Descriptions.Item>
                <Descriptions.Item label={$t("断点")}>{$t("已完成目标 {0} 个", task?.done_targets ?? 0)}</Descriptions.Item>
                {status === "retry_wait" && task?.next_retry_at && (
                  <Descriptions.Item label={$t("下次重试")}>{fmtTime(task.next_retry_at)}</Descriptions.Item>
                )}
                <Descriptions.Item label={$t("目标")} span={{ xs: 1, sm: 2, md: 3 }}>
                  {(() => {
                    const t: unknown = task?.targets;
                    if (Array.isArray(t)) return t.join(", ");
                    if (typeof t === "string" && t.trim()) {
                      try {
                        const arr = JSON.parse(t);
                        if (Array.isArray(arr)) return arr.join(", ");
                      } catch (err) {  }
                      return t;
                    }
                    return "-";
                  })()}
                </Descriptions.Item>
                <Descriptions.Item label={$t("参数")} span={{ xs: 1, sm: 2, md: 3 }}>
                  <Space wrap size={4}>
                    <Tag>{$t("线程")} {paramText("threads")}</Tag>
                    <Tag>{$t("超时")} {paramText("timeout_sec") === "-" || paramText("timeout_sec") === "0" ? $t("不限时") : `${paramText("timeout_sec")} ${$t("秒")}`}</Tag>
                    {paramBool("brute") && <Tag color="geekblue">{$t("弱口令爆破")}</Tag>}
                    {paramBool("screenshot") && <Tag color="geekblue">{$t("网站截图")}</Tag>}
                    {paramBool("dir_scan") && <Tag color="geekblue">{$t("目录探测")}</Tag>}
                    {paramBool("crawl") && <Tag color="geekblue">{$t("同源爬虫")}</Tag>}
                    {paramTags().map((tg) => <Tag key={tg}>{tg}</Tag>)}
                    {Object.entries(paramFscanOpts()).map(([k, v]) => (
                      <Tag key={k} color="purple">{v ? `${k} ${v}` : k}</Tag>
                    ))}
                  </Space>
                </Descriptions.Item>
              </Descriptions>
            </div>
          </div>
          {task?.error && (
            <Alert type="error" showIcon style={{ marginTop: 12 }} title={$td(task.error)} />
          )}
          {summaryEntries.length > 0 && (
            <div style={{ marginTop: 12 }}>
              <Text type="secondary">{$t("结果摘要：")}</Text>
              {summaryEntries.map(([k, v]) => (
                <div key={k} style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                  <Text type="secondary">{k}{$t("：")}</Text>
                  <Text style={{ wordBreak: "break-word" }}>
                    {typeof v === "object" ? JSON.stringify(v) : String(v)}
                  </Text>
                </div>
              ))}
            </div>
          )}
        </Card>

        {}
        <StatChips
          items={[
            { key: "assets", title: $t("发现资产"), value: assets.length },
            { key: "vulns", title: $t("发现漏洞"), value: vulns.length, color: vulns.length ? "#b91c1c" : undefined },
            { key: "logs", title: $t("日志条数"), value: logs.length },
          ]}
        />

        <Card variant="outlined" className="page-fill-card">
          <Tabs
            activeKey={tab}
            onChange={setTab}
            tabBarExtraContent={
              tab === "assets" ? (
                <ColumnPickerButton
                  columns={TASK_ASSET_PICKABLE}
                  visible={assetPicker.visible}
                  onChange={assetPicker.setVisible}
                  onReset={assetPicker.reset}
                />
              ) : undefined
            }
            items={[
              {
                key: "assets",
                label: $t("资产（{0}）", assets.length),
                children: (
                  <>
                    <SelectionBar count={assetSel.selected.length} onClear={assetSel.clear}>
                      <Button
                        size="small"
                        icon={<CopyOutlined />}
                        onClick={() => {
                          const ips = Array.from(new Set(selectedAssetRows.map((a) => a.ip).filter((v): v is string => !!v)));
                          if (!ips.length) {
                            message.warning($t("暂无可复制的 IP"));
                            return;
                          }
                          navigator.clipboard.writeText(ips.join("\n")).then(() => message.success($t("已复制 {0} 个 IP", ips.length)));
                        }}
                      >
                        {$t("复制 IP")}
                      </Button>
                      <Button
                        size="small"
                        onClick={() =>
                          downloadCSV(
                            "assets.csv",
                            ["ID", "IP", $t("域名"), $t("国家")],
                            selectedAssetRows.map((a) => [a.id, a.ip, a.domain, a.country])
                          )
                        }
                      >
                        {$t("导出选中")}
                      </Button>
                      {perm.canWrite && (
                        <Button
                          size="small"
                          danger
                          icon={<DeleteOutlined />}
                          disabled={!selectedAssetIds.length}
                          onClick={() => {
                            Modal.confirm({
                              title: $t("确认删除选中的 {0} 个资产?", selectedAssetIds.length),
                              content: $t("此操作不可恢复"),
                              okText: $t("删除"),
                              okType: "danger",
                              cancelText: $t("取消"),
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
                          }}
                        >
                          {$t("删除")}
                        </Button>
                      )}
                    </SelectionBar>
                    <Table
                      rowSelection={assetSel.rowSelection}
                      dataSource={assets}
                      columns={pickColumns(assetColumns, TASK_ASSET_PICKABLE, assetPicker.visible)}
                      className="compact-table"
                      rowKey={assetRowKey}
                      loading={assetsLoading}
                      pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => $t("共 {0} 条资产", total) }}
                      locale={{ emptyText: EMPTY }}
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
                label: $t("漏洞（{0}）", vulns.length),
                children: (
                  <Table
                    dataSource={vulns}
                    columns={vulnColumns}
                    rowKey={(r, i) => String(r.id ?? i)}
                    loading={vulnsLoading}
                    pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => $t("共 {0} 条漏洞", total) }}
                    locale={{ emptyText: EMPTY }}
                    scroll={{ x: "max-content" }}
                  />
                ),
              },
              {
                key: "logs",
                label: $t("日志（{0}）", logs.length),
                children: (
                  <div
                    ref={logBoxRef}
                    className="task-log-box"
                    style={{
                      fontFamily: "var(--na-font-mono)",
                      fontSize: 12,
                      background: "var(--na-bg-subtle)",
                      border: "1px solid var(--na-border)",
                      borderRadius: 8,
                      padding: "10px 14px",
                      wordBreak: "break-word",
                      maxHeight: 480,
                      overflowY: "auto",
                    }}
                  >
                    {logs.length === 0 ? (
                      <Text type="secondary">{$t("暂无日志")}</Text>
                    ) : (
                      logs.map((log, i) => (
                        <div
                          key={i}
                          style={{ padding: "3px 0", borderBottom: "1px dashed var(--na-border)" }}
                        >
                          {log.time && (
                            <Text type="secondary" style={{ marginRight: 8 }}>
                              [{formatDateTime(log.time)}]
                            </Text>
                          )}
                          {log.level && <Tag style={{ marginRight: 4 }}>{log.level}</Tag>}
                          <span>{$td(log.message ?? "")}</span>
                        </div>
                      ))
                    )}
                  </div>
                ),
              },
            ]}
          />
        </Card>
      </Spin>
    </div>
  );
}

export default TaskDetailPage;
