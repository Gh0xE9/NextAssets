import { memo, useEffect, useMemo, useState } from "react";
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
  RobotOutlined,
  BugOutlined,
  AppstoreOutlined,
  FileProtectOutlined,
} from "@ant-design/icons";
import ReactECharts from "echarts-for-react";
import dayjs from "dayjs";
import timezone from "dayjs/plugin/timezone";
import utc from "dayjs/plugin/utc";
import { useQuery } from "@tanstack/react-query";
import AICopilot from "../components/AICopilot";
import {
  type AssetSummary,
  useNodesQuery,
  useDashboardOverviewQuery,
} from "../hooks/useAppQueries";
import { listScanTasks, type DistScanTask } from "../api/dist";
import { agentApi } from "../api/agent";
import { useThemeMode } from "../theme/ThemeProvider";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";
import { clipLabel } from "../utils/clipLabel";

dayjs.extend(utc);
dayjs.extend(timezone);

const { Text } = Typography;

const LiveClock = memo(function LiveClock() {
  const [clock, setClock] = useState(() => formatDateTime(new Date()));
  useEffect(() => {
    const t = setInterval(() => setClock(formatDateTime(new Date())), 1000);
    return () => clearInterval(t);
  }, []);
  return (
    <span className="home-toolbar-clock">
      {$t("本地时间")} {clock}
    </span>
  );
});

function isActiveTask(status?: string) {
  return status === "running" || status === "dispatched" || status === "pausing";
}
function isQueuedTask(status?: string) {
  return status === "pending" || status === "retry_wait" || status === "interrupted";
}

function HomePage() {
  const screens = Grid.useBreakpoint();
  const navigate = useNavigate();
  const { isDark } = useThemeMode();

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
  const { data: aiStatus } = useQuery({
    queryKey: ["ai-status-home"],
    queryFn: async () => (await agentApi.status()).data,
    staleTime: 30_000,
    retry: false,
  });

  const aiReady = !!(aiStatus?.enabled && aiStatus?.configured);
  const [copilotOpen, setCopilotOpen] = useState(false);
  useEffect(() => {
    setCopilotOpen(aiReady);
  }, [aiReady]);

  const [assetSearchQuery, setAssetSearchQuery] = useState("");

  const assetSearchOptions = useMemo(
    () => [
      { value: 'ip="10.0.0.1"', label: $t("ip 查询资产 IP") },
      { value: "ip.port=443", label: $t("ip.port 端口精确匹配") },
      { value: "ip.port IN (80,443,8080)", label: $t("ip.port IN 多端口") },
      { value: 'domain="example.com"', label: $t("domain 域名查询") },
      { value: 'country="cn"', label: $t("country 国家") },
      { value: 'create_time>="1989-01-01"', label: $t("create_time 创建时间") },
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

  const isAgentOnline = (agent: { status?: string }) => agent.status === "online";
  const liveNodes = useMemo(
    () => (Array.isArray(distNodes) ? distNodes : []).filter((a: any) => a.status !== "terminated" && !a.archived_at),
    [distNodes]
  );
  const onlineAgentCount = useMemo(() => liveNodes.filter((a: any) => isAgentOnline(a)).length, [liveNodes]);
  const offlineAgentCount = useMemo(() => liveNodes.filter((a: any) => !isAgentOnline(a)).length, [liveNodes]);
  const runningTaskCount = overview?.running_tasks ?? recentTasks.filter((t) => isActiveTask(t.status)).length;
  const queuedTaskCount = overview?.queued_tasks ?? recentTasks.filter((t) => isQueuedTask(t.status)).length;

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

  const chartPalette = useMemo(
    () => ({
      text: isDark ? "#cbd5e1" : "#475569",
      muted: isDark ? "#64748b" : "#94a3b8",
      grid: isDark ? "rgba(148,163,184,0.12)" : "rgba(15,23,42,0.06)",
      tooltipBg: isDark ? "#1e293b" : "#ffffff",
      tooltipBorder: isDark ? "#334155" : "#e2e8f0",
      tooltipText: isDark ? "#f1f5f9" : "#0f172a",
      primary: isDark ? "#3b82f6" : "#2563eb",
      primaryEnd: isDark ? "#60a5fa" : "#3b82f6",
      accent: isDark ? "#10b981" : "#059669",
    }),
    [isDark]
  );

  const projectChartData = useMemo(() => {
    if (!overview?.project_stats?.length) return [];
    return [...overview.project_stats]
      .sort((a, b) => b.asset_count - a.asset_count)
      .slice(0, 6)
      .map((p) => ({
        name: clipLabel(p.project_name || $t("项目{0}", p.project_id), 14),
        fullName: p.project_name || $t("项目 {0}", p.project_id),
        value: p.asset_count,
      }));
  }, [overview]);

  const taskChartData = useMemo(() => {
    if (!overview?.top_tasks?.length) return [];
    return overview.top_tasks.slice(0, 6).map((t) => ({
      name: `#${t.task_id} ${clipLabel(t.task_name || "", 12)}`,
      fullName: t.task_name || $t("任务{0}", t.task_id),
      value: t.asset_count,
    }));
  }, [overview]);

  const dailyNewTrend = useMemo(() => {
    if (overview?.daily_new?.length) {
      return overview.daily_new.map((d) => ({ date: d.date.slice(5), value: d.count }));
    }
    return Array.from({ length: 7 }, (_, i) => ({
      date: dayjs().subtract(6 - i, "day").format("MM-DD"),
      value: 0,
    }));
  }, [overview?.daily_new]);

  const makeBarOption = (items: { name: string; fullName: string; value: number }[], colorStart: string, colorEnd: string) => ({
    backgroundColor: "transparent",
    grid: { top: 10, right: 20, bottom: 20, left: 10, containLabel: true },
    tooltip: {
      trigger: "axis",
      axisPointer: { type: "shadow" },
      backgroundColor: chartPalette.tooltipBg,
      borderColor: chartPalette.tooltipBorder,
      textStyle: { color: chartPalette.tooltipText, fontSize: 12 },
      formatter: (params: Array<{ dataIndex: number; value: number }>) => {
        const p = params[0];
        if (!p) return "";
        const item = items[p.dataIndex];
        return `<b>${item?.fullName ?? ""}</b><br/>${$t("资产")}: <b>${p.value}</b>`;
      },
    },
    xAxis: {
      type: "value",
      splitLine: { lineStyle: { color: chartPalette.grid } },
      axisLabel: { color: chartPalette.muted, fontSize: 11 },
    },
    yAxis: {
      type: "category",
      inverse: true,
      data: items.map((i) => i.name),
      axisLine: { show: false },
      axisTick: { show: false },
      axisLabel: { color: chartPalette.text, fontSize: 11 },
    },
    series: [
      {
        type: "bar",
        barMaxWidth: 16,
        data: items.map((i) => i.value),
        itemStyle: {
          borderRadius: [0, 6, 6, 0],
          color: {
            type: "linear",
            x: 0,
            y: 0,
            x2: 1,
            y2: 0,
            colorStops: [
              { offset: 0, color: colorStart },
              { offset: 1, color: colorEnd },
            ],
          },
        },
      },
    ],
  });

  const projectBarOption = useMemo(
    () => makeBarOption(projectChartData, chartPalette.primary, chartPalette.primaryEnd),
    [projectChartData, chartPalette]
  );

  const taskBarOption = useMemo(
    () => makeBarOption(taskChartData, "#0ea5e9", "#38bdf8"),
    [taskChartData, chartPalette]
  );

  const weekMixOption = useMemo(() => {
    const added = overview?.last7_added ?? 0;
    const updated = overview?.week_updated ?? 0;
    return {
      backgroundColor: "transparent",
      tooltip: {
        trigger: "item",
        backgroundColor: chartPalette.tooltipBg,
        borderColor: chartPalette.tooltipBorder,
        textStyle: { color: chartPalette.tooltipText, fontSize: 12 },
      },
      legend: {
        bottom: 0,
        icon: "circle",
        itemWidth: 8,
        itemHeight: 8,
        textStyle: { color: chartPalette.text, fontSize: 12 },
      },
      series: [
        {
          type: "pie",
          radius: ["54%", "76%"],
          center: ["50%", "44%"],
          avoidLabelOverlap: true,
          itemStyle: { borderRadius: 6, borderColor: isDark ? "#111827" : "#ffffff", borderWidth: 2 },
          label: { show: false },
          emphasis: { label: { show: true, fontSize: 13, fontWeight: 600, color: chartPalette.text } },
          data: [
            { name: $t("近7天新增"), value: added, itemStyle: { color: chartPalette.primary } },
            { name: $t("近7天变更"), value: updated, itemStyle: { color: "#8b5cf6" } },
          ],
        },
      ],
    };
  }, [overview, chartPalette, isDark]);

  const dailyTrendOption = useMemo(
    () => ({
      backgroundColor: "transparent",
      grid: { top: 14, right: 16, bottom: 24, left: 10, containLabel: true },
      tooltip: {
        trigger: "axis",
        backgroundColor: chartPalette.tooltipBg,
        borderColor: chartPalette.tooltipBorder,
        textStyle: { color: chartPalette.tooltipText, fontSize: 12 },
      },
      xAxis: {
        type: "category",
        boundaryGap: false,
        data: dailyNewTrend.map((d) => d.date),
        axisLine: { lineStyle: { color: chartPalette.grid } },
        axisLabel: { color: chartPalette.muted, fontSize: 11 },
      },
      yAxis: {
        type: "value",
        minInterval: 1,
        splitLine: { lineStyle: { color: chartPalette.grid } },
        axisLabel: { color: chartPalette.muted, fontSize: 11 },
      },
      series: [
        {
          name: $t("新增"),
          type: "line",
          smooth: true,
          symbol: "circle",
          symbolSize: 6,
          data: dailyNewTrend.map((d) => d.value),
          lineStyle: { width: 2.5, color: chartPalette.primary },
          itemStyle: { color: chartPalette.primary },
          areaStyle: {
            color: {
              type: "linear",
              x: 0,
              y: 0,
              x2: 0,
              y2: 1,
              colorStops: [
                { offset: 0, color: isDark ? "rgba(59,130,246,0.32)" : "rgba(37,99,235,0.22)" },
                { offset: 1, color: "rgba(37,99,235,0.01)" },
              ],
            },
          },
        },
      ],
    }),
    [dailyNewTrend, chartPalette, isDark]
  );

  const workTips = useMemo(() => {
    const tips: { type: "success" | "info" | "warning" | "error"; text: string }[] = [];
    if (onlineAgentCount <= 0) {
      tips.push({ type: "error", text: $t("当前没有在线扫描器，请先检查扫描节点状态。") });
    }
    if ((overview?.total_vulns ?? 0) > 0) {
      tips.push({ type: "warning", text: $t("当前共发现 {0} 个风险项，建议在漏洞中心优先复核。", overview?.total_vulns ?? 0) });
    }
    if (queuedTaskCount > 0) {
      tips.push({ type: "info", text: $t("有 {0} 个任务在排队，节点空闲后会自动继续。", queuedTaskCount) });
    }
    return tips.slice(0, 2);
  }, [onlineAgentCount, overview, queuedTaskCount]);

  const kpiItems = [
    { key: "projects", label: $t("项目"), value: overview?.total_projects ?? 0, to: "/projects", icon: <ProjectOutlined /> },
    { key: "tasks", label: $t("任务"), value: overview?.total_tasks ?? 0, to: "/scan-tasks", icon: <DashboardOutlined /> },
    { key: "assets", label: $t("资产"), value: overview?.total_assets ?? 0, to: "/assets", icon: <DatabaseOutlined /> },
    {
      key: "nodes",
      label: $t("在线节点"),
      value: onlineAgentCount,
      to: "/nodes",
      icon: <ClusterOutlined />,
      tone: onlineAgentCount > 0 ? "ok" : "alert",
    },
    { key: "finger", label: $t("指纹"), value: overview?.total_fingerprints ?? 0, to: "/rules", icon: <FileProtectOutlined /> },
    {
      key: "vulns",
      label: $t("风险"),
      value: overview?.total_vulns ?? 0,
      to: "/vulns",
      icon: <BugOutlined />,
      tone: (overview?.total_vulns ?? 0) > 0 ? "alert" : undefined,
    },
  ] as const;

  const taskStatusTag = (task: DistScanTask) => {
    const s = task.status || "";
    if (isActiveTask(s)) return <Tag color="processing">{$t("运行中")}</Tag>;
    if (isQueuedTask(s)) return <Tag color="blue">{$t("排队中")}</Tag>;
    if (s === "completed") return <Tag color="success">{$t("已完成")}</Tag>;
    if (s === "failed") return <Tag color="error">{$t("失败")}</Tag>;
    if (s === "cancelled" || s === "canceled") return <Tag>{$t("已取消")}</Tag>;
    if (s === "paused" || s === "pausing") return <Tag color="warning">{$t("已暂停")}</Tag>;
    return <Tag>{s || "-"}</Tag>;
  };

  const refreshAll = () => {
    void refetchOverview();
    void refetchAgents();
    void refetchTasks();
  };

  const showAiRail = aiReady && copilotOpen && !!screens.xl;
  const aiPanelWidth = screens.xxl ? 380 : 340;

  return (
    <div className={`page-fill home-page${showAiRail ? "" : " home-page-full"}`}>
      <div className="home-page-main">
        <Card size="small" className="home-hero-card">
          <div className="home-toolbar">
            <div className="home-toolbar-title">
              <div className="na-page-header-icon" style={{ width: 32, height: 32, fontSize: 16 }}>
                <AppstoreOutlined />
              </div>
              <strong>{$t("态势总览")}</strong>
              <LiveClock />
            </div>
            <Space size={8} wrap>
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
              {!aiReady ? (
                <Link to="/settings?tab=ai">
                  <Button size="small" icon={<RobotOutlined />}>
                    {$t("启用 AI 助手")}
                  </Button>
                </Link>
              ) : screens.xl ? (
                <Button size="small" icon={<RobotOutlined />} onClick={() => setCopilotOpen((v) => !v)}>
                  {copilotOpen ? $t("收起助手") : $t("展开助手")}
                </Button>
              ) : null}
              <Button
                size="small"
                icon={<ReloadOutlined />}
                onClick={refreshAll}
                loading={overviewLoading || agentsLoading || tasksLoading}
              >
                {$t("刷新")}
              </Button>
            </Space>
          </div>

          {overviewError ? (
            <Alert
              type="error"
              showIcon
              style={{ marginTop: 12 }}
              title={$t("无法加载首页数据")}
              action={
                <Button size="small" onClick={() => void refetchOverview()}>
                  {$t("重试")}
                </Button>
              }
            />
          ) : null}

          {!aiReady ? (
            <Alert
              type="info"
              showIcon
              className="home-ai-hint"
              style={{ marginTop: 12 }}
              title={$t("AI 助手未启用")}
              description={
                <span>
                  {$t("在")} <Link to="/settings?tab=ai">{$t("系统设置 · AI 助手")}</Link>{" "}
                  {$t("中填写接口地址、API Key 和模型并开启后即可对话。")}
                </span>
              }
            />
          ) : null}

          <Spin spinning={overviewLoading || agentsLoading}>
            <div className="home-kpi-grid" style={{ marginTop: 14 }}>
              {kpiItems.map((item) => (
                <Link to={item.to} className="home-kpi" key={item.key}>
                  <div className="home-kpi-label" style={{ display: "flex", alignItems: "center", justifyContent: "space-between" }}>
                    <span>{item.label}</span>
                    <span style={{ opacity: 0.55, fontSize: 13 }}>{item.icon}</span>
                  </div>
                  <div
                    className={`home-kpi-value${
                      "tone" in item && item.tone === "alert" ? " is-alert" : "tone" in item && item.tone === "ok" ? " is-ok" : ""
                    }`}
                  >
                    {item.value}
                  </div>
                </Link>
              ))}
            </div>

            <div className="home-ops-strip">
              <div className="home-ops-pill">
                <span className="home-ops-pill-label">{$t("运行中")}</span>
                <strong>{runningTaskCount}</strong>
              </div>
              <div className="home-ops-pill">
                <span className="home-ops-pill-label">{$t("排队中")}</span>
                <strong>{queuedTaskCount}</strong>
              </div>
              <div className="home-ops-pill">
                <span className="home-ops-pill-label">{$t("离线节点")}</span>
                <strong>{offlineAgentCount}</strong>
              </div>
              <div className="home-ops-pill">
                <span className="home-ops-pill-label">{$t("今日新增")}</span>
                <strong>{overview?.today_added ?? 0}</strong>
              </div>
              <div className="home-ops-pill">
                <span className="home-ops-pill-label">{$t("本周新增")}</span>
                <strong>{overview?.week_added ?? 0}</strong>
              </div>
              <div className="home-ops-pill">
                <span className="home-ops-pill-label">{$t("活跃资产")}</span>
                <strong>{overview?.active_assets ?? 0}</strong>
              </div>
            </div>

            {workTips.length ? (
              <div className="home-tips">
                {workTips.map((tip, idx) => (
                  <Alert key={`tip_${idx}`} type={tip.type} showIcon title={tip.text} />
                ))}
              </div>
            ) : null}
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
            {assetSearchOptions.map((item) => (
              <Tag key={item.value} className="home-search-hint" onClick={() => submitAssetSearch(item.value)}>
                {item.value}
              </Tag>
            ))}
          </div>
        </Card>

        <Row gutter={[14, 14]}>
          <Col xs={24} lg={12} xl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("项目资产分布")} className="home-panel">
              {projectChartData.length === 0 ? (
                <div className="home-chart-empty">
                  <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无项目数据")} />
                </div>
              ) : (
                <div className="home-chart">
                  <ReactECharts option={projectBarOption} notMerge style={{ height: "100%", width: "100%" }} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} lg={12} xl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("任务资产Top")} className="home-panel">
              {taskChartData.length === 0 ? (
                <div className="home-chart-empty">
                  <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无任务数据")} />
                </div>
              ) : (
                <div className="home-chart">
                  <ReactECharts option={taskBarOption} notMerge style={{ height: "100%", width: "100%" }} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} lg={12} xl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("近7天新增/变更占比")} className="home-panel">
              <div className="home-chart">
                <ReactECharts option={weekMixOption} notMerge style={{ height: "100%", width: "100%" }} />
              </div>
            </Card>
          </Col>
          <Col xs={24} lg={12} xl={14} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("每日新增趋势")} className="home-panel">
              <div className="home-chart">
                <ReactECharts option={dailyTrendOption} notMerge style={{ height: "100%", width: "100%" }} />
              </div>
            </Card>
          </Col>
          <Col xs={24} xl={10} style={{ minWidth: 0 }}>
            <Card
              size="small"
              className="home-panel"
              title={$t("实时资产动态")}
              extra={
                <Link to="/assets">
                  <Button type="link" size="small" style={{ paddingInline: 0 }}>
                    {$t("查看全部")}
                  </Button>
                </Link>
              }
            >
              <div className="home-chart home-chart-scroll">
                <List
                  className="home-live-list"
                  size="small"
                  dataSource={overview?.today_new_assets?.slice(0, 8) ?? []}
                  renderItem={(item) => (
                    <List.Item>
                      <Link to={`/assets/${item.id}`} className="home-live-link">
                        <LinkOutlined className="home-live-icon" />
                        <Text ellipsis={{ tooltip: formatAssetDisplay(item) }} className="home-live-text">
                          {formatAssetDisplay(item)}
                        </Text>
                        <Tag color="blue" className="home-live-tag">{$t("新增")}</Tag>
                      </Link>
                    </List.Item>
                  )}
                  locale={{ emptyText: $t("暂无实时变更") }}
                />
              </div>
            </Card>
          </Col>
        </Row>

        <Row gutter={[14, 14]}>
          <Col xs={24} lg={8} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("资产概览")} className="home-panel">
              <Spin spinning={overviewLoading}>
                <div className="home-mini-grid">
                  <div className="home-mini">
                    <span>{$t("独立 IP")}</span>
                    <strong>{overview?.unique_ips ?? 0}</strong>
                  </div>
                  <div className="home-mini">
                    <span>{$t("独立域名")}</span>
                    <strong>{overview?.unique_domains ?? 0}</strong>
                  </div>
                  <div className="home-mini">
                    <span>{$t("国家/地区")}</span>
                    <strong>{overview?.countries ?? 0}</strong>
                  </div>
                  <div className="home-mini">
                    <span>{$t("离线资产")}</span>
                    <strong>{overview?.inactive_assets ?? 0}</strong>
                  </div>
                </div>
              </Spin>
            </Card>
          </Col>
          <Col xs={24} lg={8} style={{ minWidth: 0 }}>
            <Card
              size="small"
              className="home-panel"
              title={$t("最近任务")}
              extra={
                <Link to="/scan-tasks">
                  <Button type="link" size="small" style={{ paddingInline: 0 }}>
                    {$t("查看全部")}
                  </Button>
                </Link>
              }
            >
              <Spin spinning={tasksLoading}>
                {recentTasks.length === 0 ? (
                  <Empty description={$t("暂无任务")} image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ) : (
                  <List
                    className="home-live-list"
                    size="small"
                    dataSource={recentTasks.slice(0, 7)}
                    renderItem={(task) => (
                      <List.Item>
                        <Link to={`/tasks/${task.id}`} className="home-live-link">
                          <Text ellipsis className="home-live-text">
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
              className="home-panel"
              title={
                <Space size={8}>
                  <span>{$t("扫描器通联")}</span>
                  <Badge status={onlineAgentCount > 0 ? "success" : "default"} text={$t("{0} 在线", onlineAgentCount)} />
                </Space>
              }
              extra={
                <Button type="text" size="small" icon={<ReloadOutlined />} onClick={() => refetchAgents()} loading={agentsLoading} />
              }
            >
              <Spin spinning={agentsLoading}>
                {liveNodes.length === 0 ? (
                  <Empty description={$t("暂无扫描器")} image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ) : (
                  <div>
                    {liveNodes.slice(0, 6).map((a: any) => {
                      const online = isAgentOnline(a);
                      return (
                        <div className="home-node-row" key={a.id}>
                          <div className="home-node-main">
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
                          <Tag color={online ? "success" : "default"} className="home-live-tag">
                            {online ? $t("在线") : $t("离线")}
                          </Tag>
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

      {showAiRail ? (
        <div className="home-page-ai" style={{ width: aiPanelWidth, flex: `0 0 ${aiPanelWidth}px` }}>
          <AICopilot copilotOpen={true} setCopilotOpen={setCopilotOpen} panelWidth={aiPanelWidth} />
        </div>
      ) : null}
    </div>
  );
}

export default HomePage;
