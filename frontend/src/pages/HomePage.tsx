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
  Modal,
  message,
  Input,
  AutoComplete,
} from "antd";
import {
  ReloadOutlined,
  DollarOutlined,
  LinkOutlined,
  DashboardOutlined,
  ProjectOutlined,
  DatabaseOutlined,
  ThunderboltOutlined,
  ClusterOutlined,
  DeleteOutlined,
  FundOutlined,
  ClockCircleOutlined,
  CodeOutlined,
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
  useApiBalancesQuery,
  useDashboardOverviewQuery,
  useDeleteAgentMutation,
} from "../hooks/useAppQueries";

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
    data: balances = [],
    isLoading: loading,
    refetch: refetchBalances,
  } = useApiBalancesQuery();
  const {
    data: overview,
    isLoading: overviewLoading,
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
      { value: 'ip="10.0.0.1"', label: 'ip 查询资产 IP' },
      { value: 'ip.port=443', label: 'ip.port 端口精确匹配' },
      { value: 'ip.port IN (80,443,8080)', label: 'ip.port IN 多端口' },
      { value: 'domain="example.com"', label: 'domain 域名查询' },
      { value: 'hash="c4ca4238a0b923820dcc509a6f75849b"', label: 'hash 资产 hash' },
      { value: 'country="cn"', label: 'country 国家' },
      { value: 'province="福建"', label: 'province 省份' },
      { value: 'create_time>="1989-01-01"', label: 'create_time 创建时间' },
      { value: 'update_time>="1989-01-01"', label: 'update_time 更新时间' },
    ],
    []
  );

  const submitAssetSearch = (value?: string) => {
    const query = (value ?? assetSearchQuery).trim();
    if (!query) {
      message.warning("请输入资产搜索条件");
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
        name: (p.project_name || `项目${p.project_id}`).slice(0, 10),
        fullName: p.project_name || `项目 ${p.project_id}`,
        资产: p.asset_count,
        任务: p.task_count,
        Token: p.token_usage || 0,
      }));
  }, [overview]);

  const taskChartData = useMemo(() => {
    if (!overview?.top_tasks?.length) return [];
    return overview.top_tasks.slice(0, 8).map((t) => ({
      name: (t.task_name || `任务${t.task_id}`).slice(0, 10),
      fullName: t.task_name,
      资产: t.asset_count,
      Token: t.token_usage || 0,
    }));
  }, [overview]);

  const formatTokens = (value?: number) => {
    const n = Number(value || 0);
    if (n >= 1_000_000) return `${(n / 1_000_000).toFixed(2)}M`;
    if (n >= 1_000) return `${(n / 1_000).toFixed(1)}K`;
    return `${n}`;
  };

  const formatAssetDisplay = (asset: AssetSummary) => {
    const parts: string[] = [];
    if (asset.domain) {
      parts.push(asset.domain);
      if (asset.ip) parts.push(`(${asset.ip})`);
    } else if (asset.ip) {
      parts.push(asset.ip);
    }
    if (asset.title) parts.push(`- ${asset.title}`);
    return parts.length > 0 ? parts.join(" ") : asset.unique_key;
  };

  const projectBarConfig = useMemo(() => ({
    data: projectChartData,
    xField: "资产",
    yField: "name",
    color: CHART_COLORS,
    tooltip: { formatter: (d: { name: string; 资产: number; fullName?: string }) => [`${d.fullName ?? d.name}`, `资产: ${d.资产}`] },
  }), [projectChartData]);

  const taskBarConfig = useMemo(() => ({
    data: taskChartData,
    xField: "资产",
    yField: "name",
    color: CHART_COLORS,
    tooltip: { formatter: (d: { fullName?: string; name: string; 资产: number }) => [`${d.fullName ?? d.name}`, `资产: ${d.资产}`] },
  }), [taskChartData]);

  const dailyNewTrend = useMemo(() => {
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
  }, [overview?.this_week_new_assets]);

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
        formatter: (d: { date: string; value: number }) => [`${d.date}`, `新增: ${d.value}`],
      },
    }),
    [dailyNewTrend]
  );

  const realtimeSummaryData = useMemo(
    () => [
      { type: "今日新增", value: overview?.today_new_assets?.length ?? 0 },
      { type: "今日变更", value: overview?.updated_today_assets?.length ?? 0 },
      { type: "昨日新增", value: overview?.yesterday_new_assets?.length ?? 0 },
      { type: "陈旧资产", value: overview?.stale_assets?.length ?? 0 },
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
      { type: "近7天新增", value: overview?.this_week_new_assets?.length ?? 0 },
      { type: "近7天变更", value: overview?.this_week_updated_assets?.length ?? 0 },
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
      tips.push({ type: "error", text: "当前没有在线扫描器，请先检查扫描节点状态。" });
    } else {
      tips.push({ type: "success", text: `当前有 ${onlineAgentCount} 个扫描器在线，可直接下发任务。` });
    }
    tips.push({
      type: "info",
      text: `今日新增资产 ${overview?.today_new_assets?.length ?? 0} 条，建议先查看高风险资产详情。`,
    });
    if ((overview?.updated_today_assets?.length ?? 0) > 0) {
      tips.push({
        type: "warning",
        text: `今日有 ${overview?.updated_today_assets?.length ?? 0} 条资产发生变更，建议优先复核。`,
      });
    }
    return tips.slice(0, 3);
  }, [onlineAgentCount, overview]);

  return (
    <div
      style={{
        display: "flex",
        flexDirection: stackLayout ? "column" : "row",
        gap: 16,
        width: "100%",
        minWidth: 0,
        alignItems: "flex-start",
      }}
    >
      {/* 左侧：实用工作台 */}
      <div
        style={{
          flex: 1,
          minWidth: 0,
          width: "100%",
          display: "flex",
          flexDirection: "column",
          gap: 16,
        }}
      >
        <Card size="small">
          <Space direction="vertical" size={12} style={{ width: "100%" }}>
            <Row align="middle" justify="space-between" gutter={[12, 12]}>
              <Col>
                <Space size={8}>
                  <ClockCircleOutlined />
                  <Text strong style={{ fontVariantNumeric: "tabular-nums" }}>
                    北京时间 {beijingTime}
                  </Text>
                </Space>
              </Col>
              <Col>
                <Button
                  size="small"
                  icon={<ReloadOutlined />}
                  onClick={() => {
                    refetchOverview();
                    refetchAgents();
                    refetchBalances();
                  }}
                  loading={overviewLoading || agentsLoading || loading}
                >
                  刷新
                </Button>
              </Col>
            </Row>
            <Spin spinning={overviewLoading || agentsLoading}>
              <Row gutter={[16, 16]} style={{ marginTop: 8 }}>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title="项目数量" value={overview?.total_projects ?? 0} prefix={<ProjectOutlined />} valueStyle={{ color: "#1677ff" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title="任务数量" value={overview?.total_tasks ?? 0} prefix={<DashboardOutlined />} valueStyle={{ color: "#52c41a" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title="资产数量" value={overview?.total_assets ?? 0} prefix={<DatabaseOutlined />} valueStyle={{ color: "#722ed1" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title="扫描器在线" value={onlineAgentCount} prefix={<ClusterOutlined />} valueStyle={{ color: onlineAgentCount > 0 ? "#13c2c2" : "#ff4d4f" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title="指纹数量" value={overview?.total_fingerprints ?? 0} prefix={<SafetyOutlined />} valueStyle={{ color: "#fa8c16" }} />
                </Col>
                <Col xs={24} sm={12} md={8} xl={8} xxl={4}>
                  <Statistic title="红队命令" value={overview?.total_redteam_commands ?? 0} prefix={<CodeOutlined />} valueStyle={{ color: "#eb2f96" }} />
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
          title="资产搜索"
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
                placeholder={'输入 DSL，例如 ip="10.0.0.1"、domain="example.com"、ip.port IN (80,443)'}
                enterButton="搜索资产"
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
          title="快捷入口"
        >
          <Space wrap>
            <Link to="/projects"><Button icon={<ProjectOutlined />}>项目管理</Button></Link>
            <Link to="/scan-tasks"><Button icon={<DashboardOutlined />}>扫描任务</Button></Link>
            <Link to="/assets"><Button icon={<DatabaseOutlined />}>资产列表</Button></Link>
            <Link to="/nodes"><Button icon={<ClusterOutlined />}>分布式节点</Button></Link>
          </Space>
        </Card>

        <Row gutter={[16, 16]}>
          <Col xs={24} sm={12} lg={8} xl={12} xxl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={<Space><FundOutlined /><span>项目资产分布</span></Space>} style={{ height: "100%", borderTop: "2px solid #1677ff" }}>
              {projectChartData.length === 0 ? (
                <div style={{ height: 210, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <Empty description="暂无项目数据" />
                </div>
              ) : (
                <div style={{ height: 210 }}>
                  <Bar {...projectBarConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={8} xl={12} xxl={8} style={{ minWidth: 0 }}>
            <Card size="small" title={<Space><ThunderboltOutlined /><span>任务资产Top</span></Space>} style={{ height: "100%", borderTop: "2px solid #52c41a" }}>
              {taskChartData.length === 0 ? (
                <div style={{ height: 210, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <Empty description="暂无任务数据" />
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
              title={<Space><ThunderboltOutlined /><span>实时资产动态</span></Space>}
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
                        <Text ellipsis style={{ flex: 1, minWidth: 0 }}>{formatAssetDisplay(item)}</Text>
                        <Tag color="green" style={{ flexShrink: 0, marginInlineEnd: 0 }}>新增</Tag>
                      </Link>
                    </List.Item>
                  )}
                  locale={{ emptyText: "暂无实时变更" }}
                />
              </div>
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={12} xl={12} xxl={12} style={{ minWidth: 0 }}>
            <Card size="small" title={<Space><FundOutlined /><span>每日新增趋势</span></Space>} style={{ height: "100%", borderTop: "2px solid #722ed1" }}>
              {dailyNewTrend.length === 0 ? (
                <div style={{ height: 210, display: "flex", alignItems: "center", justifyContent: "center" }}>
                  <Empty description="暂无趋势数据" />
                </div>
              ) : (
                <div style={{ height: 210 }}>
                  <Line {...dailyTrendConfig} />
                </div>
              )}
            </Card>
          </Col>
          <Col xs={24} sm={12} lg={12} xl={12} xxl={12} style={{ minWidth: 0 }}>
            <Card size="small" title="近7天新增/变更占比" style={{ height: "100%", borderTop: "2px solid #13c2c2" }}>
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
              title={<Space><DollarOutlined /><span>API余额</span></Space>}
              style={{ height: "100%", borderTop: "2px solid #faad14" }}
              styles={{ body: { padding: 12 } }}
            >
              <Spin spinning={loading}>
                <Space direction="vertical" size={8} style={{ width: "100%" }}>
                  {balances.slice(0, 4).map((b) => (
                    <div key={b.platform} style={{ border: "1px solid #f0f0f0", borderRadius: 8, padding: "8px 10px" }}>
                      <Statistic
                        title={b.platform}
                        value={b.total_tokens != null ? formatTokens(b.total_tokens) : (b.balance ?? (b.error ? "-" : 0))}
                        suffix={b.total_tokens != null ? "tokens" : (b.error ? "" : b.unit)}
                        valueStyle={{ fontSize: 16, color: b.error ? "#ff4d4f" : b.total_tokens != null ? "#722ed1" : "#1677ff" }}
                      />
                      {b.total_tokens != null ? <Text type="secondary" style={{ fontSize: 11 }}>输入 {formatTokens(b.prompt_tokens)} / 输出 {formatTokens(b.completion_tokens)}</Text> : null}
                      {b.error ? <Text type="danger" style={{ fontSize: 11 }}>{b.error}</Text> : null}
                    </div>
                  ))}
                  {balances.length === 0 && !loading ? <Empty description="暂无余额" image={Empty.PRESENTED_IMAGE_SIMPLE} /> : null}
                </Space>
              </Spin>
            </Card>
          </Col>
          <Col xs={24} lg={16} xl={14} xxl={16} style={{ minWidth: 0 }}>
            <Card
              size="small"
              title={
                <Space wrap>
                  <ClusterOutlined />
                  <span>扫描器通联</span>
                  <Badge status="success" text={`${onlineAgentCount} 在线`} />
                </Space>
              }
              extra={<Button type="text" size="small" icon={<ReloadOutlined />} onClick={() => refetchAgents()} loading={agentsLoading} />}
              style={{ height: "100%" }}
            >
              <Spin spinning={agentsLoading}>
                {distNodes.length === 0 ? (
                  <Empty description="暂无扫描器" image={Empty.PRESENTED_IMAGE_SIMPLE} />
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
                            extra={<Tag color={online ? "green" : "red"}>{online ? "在线" : "离线"}</Tag>}
                            styles={{ body: { padding: 10 } }}
                          >
                            <Space direction="vertical" size={4} style={{ width: "100%" }}>
                              <Text type="secondary" style={{ fontSize: 12 }}>
                                心跳: {a.last_heartbeat ? new Date(a.last_heartbeat).toLocaleString() : "-"}
                              </Text>
                              <Text type="secondary" style={{ fontSize: 12 }}>
                                IP: {a.ip || "未知"}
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

      {/* 右侧：纯 AI 对话面板 */}
      <div
        style={{
          width: stackLayout ? "100%" : aiPanelWidth,
          flex: stackLayout ? "0 0 auto" : `0 0 ${aiPanelWidth}px`,
          minWidth: 0,
          height: stackLayout ? "clamp(460px, 65vh, 640px)" : "calc(100vh - 112px)",
          position: stackLayout ? "static" : "sticky",
          top: 0,
          display: "flex",
          overflow: "hidden",
          borderRadius: 18,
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
