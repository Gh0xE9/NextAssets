import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useNavigate, useParams } from "react-router-dom";
import {
  Button,
  Card,
  Descriptions,
  Empty,
  Progress,
  Space,
  Spin,
  Table,
  Tag,
  Typography,
} from "antd";
import { ReloadOutlined, ThunderboltOutlined } from "@ant-design/icons";
import StatChips from "../components/StatChips";
import {
  type DistAsset,
  type DistScanTask,
  type DistTaskLog,
  type SourceTaskRef,
  type DistVuln,
  getScanTask,
  taskAssets,
  taskVulns, assetBrief, assetFirstSeen, countryLabel } from "../api/dist";

import { TASK_STATUS_MAP, ACTIVE_TASK_STATUS, TaskControlButtons } from "../components/TaskControls";
import ReportExportButton from "../components/ReportExport";
const { Text } = Typography;

const STATUS_MAP = TASK_STATUS_MAP;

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

const EMPTY = <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无数据" />;

/** task.params 可能是 JSON 字符串(后端 ScanTask.Params)或对象;解析失败时回退为空对象 */
function parseTaskParams(raw: unknown): Record<string, unknown> {
  if (typeof raw === "string" && raw.trim()) {
    try {
      const obj = JSON.parse(raw) as unknown;
      if (obj && typeof obj === "object" && !Array.isArray(obj)) {
        return obj as Record<string, unknown>;
      }
    } catch {
      /* 非法 JSON 时忽略,走顶层字段兜底 */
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
        if (!silent) console.error("加载任务失败", err);
      } finally {
        if (!silent) setLoading(false);
      }
    },
    [taskId],
  );

  const loadAssets = useCallback(async () => {
    if (taskId == null) return;
    setAssetsLoading(true);
    try {
      const list = await taskAssets(taskId);
      setAssets(Array.isArray(list) ? list : []);
    } catch (err) {
      console.error("加载任务资产失败", err);
    } finally {
      setAssetsLoading(false);
    }
  }, [taskId]);

  const loadVulns = useCallback(async () => {
    if (taskId == null) return;
    setVulnsLoading(true);
    try {
      const list = await taskVulns(taskId);
      setVulns(Array.isArray(list) ? list : []);
    } catch (err) {
      console.error("加载任务漏洞失败", err);
    } finally {
      setVulnsLoading(false);
    }
  }, [taskId]);

  useEffect(() => {
    refresh();
    loadAssets();
    loadVulns();
  }, [refresh, loadAssets, loadVulns]);

  // 运行中每 5 秒自动轮询
  const status = task?.status ?? "";
  const isRunning = ACTIVE_TASK_STATUS.includes(status);
  useEffect(() => {
    if (!isRunning) return;
    const timer = setInterval(() => {
      refresh(true);
      loadAssets();
      loadVulns();
    }, 5000);
    return () => clearInterval(timer);
  }, [isRunning, refresh, loadAssets, loadVulns]);

  // 日志自动滚动到底部
  useEffect(() => {
    if (tab === "logs" && logBoxRef.current) {
      logBoxRef.current.scrollTop = logBoxRef.current.scrollHeight;
    }
  }, [logs.length, tab]);

  const assetColumns = [
    {
      title: "IP",
      dataIndex: "ip",
      key: "ip",
      width: 160,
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
      title: "端口 / 服务",
      key: "brief_port",
      width: 130,
      render: (_: unknown, r: DistAsset) => {
        const b = assetBrief(r);
        return b.port ? <Space size={4}><Tag color="blue">{b.port}</Tag>{b.service && <Text type="secondary">{b.service}</Text>}</Space> : <Text type="secondary">-</Text>;
      },
    },
    {
      title: "标题",
      key: "brief_title",
      width: 200,
      ellipsis: true,
      render: (_: unknown, r: DistAsset) => assetBrief(r).title || <Text type="secondary">-</Text>,
    },
    {
title: "国家",
      key: "country",
      width: 110,
      render: (_: unknown, r: DistAsset) => <Text type={r.country && r.country !== "unknown" ? undefined : "secondary"}>{countryLabel(r.country)}</Text>,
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
      width: 170,
      render: (_: unknown, r: DistAsset) => fmtTime(assetFirstSeen(r)),
    },
  ];

  const vulnColumns = [
    {
      title: "等级",
      key: "level",
      width: 90,
      render: (_: unknown, r: DistVuln) => {
        const key = String(r.level ?? r.severity ?? "").toLowerCase();
        const info = VULN_LEVEL_MAP[key] ?? { color: "default", label: r.level ?? r.severity ?? "-" };
        return <Tag color={info.color}>{info.label}</Tag>;
      },
    },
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

  const percent = typeof task?.progress === "number" ? Math.min(100, Math.max(0, Math.round(task.progress))) : 0;

  // 解析 task.params(JSON 字符串),端口/线程/超时/引擎等参数优先取自 params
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

  return (
    <div style={{ width: "100%", minWidth: 0 }}>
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
        <Space align="center" size={8} wrap>
          <Button type="link" style={{ paddingLeft: 0 }} onClick={() => navigate(-1)}>返回</Button>
          <Text type="secondary">/</Text>
          <ThunderboltOutlined style={{ fontSize: 22, color: "#1677ff" }} />
          <span style={{ fontSize: 20, fontWeight: 600 }}>
            {task?.name || `任务 #${taskId}`}
          </span>
          {statusTag(status)}
          {isRunning && <Tag color="processing">每 5 秒自动刷新</Tag>}
        </Space>
        <Space wrap>
          {task && <TaskControlButtons task={task} size="middle" onChanged={() => refresh()} />}
          {task && <ReportExportButton scope="task" id={task.id} />}
          <Button icon={<ReloadOutlined />} onClick={() => refresh()} loading={loading}>刷新</Button>
        </Space>
      </div>

      <Spin spinning={loading}>
        {/* 进度环 + 基本信息 */}
        <Card size="small" variant="outlined" style={{ marginBottom: 16 }}>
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
                <Descriptions.Item label="引擎">
                  {engineTag((paramValue("engine") as string | undefined) ?? task?.engine)}
                </Descriptions.Item>
                <Descriptions.Item label="节点">{task?.node_name ?? "自动分配"}</Descriptions.Item>
                <Descriptions.Item label="项目">
                  {task?.project_id != null ? (
                    <Button
                      type="link"
                      size="small"
                      style={{ paddingLeft: 0 }}
                      onClick={() => navigate(`/projects/${task.project_id}`)}
                    >
                      {task.project_name || `项目 #${task.project_id}`}
                    </Button>
                  ) : (
                    "-"
                  )}
                </Descriptions.Item>
                <Descriptions.Item label="端口">{paramText("ports")}</Descriptions.Item>
                <Descriptions.Item label="状态">{statusTag(status)}</Descriptions.Item>
                <Descriptions.Item label="创建">{fmtTime(task?.created_at)}</Descriptions.Item>
                <Descriptions.Item label="开始">{fmtTime(task?.started_at)}</Descriptions.Item>
                <Descriptions.Item label="完成">{fmtTime(task?.finished_at)}</Descriptions.Item>
                <Descriptions.Item label="执行次数">
                  第 {task?.attempt || 1} 次{(task?.retry_count ?? 0) > 0 ? ` · 已自动重试 ${task?.retry_count} 次` : ""}
                </Descriptions.Item>
                <Descriptions.Item label="断点">已完成目标 {task?.done_targets ?? 0} 个</Descriptions.Item>
                {status === "retry_wait" && task?.next_retry_at && (
                  <Descriptions.Item label="下次重试">{fmtTime(task.next_retry_at)}</Descriptions.Item>
                )}
                {(status === "interrupted" || status === "retry_wait" || status === "failed") && task?.error && (
                  <Descriptions.Item label="原因" span={{ xs: 1, sm: 2, md: 3 }}><Text type="danger">{task.error}</Text></Descriptions.Item>
                )}
                <Descriptions.Item label="目标" span={{ xs: 1, sm: 2, md: 3 }}>
                  {(() => {
                    const t: unknown = task?.targets;
                    if (Array.isArray(t)) return t.join(", ");
                    if (typeof t === "string" && t.trim()) {
                      try {
                        const arr = JSON.parse(t);
                        if (Array.isArray(arr)) return arr.join(", ");
                      } catch (err) { /* 保留原文 */ }
                      return t;
                    }
                    return "-";
                  })()}
                </Descriptions.Item>
                <Descriptions.Item label="参数" span={{ xs: 1, sm: 2, md: 3 }}>
                  <Space wrap size={4}>
                    <Tag>线程 {paramText("threads")}</Tag>
                    <Tag>超时 {paramText("timeout_sec")} 秒</Tag>
                    {paramBool("brute") && <Tag color="geekblue">弱口令爆破</Tag>}
                    {paramBool("screenshot") && <Tag color="geekblue">网站截图</Tag>}
                    {paramBool("dir_scan") && <Tag color="geekblue">目录探测</Tag>}
                    {paramBool("crawl") && <Tag color="geekblue">同源爬虫</Tag>}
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
            <div style={{ marginTop: 12 }}>
              <Text type="danger" strong>错误信息：{task.error}</Text>
            </div>
          )}
          {summaryEntries.length > 0 && (
            <div style={{ marginTop: 12 }}>
              <Text type="secondary">结果摘要：</Text>
              {summaryEntries.map(([k, v]) => (
                <div key={k} style={{ display: "flex", gap: 8, flexWrap: "wrap" }}>
                  <Text type="secondary">{k}：</Text>
                  <Text style={{ wordBreak: "break-word" }}>
                    {typeof v === "object" ? JSON.stringify(v) : String(v)}
                  </Text>
                </div>
              ))}
            </div>
          )}
        </Card>

        {/* 资产/漏洞统计条 */}
        <StatChips
          items={[
            { key: "assets", title: "发现资产", value: assets.length, color: "#722ed1" },
            { key: "vulns", title: "发现漏洞", value: vulns.length, color: "#fa541c" },
            { key: "logs", title: "日志条数", value: logs.length, color: "#1677ff" },
          ]}
        />

        <Card variant="outlined" style={{ minWidth: 0 }}>
          <Space wrap style={{ marginBottom: 16 }}>
            {[
              { key: "assets", label: `资产（${assets.length}）` },
              { key: "vulns", label: `漏洞（${vulns.length}）` },
              { key: "logs", label: `日志（${logs.length}）` },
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

          {tab === "assets" && (
            <Table
              dataSource={assets}
              columns={assetColumns}
              rowKey={(r, i) => String(r.unique_key ?? r.ip ?? r.domain ?? i)}
              loading={assetsLoading}
              pagination={{ pageSizeOptions: [10, 20, 50], showSizeChanger: true, showTotal: (total) => `共 ${total} 条资产` }}
              locale={{ emptyText: EMPTY }}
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
              locale={{ emptyText: EMPTY }}
              scroll={{ x: "max-content" }}
            />
          )}
          {tab === "logs" && (
            <div
              ref={logBoxRef}
              style={{
                maxHeight: 480,
                overflow: "auto",
                fontFamily: "monospace",
                fontSize: 12,
                background: "rgba(0,0,0,0.02)",
                borderRadius: 8,
                padding: "8px 12px",
                wordBreak: "break-word",
              }}
            >
              {logs.length === 0 ? (
                <Text type="secondary">暂无日志</Text>
              ) : (
                logs.map((log, i) => (
                  <div
                    key={i}
                    style={{ padding: "2px 0", borderBottom: "1px dashed rgba(128,128,128,0.2)" }}
                  >
                    {log.time && (
                      <Text type="secondary" style={{ marginRight: 8 }}>
                        [{new Date(log.time).toLocaleString("zh-CN")}]
                      </Text>
                    )}
                    {log.level && <Tag style={{ marginRight: 4 }}>{log.level}</Tag>}
                    <span>{log.message ?? ""}</span>
                  </div>
                ))
              )}
            </div>
          )}
        </Card>
      </Spin>
    </div>
  );
}

export default TaskDetailPage;
