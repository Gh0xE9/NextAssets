import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  Card,
  Row,
  Col,
  Grid,
  Button,
  Space,
  List,
  Tag,
  Typography,
  Spin,
  Empty,
  Badge,
  Alert,
  message,
  Input,
  AutoComplete,
} from "antd";
import {
  ReloadOutlined,
  LinkOutlined,
  DashboardOutlined,
  ProjectOutlined,
  DatabaseOutlined,
  ClusterOutlined,
  SearchOutlined,
} from "@ant-design/icons";
import { Bar, Line, Pie } from "@ant-design/charts";
import dayjs from "dayjs";
import timezone from "dayjs/plugin/timezone";
import utc from "dayjs/plugin/utc";
import AICopilot from "../components/AICopilot";
import {
  type AssetSummary,
  useNodesQuery,
  useDashboardOverviewQuery,
} from "../hooks/useAppQueries";
import { listScanTasks, type DistScanTask } from "../api/dist";
import { useQuery } from "@tanstack/react-query";

import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";
import { clipLabel } from "../utils/clipLabel";
dayjs.extend(utc);
dayjs.extend(timezone);

const { Text } = Typography;

const CHART_COLOR = "#1d4ed8";
const CHART_MUTED = ["#1d4ed8", "#64748b", "#94a3b8", "#cbd5e1"];

function preferReducedMotion() {
  if (typeof window === "undefined" || typeof window.matchMedia !== "function") return false;
  return window.matchMedia("(prefers-reduced-motion: reduce)").matches;
}
const CHART_ANIMATION = preferReducedMotion() ? false : undefined;

function isActiveTask(status?: string) {
  return status === "running" || status === "dispatched";
}
function isQueuedTask(status?: string) {
  return status === "pending" || status === "retry_wait" || status === "interrupted";
}

function HomePage() {
  const screens = Grid.useBreakpoint();
  const navigate = useNavigate();
  const overviewLoadedRef = useRef(false);
  const {
    data: overview,
    isLoading: overviewLoading,
    isError: overviewError,
    refetch: refetchOverview,
  } = useDashboardOverviewQuery(5000);
  const {
    data: distNodes = [],
    isLoading: agentsLoading,
    refetch: refetchAgents,
  } = useNodesQuery(10000);
  const {
    data: recentTasks = [],
    isLoading: tasksLoading,
    refetch: refetchTasks,
  } = useQuery({
    queryKey: ["home-recent-tasks"],
    queryFn: async () => listScanTasks({ limit: 12 }),
    refetchInterval: 8000,
  });

  const [localClock, setLocalClock] = useState(() => formatDateTime(new Date()));
  const [assetSearchQuery, setAssetSearchQuery] = useState("");

  const assetSearchOptions = useMemo(
    () => [
      { value: 'ip="10.0.0.1"', label: $t("ip 查询资产 IP") },
      { value: "ip.port=443", label: $t("ip.port 端口精确匹配") },
      { value: "ip.port IN (80,443,8080)", label: $t("ip.port IN 多端口") },
      { value: 'domain="example.com"', label: $t("domain 域名查询") },
      { value: 'hash="c4ca4238a0b923820dcc509a6f75849b"', label: $t("hash 资产 hash") },
      { value: 'country="cn"', label: $t("country 国家") },
      { value: 'province="福建"', label: $t("province 省份") },
      { value: 'create_time>="1989-01-01"', label: $t("create_time 创建时间") },
      { value: 'update_time>="1989-01-01"', label: $t("update_time 更新时间") },
    ],
    []
  );

  const submitAssetSearch = (value?: string) => {
    const query = (value ?? assetSearchQuery).trim();
    if (!query) {
      message.warning($t("请输入资产搜索条件"));
      return;
    }
    navigate(`/assets?q=${encodeURIComponent(query)}`);
  };

  useEffect(() => {
    if (overview && !overviewLoadedRef.current) {
      overviewLoadedRef.current = true;
    }
  }, [overview]);

  useEffect(() => {
    const t = setInterval(() => setLocalClock(formatDateTime(new Date())), 1000);
    return () => clearInterval(t);
  }, []);

  const isAgentOnline = (agent: { status?: string }) => agent.status === "online";

  const onlineAgentCount = useMemo(
    () => distNodes.filter((a: any) => isAgentOnline(a)).length,
    [distNodes]
  );
  const offlineAgentCount = useMemo(
    () => distNodes.filter((a: any) => a.status !== "online" && a.status !== "terminated" && !a.archived_at).length,
    [distNodes]
  );
  const runningTaskCount = overview?.running_tasks ?? recentTasks.filter((t) => isActiveTask(t.status)).length;
  const queuedTaskCount = overview?.queued_tasks ?? recentTasks.filter((t) => isQueuedTask(t.status)).length;

  const projectChartData = useMemo(() => {
    if (!overview?.project_stats?.length) return [];
    return [...overview.project_stats]
      .sort((a, b) => b.asset_count - a.asset_count)
      .slice(0, 8)
      .map((p) => ({
        name: clipLabel(p.project_name || $t("项目{0}", p.project_id)),
        fullName: p.project_name || $t("项目 {0}", p.project_id),
        [$t("资产")]: p.asset_count,
        [$t("任务")]: p.task_count,
      }));
  }, [overview]);

  const taskChartData = useMemo(() => {
    if (!overview?.top_tasks?.length) return [];
    return overview.top_tasks.slice(0, 8).map((t) => ({
      name: `#${t.task_id} ${clipLabel(t.task_name || $t("任务{0}", t.task_id))}`,
      fullName: t.task_name,
      [$t("资产")]: t.asset_count,
    }));
  }, [overview]);

  const formatAssetDisplay = (asset: AssetSummary) => {
    const port = asset.port != null && String(asset.port).trim() !== "" ? String(asset.port) : "";
    const withPort = (host: string) => (port ? `${host}:${port}` : host);
    const parts: string[] = [];
    if (asset.domain) {
      parts.push(withPort(asset.domain));
      if (asset.ip) parts.push(`(${asset.ip})`);
    } else if (asset.ip) {
      parts.push(withPort(asset.ip));
    } else if (port) {
      parts.push(`:${port}`);
    }
    if (asset.title) parts.push(`- ${asset.title}`);
    return parts.length > 0 ? parts.join(" ") : asset.unique_key;
  };

  const projectBarConfig = useMemo(
    () => ({
      data: projectChartData,
      xField: "name",
      yField: $t("资产"),
      color: CHART_COLOR,
      autoFit: true,
      animation: CHART_ANIMATION,
      appendPadding: [8, 16, 8, 8],
      axis: {
        x: { title: false, labelAutoHide: false, labelAutoEllipsis: true, size: 120, labelFontSize: 11 },
        y: { title: false, labelFontSize: 11, grid: true },
      },
      tooltip: {
        formatter: (d: Record<string, unknown> & { name: string; fullName?: string }) => [
          `${d.fullName ?? d.name}`,
          $t("资产: {0}", d[$t("资产")]),
        ],
      },
    }),
    [projectChartData]
  );

  const taskBarConfig = useMemo(
    () => ({
      data: taskChartData,
      xField: "name",
      yField: $t("资产"),
      color: CHART_COLOR,
      autoFit: true,
      animation: CHART_ANIMATION,
      appendPadding: [8, 16, 8, 8],
      axis: {
        x: { title: false, labelAutoHide: false, labelAutoEllipsis: true, size: 120, labelFontSize: 11 },
        y: { title: false, labelFontSize: 11, grid: true },
      },
      tooltip: {
        formatter: (d: Record<string, unknown> & { name: string; fullName?: string }) => [
          `${d.fullName ?? d.name}`,
          $t("资产: {0}", d[$t("资产")]),
        ],
      },
    }),
    [taskChartData]
  );

  const dailyNewTrend = useMemo(() => {
    if (overview?.daily_new?.length) {
      return overview.daily_new.map((d) => ({ date: d.date.slice(5), value: d.count }));
    }
    const days = Array.from({ length: 7 }, (_, i) => dayjs().subtract(6 - i, "day").format("YYYY-MM-DD"));
    const bucket: Record<string, number> = {};
    days.forEach((d) => {
      bucket[d] = 0;
    });
    (overview?.this_week_new_assets || []).forEach((asset) => {
      const ts = asset.first_seen_at || asset.last_seen_at;
      if (!ts) return;
      const d = dayjs(ts).format("YYYY-MM-DD");
      if (bucket[d] != null) bucket[d] += 1;
    });
    return days.map((d) => ({ date: d.slice(5), value: bucket[d] || 0 }));
  }, [overview?.daily_new, overview?.this_week_new_assets]);

  const dailyTrendConfig = useMemo(
    () => ({
      data: dailyNewTrend,
      xField: "date",
      yField: "value",
      smooth: true,
      color: CHART_COLOR,
      animation: CHART_ANIMATION,
      point: { size: 3, shape: "circle" },
      axis: {
        x: { title: false, labelFontSize: 11 },
        y: { title: false, labelFontSize: 11, grid: true },
      },
      tooltip: {
        formatter: (d: { date: string; value: number }) => [`${d.date}`, $t("新增: {0}", d.value)],
      },
    }),
    [dailyNewTrend]
  );

  const weekMixData = useMemo(
    () => [
      { type: $t("近7天新增"), value: overview?.last7_added ?? overview?.this_week_new_assets?.length ?? 0 },
      { type: $t("近7天变更"), value: overview?.week_updated ?? overview?.this_week_updated_assets?.length ?? 0 },
    ],
    [overview]
  );

  const weekMixConfig = useMemo(
    () => ({
      data: weekMixData,
      angleField: "value",
      colorField: "type",
      color: CHART_MUTED,
      animation: CHART_ANIMATION,
      label: { text: "value", style: { fontWeight: "bold", fontSize: 11 } },
      legend: { color: { position: "bottom", rowPadding: 4 } },
      tooltip: {
        formatter: (d: { type: string; value: number }) => [d.type, `${d.value}`],
      },
    }),
    [weekMixData]
  );

  const aiPanelWidth = screens.xxl ? 400 : 360;
  const stackLayout = !screens.xl;

  const workTips = useMemo(() => {
    const tips: { type: "success" | "info" | "warning" | "error"; text: string }[] = [];
    if (onlineAgentCount <= 0) {
      tips.push({ type: "error", text: $t("当前没有在线扫描器，请先检查扫描节点状态。") });
    } else {
      tips.push({ type: "success", text: $t("当前有 {0} 个扫描器在线，可直接下发任务。", onlineAgentCount) });
    }
    tips.push({
      type: "info",
      text: $t("今日新增资产 {0} 条，本周 {1} 条。", overview?.today_added ?? 0, overview?.week_added ?? 0),
    });
    const vulns = overview?.total_vulns ?? 0;
    if (vulns > 0) {
      tips.push({ type: "warning", text: $t("当前共发现 {0} 个风险项，建议在资产中心优先复核。", vulns) });
    }
    return tips.slice(0, 3);
  }, [onlineAgentCount, overview]);

  const kpiItems = [
    { key: "projects", label: $t("项目数量"), value: overview?.total_projects ?? 0 },
    { key: "tasks", label: $t("任务数量"), value: overview?.total_tasks ?? 0 },
    { key: "assets", label: $t("资产数量"), value: overview?.total_assets ?? 0 },
    {
      key: "nodes",
      label: $t("扫描器在线"),
      value: onlineAgentCount,
      tone: onlineAgentCount > 0 ? "ok" : "alert",
    },
    { key: "finger", label: $t("指纹资产"), value: overview?.total_fingerprints ?? 0 },
    {
      key: "vulns",
      label: $t("风险项"),
      value: overview?.total_vulns ?? 0,
      tone: (overview?.total_vulns ?? 0) > 0 ? "alert" : undefined,
    },
  ] as const;

  const taskStatusTag = (task: DistScanTask) => {
    const s = task.status || "";
    if (isActiveTask(s)) return <Tag>{$t("运行中")}</Tag>;
    if (isQueuedTask(s)) return <Tag>{$t("排队中")}</Tag>;
    if (s === "completed") return <Tag>{$t("已完成")}</Tag>;
    if (s === "failed") return <Tag color="error">{$t("失败")}</Tag>;
    if (s === "cancelled" || s === "canceled") return <Tag>{$t("已取消")}</Tag>;
    if (s === "paused" || s === "pausing") return <Tag>{$t("已暂停")}</Tag>;
    return <Tag>{s || "-"}</Tag>;
  };

  const refreshAll = () => {
    void refetchOverview();
    void refetchAgents();
    void refetchTasks();
  };

  return (
    <div className={`page-fill home-page${stackLayout ? " home-page-stack" : ""}`}>
      <div className="home-page-main">
        <Card size="small">
          <div className="home-toolbar">
            <div className="home-toolbar-title">
              <strong>{$t("态势总览")}</strong>
              <span className="home-toolbar-clock">
                {$t("本地时间")} {localClock}
              </span>
            </div>
            <Button
              size="small"
              icon={<ReloadOutlined />}
              onClick={refreshAll}
              loading={overviewLoading || agentsLoading || tasksLoading}
            >
              {$t("刷新")}
            </Button>
          </div>

          {overviewError ? (
            <Alert
              type="error"
              showIcon
              style={{ marginTop: 12 }}
              message={$t("无法加载首页数据")}
              action={
                <Button size="small" onClick={() => void refetchOverview()}>
                  {$t("重试")}
                </Button>
              }
            />
          ) : null}

          <Spin spinning={overviewLoading || agentsLoading}>
            <div className="home-kpi-grid" style={{ marginTop: 12 }}>
              {kpiItems.map((item) => (
                <div className="home-kpi" key={item.key}>
                  <div className="home-kpi-label">{item.label}</div>
                  <div
                    className={`home-kpi-value${
                      "tone" in item && item.tone === "alert"
                        ? " is-alert"
                        : "tone" in item && item.tone === "ok"
                          ? " is-ok"
                          : ""
                    }`}
                  >
                    {item.value}
                  </div>
                </div>
              ))}
            </div>

            <div className="home-ops" style={{ marginTop: 12 }}>
              <div>
                <Text type="secondary" style={{ fontSize: 12 }}>
                  {$t("运营态势")}
                </Text>
                <div className="home-ops-metrics" style={{ marginTop: 8 }}>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("在线节点")}</span>
                    <span className="home-ops-metric-value">{onlineAgentCount}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("离线节点")}</span>
                    <span className="home-ops-metric-value">{offlineAgentCount}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("运行中任务")}</span>
                    <span className="home-ops-metric-value">{runningTaskCount}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("排队任务")}</span>
                    <span className="home-ops-metric-value">{queuedTaskCount}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("今日新增")}</span>
                    <span className="home-ops-metric-value">{overview?.today_added ?? 0}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("本周新增")}</span>
                    <span className="home-ops-metric-value">{overview?.week_added ?? 0}</span>
                  </div>
                </div>
              </div>
              <div>
                <Text type="secondary" style={{ fontSize: 12 }}>
                  {$t("状态提示")}
                </Text>
                <Space direction="vertical" size={8} style={{ width: "100%", marginTop: 8 }}>
                  {workTips.map((tip, idx) => (
                    <Alert key={`tip_${idx}`} type={tip.type} showIcon message={tip.text} style={{ padding: "4px 10px" }} />
                  ))}
                </Space>
              </div>
            </div>
          </Spin>
        </Card>

        <Card size="small" title={$t("资产搜索")}>
          <AutoComplete
            options={assetSearchOptions}
            value={assetSearchQuery}
            onChange={setAssetSearchQuery}
            onSelect={(value) => {
              setAssetSearchQuery(value);
              submitAssetSearch(value);
            }}
            style={{ width: "100%" }}
          >
            <Input.Search
              allowClear
              prefix={<SearchOutlined />}
              placeholder={$t('输入 DSL，例如 ip="10.0.0.1"、domain="example.com"、ip.port IN (80,443)')}
              enterButton={$t("搜索资产")}
              onSearch={() => submitAssetSearch()}
            />
          </AutoComplete>
          <div className="home-search-hints">
            {assetSearchOptions.slice(0, 6).map((item) => (
              <Tag
                key={item.value}
                className="home-search-hint"
                onClick={() => submitAssetSearch(item.value)}
              >
                {item.value}
              </Tag>
            ))}
          </div>
        </Card>

        <Card size="small" title={$t("快捷入口")}>
          <div className="home-shortcuts">
            <Link to="/projects">
              <Button size="small" icon={<ProjectOutlined />}>
                {$t("项目管理")}
              </Button>
            </Link>
            <Link to="/scan-tasks">
              <Button size="small" icon={<DashboardOutlined />}>
                {$t("扫描任务")}
              </Button>
            </Link>
            <Link to="/assets">
              <Button size="small" icon={<DatabaseOutlined />}>
                {$t("资产列表")}
              </Button>
            </Link>
            <Link to="/nodes">
              <Button size="small" icon={<ClusterOutlined />}>
                {$t("分布式节点")}
              </Button>
            </Link>
          </div>
        </Card>

        <Row gutter={[12, 12]}>
          <Col xs={24} lg={12} xxl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("项目资产分布")} style={{ height: "100%" }}>
              {projectChartData.length === 0 ? (
                <div className="home-chart-empty">
                  <Empty description={$t("暂无项目数据")} />
                </div>
              ) : (
                <div className="home-chart">
                  <Bar {...projectBarConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} lg={12} xxl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("任务资产Top")} style={{ height: "100%" }}>
              {taskChartData.length === 0 ? (
                <div className="home-chart-empty">
                  <Empty description={$t("暂无任务数据")} />
                </div>
              ) : (
                <div className="home-chart">
                  <Bar {...taskBarConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} lg={12} xxl={8} style={{ minWidth: 0 }}>
            <Card
              size="small"
              title={$t("实时资产动态")}
              extra={
                <Link to="/assets">
                  <Button type="link" size="small" style={{ paddingInline: 0 }}>
                    {$t("查看全部")}
                  </Button>
                </Link>
              }
              style={{ height: "100%" }}
            >
              <div className="home-chart" style={{ overflow: "auto" }}>
                <List
                  className="home-live-list"
                  size="small"
                  dataSource={overview?.today_new_assets?.slice(0, 8) ?? []}
                  renderItem={(item) => (
                    <List.Item>
                      <Link
                        to={`/assets/${item.id}`}
                        style={{ display: "flex", alignItems: "center", gap: 8, width: "100%", minWidth: 0 }}
                      >
                        <LinkOutlined style={{ flexShrink: 0, color: "#64748b" }} />
                        <Text ellipsis={{ tooltip: formatAssetDisplay(item) }} style={{ flex: 1, minWidth: 0 }}>
                          {formatAssetDisplay(item)}
                        </Text>
                        <Tag style={{ flexShrink: 0, marginInlineEnd: 0 }}>{$t("新增")}</Tag>
                      </Link>
                    </List.Item>
                  )}
                  locale={{ emptyText: $t("暂无实时变更") }}
                />
              </div>
            </Card>
          </Col>
          <Col xs={24} lg={12} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("每日新增趋势")} style={{ height: "100%" }}>
              {dailyNewTrend.length === 0 ? (
                <div className="home-chart-empty">
                  <Empty description={$t("暂无趋势数据")} />
                </div>
              ) : (
                <div className="home-chart">
                  <Line {...dailyTrendConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} lg={12} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("近7天新增/变更占比")} style={{ height: "100%" }}>
              <div className="home-chart">
                <Pie {...weekMixConfig} />
              </div>
            </Card>
          </Col>
        </Row>

        <Row gutter={[12, 12]}>
          <Col xs={24} lg={8} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("资产概览")} style={{ height: "100%" }}>
              <Spin spinning={overviewLoading}>
                <div className="home-ops-metrics">
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("独立 IP")}</span>
                    <span className="home-ops-metric-value">{overview?.unique_ips ?? 0}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("独立域名")}</span>
                    <span className="home-ops-metric-value">{overview?.unique_domains ?? 0}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("国家/地区")}</span>
                    <span className="home-ops-metric-value">{overview?.countries ?? 0}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("离线资产")}</span>
                    <span className="home-ops-metric-value">{overview?.inactive_assets ?? 0}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("活跃资产")}</span>
                    <span className="home-ops-metric-value">{overview?.active_assets ?? 0}</span>
                  </div>
                  <div className="home-ops-metric">
                    <span className="home-ops-metric-label">{$t("本月新增")}</span>
                    <span className="home-ops-metric-value">{overview?.month_added ?? 0}</span>
                  </div>
                </div>
              </Spin>
            </Card>
          </Col>
          <Col xs={24} lg={8} style={{ minWidth: 0 }}>
            <Card
              size="small"
              title={$t("最近任务")}
              extra={
                <Link to="/scan-tasks">
                  <Button type="link" size="small" style={{ paddingInline: 0 }}>
                    {$t("查看全部")}
                  </Button>
                </Link>
              }
              style={{ height: "100%" }}
            >
              <Spin spinning={tasksLoading}>
                {recentTasks.length === 0 ? (
                  <Empty description={$t("暂无任务")} image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ) : (
                  <List
                    className="home-live-list"
                    size="small"
                    dataSource={recentTasks.slice(0, 8)}
                    renderItem={(task) => (
                      <List.Item>
                        <Link
                          to={`/tasks/${task.id}`}
                          style={{ display: "flex", alignItems: "center", gap: 8, width: "100%", minWidth: 0 }}
                        >
                          <Text ellipsis style={{ flex: 1, minWidth: 0 }}>
                            {task.name || $t("任务{0}", task.id)}
                          </Text>
                          {taskStatusTag(task)}
                        </Link>
                      </List.Item>
                    )}
                  />
                )}
              </Spin>
            </Card>
          </Col>
          <Col xs={24} lg={8} style={{ minWidth: 0 }}>
            <Card
              size="small"
              title={
                <Space size={8}>
                  <span>{$t("扫描器通联")}</span>
                  <Badge status={onlineAgentCount > 0 ? "success" : "default"} text={$t("{0} 在线", onlineAgentCount)} />
                </Space>
              }
              extra={
                <Button type="text" size="small" icon={<ReloadOutlined />} onClick={() => refetchAgents()} loading={agentsLoading} />
              }
              style={{ height: "100%" }}
            >
              <Spin spinning={agentsLoading}>
                {distNodes.length === 0 ? (
                  <Empty description={$t("暂无扫描器")} image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ) : (
                  <div>
                    {distNodes.slice(0, 8).map((a: any) => {
                      const online = isAgentOnline(a);
                      return (
                        <div className="home-node-row" key={a.id}>
                          <div style={{ minWidth: 0 }}>
                            <Space size={8}>
                              <Badge status={online ? "success" : "default"} />
                              <Text strong ellipsis>
                                {a.name}
                              </Text>
                            </Space>
                            <div className="home-node-meta">
                              <span>IP: {a.ip || $t("未知")}</span>
                              <span>
                                {$t("心跳:")} {formatDateTime(a.last_heartbeat)}
                              </span>
                            </div>
                          </div>
                          <Tag style={{ marginInlineEnd: 0 }}>{online ? $t("在线") : $t("离线")}</Tag>
                        </div>
                      );
                    })}
                  </div>
                )}
              </Spin>
            </Card>
          </Col>
        </Row>
      </div>

      <div
        className="home-page-ai"
        style={{
          width: stackLayout ? "100%" : aiPanelWidth,
          flex: stackLayout ? "0 0 auto" : `0 0 ${aiPanelWidth}px`,
        }}
      >
        <div style={{ flex: 1, minHeight: 0, height: "100%", width: "100%" }}>
          <AICopilot copilotOpen={true} setCopilotOpen={() => {}} panelWidth={stackLayout ? "100%" : aiPanelWidth} />
        </div>
      </div>
    </div>
  );
}

export default HomePage;
