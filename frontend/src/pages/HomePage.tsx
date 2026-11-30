import { reportError } from "../api/client";
import { useEffect, useMemo, useRef, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import {
  Card,
  Row,
  Col,
  Grid,
  Statistic,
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
  ThunderboltOutlined,
  ClusterOutlined,
  FundOutlined,
  ClockCircleOutlined,
  BugOutlined,
  SafetyOutlined,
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

import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";
import { clipLabel } from "../utils/clipLabel";
dayjs.extend(utc);
dayjs.extend(timezone);
dayjs.tz.setDefault("Asia/Shanghai");

const { Text } = Typography;

const CHART_COLORS = ["#1890ff", "#52c41a", "#faad14", "#722ed1", "#eb2f96", "#13c2c2"];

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

  const [beijingTime, setBeijingTime] = useState(() => dayjs().tz("Asia/Shanghai").format("YYYY-MM-DD HH:mm:ss"));
  const [assetSearchQuery, setAssetSearchQuery] = useState("");

  const assetSearchOptions = useMemo(
    () => [
      { value: 'ip="10.0.0.1"', label: $t("ip 查询资产 IP") },
      { value: 'ip.port=443', label: $t("ip.port 端口精确匹配") },
      { value: 'ip.port IN (80,443,8080)', label: $t("ip.port IN 多端口") },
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
    const t = setInterval(() => setBeijingTime(dayjs().tz("Asia/Shanghai").format("YYYY-MM-DD HH:mm:ss")), 1000);
    return () => clearInterval(t);
  }, []);

  const isAgentOnline = (agent: { status?: string }) => {
    return agent.status === "online";
  };

  const onlineAgentCount = useMemo(
    () => distNodes.filter((a: any) => isAgentOnline(a)).length,
    [distNodes]
  );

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
        Token: p.token_usage || 0,
      }));
  }, [overview]);

  const taskChartData = useMemo(() => {
    if (!overview?.top_tasks?.length) return [];
    return overview.top_tasks.slice(0, 8).map((t) => ({
      // Prefix the ID so tasks with the same clipped name stay separate bars.
      name: `#${t.task_id} ${clipLabel(t.task_name || $t("任务{0}", t.task_id))}`,
      fullName: t.task_name,
      [$t("资产")]: t.asset_count,
      Token: t.token_usage || 0,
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

  const projectBarConfig = useMemo(() => ({
    data: projectChartData,
    // G2 v5 Bar is a transposed Column: xField is the category (drawn on the left), yField the value.
    xField: "name",
    yField: $t("资产"),
    color: CHART_COLORS,
    autoFit: true,
    appendPadding: [8, 16, 8, 8],
    axis: {
      x: { title: false, labelAutoHide: false, labelAutoEllipsis: true, size: 120, labelFontSize: 11 },
      y: { title: false, labelFontSize: 11, grid: true },
    },
    tooltip: { formatter: (d: Record<string, unknown> & { name: string; fullName?: string }) => [`${d.fullName ?? d.name}`, $t("资产: {0}", d[$t("资产")])] },
  }), [projectChartData]);

  const taskBarConfig = useMemo(() => ({
    data: taskChartData,
    // G2 v5 Bar is a transposed Column: xField is the category (drawn on the left), yField the value.
    xField: "name",
    yField: $t("资产"),
    color: CHART_COLORS,
    autoFit: true,
    appendPadding: [8, 16, 8, 8],
    axis: {
      x: { title: false, labelAutoHide: false, labelAutoEllipsis: true, size: 120, labelFontSize: 11 },
      y: { title: false, labelFontSize: 11, grid: true },
    },
    tooltip: { formatter: (d: Record<string, unknown> & { name: string; fullName?: string }) => [`${d.fullName ?? d.name}`, $t("资产: {0}", d[$t("资产")])] },
  }), [taskChartData]);

  const dailyNewTrend = useMemo(() => {
    if (overview?.daily_new?.length) {
      return overview.daily_new.map((d) => ({ date: d.date.slice(5), value: d.count }));
    }
    const days = Array.from({ length: 7 }, (_, i) =>
      dayjs().tz("Asia/Shanghai").subtract(6 - i, "day").format("YYYY-MM-DD")
    );
    const bucket: Record<string, number> = {};
    days.forEach((d) => {
      bucket[d] = 0;
    });
    (overview?.this_week_new_assets || []).forEach((asset) => {
      const ts = asset.first_seen_at || asset.last_seen_at;
      if (!ts) return;
      const d = dayjs(ts).tz("Asia/Shanghai").format("YYYY-MM-DD");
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
      color: "#1677ff",
      point: {
        size: 4,
        shape: "circle",
      },
      tooltip: {
        formatter: (d: { date: string; value: number }) => [`${d.date}`, $t("新增: {0}", d.value)],
      },
    }),
    [dailyNewTrend]
  );

  const realtimeSummaryData = useMemo(
    () => [
      { type: $t("今日新增"), value: overview?.today_added ?? 0 },
      { type: $t("本周新增"), value: overview?.week_added ?? 0 },
      { type: $t("本月新增"), value: overview?.month_added ?? 0 },
      { type: $t("活跃资产"), value: overview?.active_assets ?? 0 },
    ],
    [overview]
  );

  const realtimeSummaryConfig = useMemo(
    () => ({
      data: realtimeSummaryData,
      xField: "value",
      yField: "type",
      color: ["#52c41a", "#faad14", "#1677ff", "#ff4d4f"],
      tooltip: {
        formatter: (d: { type: string; value: number }) => [d.type, `${d.value}`],
      },
    }),
    [realtimeSummaryData]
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
      color: ["#13c2c2", "#722ed1"],
      label: {
        text: "value",
        style: {
          fontWeight: "bold",
        },
      },
      legend: {
        color: {
          position: "bottom",
          rowPadding: 4,
        },
      },
      tooltip: {
        formatter: (d: { type: string; value: number }) => [d.type, `${d.value}`],
      },
    }),
    [weekMixData]
  );

  const aiPanelWidth = screens.xxl ? 460 : 400;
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

  return (
    <div className={`page-fill home-page${stackLayout ? " home-page-stack" : ""}`}>
      <div className="home-page-main">
        <Card size="small">
          <Space direction="vertical" size={12} style={{ width: "100%" }}>
            <Row align="middle" justify="space-between" gutter={[12, 12]}>
              <Col>
                <Space size={8}>
                  <ClockCircleOutlined />
                  <Text strong style={{ fontVariantNumeric: "tabular-nums" }}>
                    {$t("北京时间")} {beijingTime}
                  </Text>
                </Space>
              </Col>
              <Col>
                <Button
                  size="small"
                  icon={<ReloadOutlined />}
                  onClick={() => {
                    void refetchOverview();
                    void refetchAgents();
                  }}
                  loading={overviewLoading || agentsLoading}
                >
                  {$t("刷新")}
                </Button>
              </Col>
            </Row>
            {overviewError ? (
              <Alert
                type="error"
                showIcon
                message={$t("无法加载首页数据")}
                action={<Button size="small" onClick={() => void refetchOverview()}>{$t("重试")}</Button>}
              />
            ) : null}
            <Spin spinning={overviewLoading || agentsLoading}>
              <Row gutter={[16, 16]} style={{ marginTop: 8 }}>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title={$t("项目数量")} value={overview?.total_projects ?? 0} prefix={<ProjectOutlined />} valueStyle={{ color: "#1677ff" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title={$t("任务数量")} value={overview?.total_tasks ?? 0} prefix={<DashboardOutlined />} valueStyle={{ color: "#52c41a" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title={$t("资产数量")} value={overview?.total_assets ?? 0} prefix={<DatabaseOutlined />} valueStyle={{ color: "#722ed1" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title={$t("扫描器在线")} value={onlineAgentCount} prefix={<ClusterOutlined />} valueStyle={{ color: onlineAgentCount > 0 ? "#13c2c2" : "#ff4d4f" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title={$t("指纹资产")} value={overview?.total_fingerprints ?? 0} prefix={<SafetyOutlined />} valueStyle={{ color: "#fa8c16" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title={$t("风险项")} value={overview?.total_vulns ?? 0} prefix={<BugOutlined />} valueStyle={{ color: (overview?.total_vulns ?? 0) > 0 ? "#f5222d" : "#8c8c8c" }} />
                </Col>
              </Row>
              <Row gutter={[12, 12]} style={{ marginTop: 12 }}>
                {workTips.map((tip, idx) => (
                  <Col xs={24} md={8} key={`tip_${idx}`}>
                    <Alert type={tip.type} showIcon message={tip.text} style={{ padding: "6px 10px", height: "100%" }} />
                  </Col>
                ))}
              </Row>
            </Spin>
          </Space>
        </Card>

        <Card
          size="small"
          title={$t("资产搜索")}
          style={{ borderTop: "2px solid #1677ff" }}
        >
          <div
            style={{
              padding: "6px 4px 2px",
              borderRadius: 14,
              background: "linear-gradient(135deg, #eff6ff 0%, #ffffff 58%, #f8fafc 100%)",
            }}
          >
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
                size="large"
                allowClear
                prefix={<SearchOutlined />}
                placeholder={$t("输入 DSL，例如 ip=\"10.0.0.1\"、domain=\"example.com\"、ip.port IN (80,443)")}
                enterButton={$t("搜索资产")}
                onSearch={() => submitAssetSearch()}
              />
            </AutoComplete>
            <Space size={6} wrap style={{ marginTop: 10 }}>
              {assetSearchOptions.slice(0, 6).map((item) => (
                <Tag key={item.value} color="blue" style={{ cursor: "pointer" }} onClick={() => submitAssetSearch(item.value)}>
                  {item.value}
                </Tag>
              ))}
            </Space>
          </div>
        </Card>

        <Card
          size="small"
          title={$t("快捷入口")}
        >
          <Space wrap>
            <Link to="/projects"><Button icon={<ProjectOutlined />}>{$t("项目管理")}</Button></Link>
            <Link to="/scan-tasks"><Button icon={<DashboardOutlined />}>{$t("扫描任务")}</Button></Link>
            <Link to="/assets"><Button icon={<DatabaseOutlined />}>{$t("资产列表")}</Button></Link>
            <Link to="/nodes"><Button icon={<ClusterOutlined />}>{$t("分布式节点")}</Button></Link>
          </Space>
        </Card>

        <Row gutter={[16, 16]}>
          <Col xs={24} sm={12} lg={8} xl={12} xxl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={<Space><FundOutlined /><span>{$t("项目资产分布")}</span></Space>} style={{ height: "100%", borderTop: "2px solid #1677ff" }}>
              {projectChartData.length === 0 ? (
                <div style={{ height: 210, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <Empty description={$t("暂无项目数据")} />
                </div>
              ) : (
                <div style={{ height: 210 }}>
                  <Bar {...projectBarConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={8} xl={12} xxl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={<Space><ThunderboltOutlined /><span>{$t("任务资产Top")}</span></Space>} style={{ height: "100%", borderTop: "2px solid #52c41a" }}>
              {taskChartData.length === 0 ? (
                <div style={{ height: 210, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <Empty description={$t("暂无任务数据")} />
                </div>
              ) : (
                <div style={{ height: 210 }}>
                  <Bar {...taskBarConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={8} xl={12} xxl={8} style={{ minWidth: 0 }}>
            <Card
              size="small"
              title={<Space><ThunderboltOutlined /><span>{$t("实时资产动态")}</span></Space>}
              style={{ height: "100%", borderTop: "2px solid #faad14" }}
            >
              <div style={{ height: 210, overflow: "auto" }}>
                <List
                  size="small"
                  dataSource={overview?.today_new_assets?.slice(0, 8) ?? []}
                  renderItem={(item) => (
                    <List.Item style={{ padding: "4px 0" }}>
                      <Link
                        to={`/assets/${item.id}`}
                        style={{ display: "flex", alignItems: "center", gap: 8, width: "100%", minWidth: 0 }}
                      >
                        <LinkOutlined style={{ flexShrink: 0 }} />
                        <Text ellipsis={{ tooltip: formatAssetDisplay(item) }} style={{ flex: 1, minWidth: 0 }}>{formatAssetDisplay(item)}</Text>
                        <Tag color="green" style={{ flexShrink: 0, marginInlineEnd: 0 }}>{$t("新增")}</Tag>
                      </Link>
                    </List.Item>
                  )}
                  locale={{ emptyText: $t("暂无实时变更") }}
                />
              </div>
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={12} xl={12} xxl={12} style={{ minWidth: 0 }}>
            <Card size="small" title={<Space><FundOutlined /><span>{$t("每日新增趋势")}</span></Space>} style={{ height: "100%", borderTop: "2px solid #722ed1" }}>
              {dailyNewTrend.length === 0 ? (
                <div style={{ height: 210, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <Empty description={$t("暂无趋势数据")} />
                </div>
              ) : (
                <div style={{ height: 210 }}>
                  <Line {...dailyTrendConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={12} xl={12} xxl={12} style={{ minWidth: 0 }}>
            <Card size="small" title={$t("近7天新增/变更占比")} style={{ height: "100%", borderTop: "2px solid #13c2c2" }}>
              <div style={{ height: 210 }}>
                <Pie {...weekMixConfig} />
              </div>
            </Card>
          </Col>
        </Row>

        <Row gutter={[16, 16]}>
          <Col xs={24} lg={8} xl={10} xxl={8} style={{ minWidth: 0 }}>
            <Card
              size="small"
              title={<Space><DatabaseOutlined /><span>{$t("资产概览")}</span></Space>}
              style={{ height: "100%", borderTop: "2px solid #faad14" }}
              styles={{ body: { padding: 12 } }}
            >
              <Spin spinning={overviewLoading}>
                <Row gutter={[12, 12]}>
                  <Col span={12}>
                    <Statistic title={$t("独立 IP")} value={overview?.unique_ips ?? 0} valueStyle={{ fontSize: 20 }} />
                  </Col>
                  <Col span={12}>
                    <Statistic title={$t("独立域名")} value={overview?.unique_domains ?? 0} valueStyle={{ fontSize: 20 }} />
                  </Col>
                  <Col span={12}>
                    <Statistic title={$t("国家/地区")} value={overview?.countries ?? 0} valueStyle={{ fontSize: 20 }} />
                  </Col>
                  <Col span={12}>
                    <Statistic title={$t("离线资产")} value={overview?.inactive_assets ?? 0} valueStyle={{ fontSize: 20 }} />
                  </Col>
                </Row>
              </Spin>
            </Card>
          </Col>
          <Col xs={24} lg={16} xl={14} xxl={16} style={{ minWidth: 0 }}>
            <Card
              size="small"
              title={
                <Space wrap>
                  <ClusterOutlined />
                  <span>{$t("扫描器通联")}</span>
                  <Badge status="success" text={$t("{0} 在线", onlineAgentCount)} />
                </Space>
              }
              extra={<Button type="text" size="small" icon={<ReloadOutlined />} onClick={() => refetchAgents()} loading={agentsLoading} />}
              style={{ height: "100%" }}
            >
              <Spin spinning={agentsLoading}>
                {distNodes.length === 0 ? (
                  <Empty description={$t("暂无扫描器")} image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ) : (
                  <Row gutter={[12, 12]}>
                    {distNodes.map((a: any) => {
                      const online = isAgentOnline(a);
                      return (
                        <Col key={a.id} xs={24} sm={12} xxl={8}>
                          <Card
                            size="small"
                            style={{ height: "100%" }}
                            title={<Space size={8}><Badge status={online ? "success" : "error"} /><Text strong>{a.name}</Text></Space>}
                            extra={<Tag color={online ? "green" : "red"}>{online ? $t("在线") : $t("离线")}</Tag>}
                            styles={{ body: { padding: 10 } }}
                          >
                            <Space direction="vertical" size={4} style={{ width: "100%" }}>
                              <Text type="secondary" style={{ fontSize: 12 }}>
                                {$t("心跳:")} {formatDateTime(a.last_heartbeat)}
                              </Text>
                              <Text type="secondary" style={{ fontSize: 12 }}>
                                IP: {a.ip || $t("未知")}
                              </Text>
                              {a.version ? <Tag>{a.version}</Tag> : null}
                              {a.description ? <Text ellipsis>{a.description}</Text> : null}
                            </Space>
                          </Card>
                        </Col>
                      );
                    })}
                  </Row>
                )}
              </Spin>
            </Card>
          </Col>
        </Row>
      </div>

      {}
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
