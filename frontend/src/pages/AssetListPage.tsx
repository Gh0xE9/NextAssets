import { useEffect, useState, useCallback, useMemo } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  Alert,
  Card,
  Button,
  Space,
  Tag,
  Typography,
  Row,
  Col,
  Empty,
  Grid,
  message,
  Spin,
  Badge,
  Modal,
  Drawer,
  Input,
  Progress,
  Switch,
  Skeleton,
  Divider,
  Table,
  Select,
} from "antd";
import ReactECharts from 'echarts-for-react';
import {
  LinkOutlined,
  PictureOutlined,
  CameraOutlined,
  ReloadOutlined,
  EditOutlined,
  GlobalOutlined,
  ApartmentOutlined,
  SafetyOutlined,
  ThunderboltOutlined,
  FolderOpenOutlined,
  AppstoreOutlined,
  SearchOutlined,
  RobotOutlined,
  ArrowLeftOutlined,
} from "@ant-design/icons";
import { api, reportError } from "../api";
import type { Project, Task, Asset, AssetsResponse, AssetOverviewResponse } from "../api/types";
import { useProjectTaskGraphQuery, useProjectTasksQuery, useProjectsQuery, useTasksQuery } from "../hooks/useAppQueries";
import { useCurrentProject, setCurrentProjectId } from "../utils/currentProject";
import { useViewMode, ViewModeSegmented } from "../hooks/useViewMode";

const { Text } = Typography;
const { TextArea } = Input;

const TASK_COLOR_PALETTE = [
  "#1677ff",
  "#13c2c2",
  "#722ed1",
  "#2f54eb",
  "#08979c",
  "#1d39c4",
  "#531dab",
  "#0050b3",
];

const stableColorForTask = (taskIdText: string) => {
  let hash = 0;
  for (let i = 0; i < taskIdText.length; i += 1) {
    hash = (hash * 31 + taskIdText.charCodeAt(i)) >>> 0;
  }
  return TASK_COLOR_PALETTE[hash % TASK_COLOR_PALETTE.length];
};

const PAGE_SIZE = 100;
const TASK_TYPE_MAP: Record<string, { label: string; color: string }> = {
  asset_collection: { label: "资产采集", color: "blue" },
  web_monitor: { label: "Web渗透", color: "green" },
};

// ---------- 统计条（单行紧凑） ----------
function StatsBar({ stats }: { stats: Record<string, number> }) {
  const items: { key: string; title: string }[] = [
    { key: "total", title: "总资产" },
    { key: "url_assets", title: "URL" },
    { key: "ip_assets", title: "IP" },
    { key: "sensitive_info", title: "敏感" },
    { key: "api_endpoints", title: "API" },
    { key: "directory_scans", title: "目录" },
    { key: "fingerprints", title: "指纹" },
  ];
  const icons: Record<string, JSX.Element | undefined> = {
    total: <SafetyOutlined style={{ color: "#1890ff" }} />,
    url_assets: <GlobalOutlined style={{ color: "#52c41a" }} />,
    ip_assets: <ApartmentOutlined style={{ color: "#faad14" }} />,
    sensitive_info: <ThunderboltOutlined style={{ color: "#fa8c16" }} />,
  };
  return (
    <div style={{ display: "flex", flexWrap: "wrap", gap: 24, marginBottom: 20, padding: "16px 20px", background: "#fff", borderRadius: 8, border: "1px solid #f0f0f0" }}>
      {items.map(({ key, title }) => (
        <Space key={key} size={8}>
          {icons[key]}
          <Text type="secondary">{title}</Text>
          <Text strong>{stats[key] ?? 0}</Text>
        </Space>
      ))}
    </div>
  );
}

function VulnerabilityOverviewCards({ stats }: { stats: { total: number; critical: number; high: number; medium: number; low: number } }) {
  const items = [
    { key: "total", title: "发现漏洞总数", value: stats.total, colors: ["#3b82f6", "#2563eb"] },
    { key: "critical", title: "严重漏洞", value: stats.critical, colors: ["#ff4d4f", "#ff7875"] },
    { key: "high", title: "高危漏洞", value: stats.high, colors: ["#ff7a45", "#fa8c16"] },
    { key: "medium", title: "中危漏洞", value: stats.medium, colors: ["#faad14", "#fadb14"] },
    { key: "low", title: "低危漏洞", value: stats.low, colors: ["#36cfc9", "#13c2c2"] },
  ];

  return (
    <div style={{ display: "flex", flexWrap: "wrap", gap: 16, marginBottom: 16, width: "100%" }}>
      {items.map((item) => (
        <div key={item.key} style={{ flex: "1 1 160px", minWidth: 150 }}>
          <div
            style={{
              minHeight: 92,
              borderRadius: 12,
              padding: "14px 18px",
              color: "#fff",
              background: `linear-gradient(135deg, ${item.colors[0]} 0%, ${item.colors[1]} 100%)`,
              display: "flex",
              alignItems: "center",
              justifyContent: "space-between",
              overflow: "hidden",
            }}
          >
            <div>
              <div style={{ fontSize: 13, opacity: 0.95, marginBottom: 8 }}>{item.title}</div>
              <div style={{ fontSize: 34, lineHeight: 1, fontWeight: 700 }}>{item.value}</div>
            </div>
            <SafetyOutlined style={{ fontSize: 34, opacity: 0.9 }} />
          </div>
        </div>
      ))}
    </div>
  );
}

const getGraphOption = (graphData: any) => {
  if (!graphData || !graphData.nodes) return {};

  const nodesCount = graphData.nodes.length;
  // 阈值判断：超过 200 个节点开启“大促”优化模式
  const isLarge = nodesCount > 200;

  // 1. 处理节点
  const processedNodes = graphData.nodes.map((node: any) => ({
    name: String(node.id),
    customLabel: node.label,
    type: node.type,
    task_id: node.task_id,
    asset_id: node.asset_id,
    // 形状区分：任务圆、资产/站点圆角矩形
    symbol: node.type === 'task' ? 'circle' : 'roundRect',
    // 动态尺寸：大规模模式下大幅缩小节点
    symbolSize: node.type === 'task' ? (isLarge ? 30 : 48) : (isLarge ? 12 : 26),
    itemStyle: {
      color: node.color || (node.type === 'ip' ? '#8c8c8c' : '#999'),
      borderColor: '#fff',
      borderWidth: isLarge ? 0.5 : 1.5,
      shadowBlur: isLarge ? 0 : 10,
      shadowColor: 'rgba(0,0,0,0.1)'
    },
    label: {
      // 关键优化：节点多时隐藏文字，仅在鼠标悬停时通过 tooltip 显示
      show: !isLarge, 
      position: 'bottom',
      distance: 8,
      formatter: (params: any) => {
        const text = params.data.customLabel || params.name;
        return text.length > 20 ? text.substring(0, 18) + '...' : text;
      },
      fontSize: 11,
      color: '#4b5563',
      textBorderColor: '#fff',
      textBorderWidth: 2
    }
  }));

  // 2. 处理连线
  const processedLinks = graphData.edges.map((edge: any) => ({
    source: String(edge.source),
    target: String(edge.target),
    customLabel: edge.label,
    label: {
      // 节点多时隐藏连线文字，保持画面整洁
      show: !isLarge,
      formatter: edge.label || '探测发现',
      fontSize: 10,
      color: '#9ca3af',
      backgroundColor: 'rgba(255, 255, 255, 0.8)',
      padding: [2, 4],
      borderRadius: 4
    },
    // 节点多时取消箭头，减少渲染压力
    symbol: isLarge ? ['none', 'none'] : ['none', 'arrow'],
    symbolSize: [4, 8],
    lineStyle: {
      color: 'source', 
      // 节点多时使用直线 (0)，计算速度远快于曲线 (0.15)
      curveness: isLarge ? 0 : 0.15, 
      width: isLarge ? 1 : 1.5,
      opacity: isLarge ? 0.2 : 0.5
    }
  }));

  return {
    toolbox: {
      show: true,
      left: 'right',
      top: 'top',
      feature: {
        // 数据视图
        dataView: { readOnly: true },
        // 刷新
        restore: {},
        // 保存图片
        saveAsImage: { title: '保存图片' },
        // 这一行在某些环境下可以触发全屏（依赖浏览器支持）
        // 如果想实现真正全屏，建议使用下方的 HTML 按钮方式
      }
    },
    progressive: 1000,
    tooltip: {
      trigger: 'item',
      backgroundColor: 'rgba(255, 255, 255, 0.9)',
      formatter: (params: any) => {
        if (params.dataType === 'node') {
          return `<div style="padding:4px">类型: <b>${params.data.type}</b><br/>名称: ${params.data.customLabel}</div>`;
        }
        return `关系: <b>${params.data.customLabel || '解析/探测'}</b>`;
      }
    },
    series: [
      {
        type: 'graph',
        layout: 'force',
        // 开启大规模模式优化
        large: true,
        largeThreshold: 400,
        
        data: processedNodes,
        links: processedLinks,
        
        roam: true,           // 开启缩放平移
        draggable: !isLarge,  // 节点极多时建议禁用拖拽以提升性能
        
        force: {
          // 动态调整斥力：节点越多，斥力越小，让布局更紧凑
          repulsion: isLarge ? 120 : 1000, 
          gravity: 0.2,                   
          edgeLength: isLarge ? 60 : 150, 
          // 节点极多时直接静态显示，不进行布局动画
          layoutAnimation: false
        },
        
        emphasis: {
          // 开启邻居高亮：这是大规模图中定位关联路径的核心功能
          focus: 'adjacency',
          lineStyle: { width: 3, opacity: 1 },
          label: { show: true } // 悬停时强制显示当前节点的文字
        }
      }
    ]
  };
};
// ---------- 资产卡片 ----------
function AssetCard({
  asset,
  onEditNote,
  onScreenshot,
  onScreenshotClick,
  onStopScan,
  onOpenAI,
}: {
  asset: Asset;
  onEditNote: (id: number, note: string) => void;
  onScreenshot: (id: number) => void;
  onScreenshotClick: (url: string) => void;
  onStopScan: (id: number) => void;
  onOpenAI: (asset: Asset) => void;
}) {
  const hasScreenshot = !!asset.screenshot_path;
  const isCDN = !!asset.tags?.server && String(asset.tags.server).toLowerCase().includes("cloudflare");
  const displayName = asset.title || asset.domain || asset.ip || asset.unique_key || "未命名";
  const statusColor =
    typeof asset.tags?.status_code === "number"
      ? asset.tags.status_code >= 200 && asset.tags.status_code < 300
        ? "green"
        : asset.tags.status_code >= 300 && asset.tags.status_code < 400
          ? "orange"
          : "red"
      : undefined;
  // 显式断言为 string，或者通过逻辑判断其存在性
  const hasUrlTag = typeof asset.tags?.url === 'string' && asset.tags.url !== '';
  const canTakeScreenshot = asset.protocol === "http" || asset.protocol === "https" || hasUrlTag;

  // 如果没有截图，且满足协议或标签条件，则显示按钮
  const showScreenshotButton = !hasScreenshot && canTakeScreenshot;
  return (
    <Col xs={24} sm={12} md={12} lg={12} xl={8} xxl={6} key={asset.id}>
      <Card
        size="small"
        style={{ borderRadius: 12, overflow: "hidden", height: "100%" }}
        styles={{ body: { padding: 16 } }}
        title={
          <Link to={`/assets/${asset.id}`} target="_blank" rel="noopener noreferrer" style={{ display: "flex", alignItems: "center", gap: 6, minWidth: 0 }}>
            <LinkOutlined style={{ flexShrink: 0 }} />
            <Text ellipsis style={{ flex: 1, minWidth: 0 }}>{displayName}</Text>
          </Link>
        }
        extra={
          <Space size={4}>
            <Button type="text" size="small" icon={<EditOutlined />} onClick={() => onEditNote(asset.id, asset.note || "")} />
            <Button type="text" size="small" icon={<RobotOutlined />} onClick={() => onOpenAI(asset)} />
            {hasScreenshot && <Tag color="green" icon={<PictureOutlined />}>截图</Tag>}
            {isCDN && <Tag color="orange">CDN</Tag>}
          </Space>
        }
      >
        {hasScreenshot && (
          <div
            style={{ marginBottom: 12, borderRadius: 8, overflow: "hidden", border: "1px solid #f0f0f0", cursor: "pointer" }}
            onClick={() => onScreenshotClick(`/api/assets/${asset.id}/screenshot?t=${Date.now()}`)}
          >
            <img
              src={`/api/assets/${asset.id}/screenshot?t=${Date.now()}`}
              alt=""
              style={{ width: "100%", maxHeight: 160, objectFit: "contain", display: "block" }}
              onError={(e) => { (e.target as HTMLImageElement).style.display = "none"; }}
            />
          </div>
        )}
        {showScreenshotButton && (
          <Button 
            type="dashed" 
            size="small" 
            icon={<CameraOutlined />} 
            onClick={() => onScreenshot(asset.id)} 
            style={{ width: "100%", marginBottom: 12 }}
          >
            生成截图
          </Button>
        )}
        <div style={{ fontSize: 12, color: "#666", marginBottom: 8 }}>
          {asset.tags?.url ? (
            <a href={String(asset.tags.url)} target="_blank" rel="noopener noreferrer" style={{ wordBreak: "break-all" }}>{String(asset.tags.url)}</a>
          ) : (
            <span>{asset.domain || "—"} {asset.ip && ` ${asset.ip}${asset.port != null ? `:${asset.port}` : ""}`}</span>
          )}
        </div>
        <Space size={4} wrap style={{ marginBottom: 8 }}>
          {asset.port != null && <Tag>{asset.port}</Tag>}
          {asset.protocol && <Tag>{asset.protocol}</Tag>}
          {typeof asset.tags?.status_code === "number" && <Tag color={statusColor}>{asset.tags.status_code}</Tag>}
          {(asset.api_endpoint_count ?? 0) > 0 && <Badge count={asset.api_endpoint_count} showZero={false}><Tag color="blue">API</Tag></Badge>}
          {(asset.sensitive_info_count ?? 0) > 0 && <Badge count={asset.sensitive_info_count} showZero={false}><Tag color="red">敏感</Tag></Badge>}
          {(asset.directory_scan_count ?? 0) > 0 && <Badge count={asset.directory_scan_count} showZero={false}><Tag color="purple">目录</Tag></Badge>}
          {(asset.fingerprint_count ?? 0) > 0 && <Badge count={asset.fingerprint_count} showZero={false}><Tag color="geekblue">指纹</Tag></Badge>}
          {asset.enable_directory_scan && <Tag color="green" icon={<FolderOpenOutlined />}>目录扫描</Tag>}
        </Space>
        {/* 扫描进度条：优先使用 last_scan_status；若没有但已有扫描结果数据，则认为已完成 */}
        <div style={{ marginTop: 4 }}>
          {(() => {
            const hasResult =
              (asset.api_endpoint_count ?? 0) > 0 ||
              (asset.sensitive_info_count ?? 0) > 0 ||
              (asset.directory_scan_count ?? 0) > 0 ||
              (asset.fingerprint_count ?? 0) > 0;
            const status = asset.last_scan_status;

            // 已有明确状态
            if (status) {
              if (status === "running" || status === "scanning" || status === "queued") {
                return (
                  <>
                    <Progress
                      percent={30}
                      size="small"
                      status="active"
                      showInfo={false}
                    />
                    <div style={{ marginTop: 2, display: "flex", justifyContent: "space-between" }}>
                      <Text type="secondary" style={{ fontSize: 11 }}>
                        扫描中
                      </Text>
                      <Button
                        size="small"
                        type="link"
                        danger
                        onClick={() => onStopScan(asset.id)}
                      >
                        停止扫描
                      </Button>
                    </div>
                  </>
                );
              }
              const isSuccess = status === "success";
              return (
                <>
                  <Progress
                    percent={100}
                    size="small"
                    status={isSuccess ? "success" : "exception"}
                    showInfo={false}
                  />
                  <div style={{ marginTop: 2, display: "flex", justifyContent: "space-between" }}>
                    <Text type={isSuccess ? "success" : "danger"} style={{ fontSize: 11 }}>
                      {isSuccess ? "扫描完成" : "扫描失败/不可达"}
                    </Text>
                    <Button size="small" type="link" onClick={() => onStopScan(asset.id)}>
                      重新扫描
                    </Button>
                  </div>
                </>
              );
            }

            // 没有状态但已经有扫描结果，视为成功完成（兼容当前扫描器未写入 last_scan_status 的情况）
            if (hasResult) {
              return (
                <>
                  <Progress percent={100} size="small" status="success" showInfo={false} />
                  <div style={{ marginTop: 2, display: "flex", justifyContent: "space-between" }}>
                    <Text type="success" style={{ fontSize: 11 }}>
                      扫描完成
                    </Text>
                    <Button size="small" type="link" onClick={() => onStopScan(asset.id)}>
                      重新扫描
                    </Button>
                  </div>
                </>
              );
            }

            // 默认：视为正在扫描/排队
            return (
              <>
                <Progress percent={0} size="small" status="active" showInfo={false} />
                <div style={{ marginTop: 2, display: "flex", justifyContent: "space-between" }}>
                  <Text type="secondary" style={{ fontSize: 11 }}>
                    等待扫描 / 扫描中
                  </Text>
                  <Button
                    size="small"
                    type="link"
                    danger
                    onClick={() => onStopScan(asset.id)}
                  >
                    停止扫描
                  </Button>
                </div>
              </>
            );
          })()}
        </div>
        {asset.note && <Text type="secondary" style={{ fontSize: 11 }} ellipsis={{ tooltip: asset.note }}>备注: {asset.note.slice(0, 24)}…</Text>}
      </Card>
    </Col>
  );
}

function SearchFacetPanel({ assets, total, query, onQuickQuery }: { assets: Asset[]; total: number; query: string; onQuickQuery: (value: string) => void }) {
  const countryMap = new Map<string, number>();
  const portMap = new Map<string, number>();
  const protocolMap = new Map<string, number>();
  const serverMap = new Map<string, number>();

  assets.forEach((asset) => {
    const country = getAssetCountry(asset) || "未知地区";
    countryMap.set(country, (countryMap.get(country) || 0) + 1);

    const port = asset.port != null ? String(asset.port) : "未知端口";
    portMap.set(port, (portMap.get(port) || 0) + 1);

    const protocol = asset.protocol || "unknown";
    protocolMap.set(protocol, (protocolMap.get(protocol) || 0) + 1);

    const server = getAssetServer(asset) || "未知服务";
    serverMap.set(server, (serverMap.get(server) || 0) + 1);
  });

  const topEntries = (map: Map<string, number>, limit = 6) =>
    [...map.entries()].sort((a, b) => b[1] - a[1]).slice(0, limit);

  const renderList = (title: string, items: Array<[string, number]>, buildQuery?: (value: string) => string) => (
    <Card size="small" title={title} style={{ borderRadius: 12 }} styles={{ body: { padding: 12 } }}>
      <Space direction="vertical" size={8} style={{ width: "100%" }}>
        {items.length === 0 ? (
          <Text type="secondary" style={{ fontSize: 12 }}>暂无数据</Text>
        ) : (
          items.map(([label, count]) => {
            const clickable = buildQuery && label && !label.startsWith("未知");
            return (
              <div key={`${title}_${label}`} style={{ display: "flex", justifyContent: "space-between", gap: 8 }}>
                <Text
                  style={{ cursor: clickable ? "pointer" : "default", color: clickable ? "#1677ff" : undefined }}
                  ellipsis
                  onClick={() => clickable && onQuickQuery(buildQuery(label))}
                >
                  {label}
                </Text>
                <Tag style={{ marginInlineEnd: 0 }}>{count}</Tag>
              </div>
            );
          })
        )}
      </Space>
    </Card>
  );

  return (
    <Space direction="vertical" size={12} style={{ width: "100%" }}>
      <Card size="small" style={{ borderRadius: 12, border: "1px solid #dbeafe", background: "linear-gradient(180deg, #f8fbff 0%, #ffffff 100%)" }} styles={{ body: { padding: 14 } }}>
        <Space direction="vertical" size={8} style={{ width: "100%" }}>
          <Text strong>搜索概览</Text>
          <Text type="secondary" style={{ fontSize: 12 }}>查询语句</Text>
          <Text code style={{ whiteSpace: "pre-wrap" }}>{query}</Text>
          <Space wrap>
            <Tag color="blue">结果 {total}</Tag>
            <Tag color="cyan">国家 {countryMap.size}</Tag>
            <Tag color="purple">端口 {portMap.size}</Tag>
            <Tag color="green">协议 {protocolMap.size}</Tag>
          </Space>
        </Space>
      </Card>
      {renderList("地区分布", topEntries(countryMap), (value) => `country=\"${value}\"`)}
      {renderList("端口排名", topEntries(portMap), (value) => `port=\"${value}\"`)}
      {renderList("协议排名", topEntries(protocolMap), (value) => `protocol=\"${value}\"`)}
      {renderList("服务识别", topEntries(serverMap), (value) => `server=\"${value}\"`)}
    </Space>
  );
}

function SearchResultCard({
  asset,
  onEditNote,
  onScreenshot,
  onScreenshotClick,
  onStopScan,
  onOpenAI,
}: {
  asset: Asset;
  onEditNote: (id: number, note: string) => void;
  onScreenshot: (id: number) => void;
  onScreenshotClick: (url: string) => void;
  onStopScan: (id: number) => void;
  onOpenAI: (asset: Asset) => void;
}) {
  const statusCode = getAssetStatusCode(asset);
  const statusColor =
    typeof statusCode === "number"
      ? statusCode >= 200 && statusCode < 300
        ? "green"
        : statusCode >= 300 && statusCode < 400
        ? "orange"
        : "red"
      : "default";
  const url = getAssetUrl(asset);
  const server = getAssetServer(asset);
  const country = getAssetCountry(asset);
  const city = getAssetCity(asset);
  const isp = getAssetIsp(asset);
  const componentText = getAssetComponentText(asset);
  const screenshotUrl = `/api/assets/${asset.id}/screenshot?t=${Date.now()}`;

  return (
    <Card
      size="small"
      style={{ borderRadius: 16, border: "1px solid #e5eef9" }}
      styles={{ body: { padding: 18 } }}
    >
      <Row gutter={[20, 16]} align="top">
        <Col xs={24} xl={14}>
          <Space direction="vertical" size={10} style={{ width: "100%" }}>
            <Space wrap size={[8, 8]}>
              <Link to={`/assets/${asset.id}`} target="_blank" rel="noopener noreferrer" style={{ fontSize: 18, fontWeight: 600 }}>
                {nameOf(asset)}
              </Link>
              {statusCode ? <Tag color={statusColor}>{statusCode}</Tag> : null}
              {asset.protocol ? <Tag color="blue">{asset.protocol}</Tag> : null}
              {asset.port != null ? <Tag>{asset.port}</Tag> : null}
              {server ? <Tag color="cyan">{server}</Tag> : null}
            </Space>

            <Space wrap size={[8, 8]}>
              <Text copyable={{ text: url }} style={{ color: "#1677ff" }}>{url}</Text>
            </Space>

            <Space wrap size={[8, 8]}>
              {asset.ip ? <Text type="secondary">IP：{asset.ip}</Text> : null}
              {country || city ? <Text type="secondary">位置：{[country, city].filter(Boolean).join(" / ")}</Text> : null}
              {isp ? <Text type="secondary">网络：{isp}</Text> : null}
            </Space>

            {asset.title ? <Text>标题：{asset.title}</Text> : null}
            {componentText ? <Text type="secondary">组件：{componentText}</Text> : null}

            <Space wrap size={[8, 8]}>
              {(asset.api_endpoint_count ?? 0) > 0 && <Tag color="blue">API {(asset.api_endpoint_count ?? 0)}</Tag>}
              {(asset.sensitive_info_count ?? 0) > 0 && <Tag color="red">敏感 {(asset.sensitive_info_count ?? 0)}</Tag>}
              {(asset.directory_scan_count ?? 0) > 0 && <Tag color="purple">目录 {(asset.directory_scan_count ?? 0)}</Tag>}
              {(asset.fingerprint_count ?? 0) > 0 && <Tag color="geekblue">指纹 {(asset.fingerprint_count ?? 0)}</Tag>}
              {asset.note ? <Tag color="gold">有备注</Tag> : null}
            </Space>

            <Space wrap>
              <Button size="small" icon={<EditOutlined />} onClick={() => onEditNote(asset.id, asset.note || "")}>备注</Button>
              <Button size="small" icon={<RobotOutlined />} onClick={() => onOpenAI(asset)}>AI 分析</Button>
              <Button size="small" icon={<ReloadOutlined />} onClick={() => onStopScan(asset.id)}>重扫</Button>
              {asset.screenshot_path ? (
                <Button size="small" icon={<PictureOutlined />} onClick={() => onScreenshotClick(screenshotUrl)}>查看截图</Button>
              ) : (
                <Button size="small" icon={<CameraOutlined />} onClick={() => onScreenshot(asset.id)}>生成截图</Button>
              )}
            </Space>
          </Space>
        </Col>

        <Col xs={24} xl={10}>
          <Card
            size="small"
            title="基础信息"
            style={{ borderRadius: 12, background: "#fbfdff" }}
            styles={{ body: { padding: 14 } }}
          >
            <Space direction="vertical" size={8} style={{ width: "100%", fontSize: 12 }}>
              <div><Text type="secondary">Host：</Text><Text>{asset.domain || asset.ip || asset.unique_key}</Text></div>
              <div><Text type="secondary">Header：</Text><Text>{server || "—"}</Text></div>
              <div><Text type="secondary">状态：</Text><Text>{statusCode || "—"}</Text></div>
              <div><Text type="secondary">首次发现：</Text><Text>{asset.first_seen_at ? new Date(asset.first_seen_at).toLocaleString() : "—"}</Text></div>
              <div><Text type="secondary">最近扫描：</Text><Text>{asset.last_scanned_at ? new Date(asset.last_scanned_at).toLocaleString() : "—"}</Text></div>
              <div><Text type="secondary">扫描状态：</Text><Tag color={sc(asset.last_scan_status)}>{asset.last_scan_status || "pending"}</Tag></div>
            </Space>
          </Card>
        </Col>
      </Row>
    </Card>
  );
}

// ---------- 主页面 ----------
function AssetListPage() {
  const screens = Grid.useBreakpoint();
  const isCompact = !screens.lg;
  const { projectId, taskId } = useParams<{ projectId?: string; taskId?: string }>();
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const searchQuery = searchParams.get("q")?.trim() || "";
  const [projects, setProjects] = useState<Project[]>([]);
  const [projectTasks, setProjectTasks] = useState<Task[]>([]);
  const [taskAssets, setTaskAssets] = useState<Record<number, Asset[]>>({});
  const [taskAssetPage, setTaskAssetPage] = useState<Record<number, number>>({});
  const [taskAssetTotal, setTaskAssetTotal] = useState<Record<number, number>>({});
  const [searchAssets, setSearchAssets] = useState<Asset[]>([]);
  const [assetOverview, setAssetOverview] = useState<AssetOverviewResponse>({ vulnerability: { total: 0, critical: 0, high: 0, medium: 0, low: 0 } });
  const [assetViewMode, setAssetViewMode] = useViewMode("assets", "list");
  const [searchInput, setSearchInput] = useState(searchQuery);
  const [searchTotal, setSearchTotal] = useState(0);
  const [searchLoading, setSearchLoading] = useState(false);
  const [searchError, setSearchError] = useState("");
  const [loadingTasks, setLoadingTasks] = useState<Set<number>>(new Set());
  const [selectedProject, setSelectedProject] = useState<number | null>(null);
  const [currentProjectId, selectCurrentProject] = useCurrentProject();
  const [selectedTask, setSelectedTask] = useState<number | null>(null);
  const [screenshotModal, setScreenshotModal] = useState<{ visible: boolean; url: string }>({ visible: false, url: "" });
  const [noteModal, setNoteModal] = useState<{ visible: boolean; assetId: number | null; note: string }>({ visible: false, assetId: null, note: "" });
  const [progressModal, setProgressModal] = useState<{ visible: boolean; progressId: string | null }>({ visible: false, progressId: null });
  const [progressData, setProgressData] = useState<{ current: number; total: number; status: string; message?: string } | null>(null);
  const [autoRefresh, setAutoRefresh] = useState(false);
  const [projectKeyword, setProjectKeyword] = useState("");
  const [taskCounts, setTaskCounts] = useState<Record<number, number>>({});
  const [totalTasks, setTotalTasks] = useState(0);
  const [graphData, setGraphData] = useState<{ nodes: any[]; edges: any[] }>({ nodes: [], edges: [] });
  const [graphLoading, setGraphLoading] = useState(false);
  const [assetAIPanelOpen, setAssetAIPanelOpen] = useState(false);
  const [assetAIAsset, setAssetAIAsset] = useState<Asset | null>(null);
  const [assetAIMessages, setAssetAIMessages] = useState<Array<{ role: "user" | "assistant"; content: string }>>([]);
  const [assetAIInput, setAssetAIInput] = useState("");
  const [assetAILoading, setAssetAILoading] = useState(false);
  const projectsQuery = useProjectsQuery();
  const allTasksQuery = useTasksQuery();
  const projectTasksQuery = useProjectTasksQuery(selectedProject ?? undefined);
  const taskGraphQuery = useProjectTaskGraphQuery(selectedProject ?? undefined);
  const selectedProjectObj = projects.find((p) => p.id === selectedProject);
  const selectedTaskObj = projectTasks.find((t) => t.id === selectedTask);
  const isSearchMode = !!searchQuery;
  const currentAssets = isSearchMode ? searchAssets : selectedTask ? taskAssets[selectedTask] ?? [] : [];
  const currentAssetTotal = isSearchMode ? searchTotal : selectedTask ? taskAssetTotal[selectedTask] ?? currentAssets.length : 0;
  const hasMoreAssets = !isSearchMode && selectedTask ? currentAssets.length < currentAssetTotal : false;
  const isLoading = isSearchMode ? searchLoading : selectedTask ? loadingTasks.has(selectedTask) : false;
  const showInitialLoading = isLoading && currentAssets.length === 0;
  const showSoftRefreshing = isLoading && currentAssets.length > 0;
  const searchExamples = useMemo(
    () => [
      'ip="10.0.0.1"',
      'domain="example.com"',
      'ip.port IN (80,443)',
      'protocol="https"',
    ],
    []
  );
  const projectsLoading = projectsQuery.isLoading && projects.length === 0;
  const filteredProjects = projects.filter((p) =>
    p.name.toLowerCase().includes(projectKeyword.trim().toLowerCase())
  );
  const [taskColorMap, setTaskColorMap] = useState<Record<string, string>>({});

  const buildAssetRulePreview = useCallback((asset: Asset) => {
    const api = asset.api_endpoint_count ?? 0;
    const sensitive = asset.sensitive_info_count ?? 0;
    const dir = asset.directory_scan_count ?? 0;
    const fp = asset.fingerprint_count ?? 0;
    let score = 0;
    score += Math.min(sensitive * 8, 40);
    score += api > 30 ? 12 : api > 10 ? 6 : 0;
    score += dir > 20 ? 10 : dir > 5 ? 4 : 0;
    score += fp > 15 ? 8 : fp > 5 ? 4 : 0;
    if (asset.last_scan_status === "failed") score += 10;
    const level = score >= 70 ? "高" : score >= 40 ? "中" : "低";
    return `规则初判：风险 ${level}（${score}/100），API ${api}、敏感 ${sensitive}、目录 ${dir}、指纹 ${fp}。`;
  }, []);

  const assetStats = useMemo(() => {
    let url_assets = 0, ip_assets = 0, sensitive_info = 0, api_endpoints = 0, directory_scans = 0, fingerprints = 0;
    currentAssets.forEach((a) => {
      if (a.domain || a.unique_key?.startsWith("http")) url_assets++;
      if (a.ip && !a.domain) ip_assets++;
      sensitive_info += a.sensitive_info_count ?? 0;
      api_endpoints += a.api_endpoint_count ?? 0;
      directory_scans += a.directory_scan_count ?? 0;
      fingerprints += a.fingerprint_count ?? 0;
    });
    return {
      total: currentAssetTotal || currentAssets.length,
      url_assets,
      ip_assets,
      sensitive_info,
      api_endpoints,
      directory_scans,
      fingerprints,
      js_endpoints: 0,
      vulnerabilities: assetOverview.vulnerability.total,
    };
  }, [currentAssetTotal, currentAssets, assetOverview]);

  const loadAssetOverview = useCallback(async () => {
    try {
      const params: Record<string, number> = {};
      if (selectedProject) params.project_id = selectedProject;
      if (selectedTask) params.task_id = selectedTask;
      const { data } = await api.get<AssetOverviewResponse>("/api/assets/overview", { params });
      setAssetOverview(data);
    } catch (err) {
      setAssetOverview({ vulnerability: { total: 0, critical: 0, high: 0, medium: 0, low: 0 } });
    }
  }, [selectedProject, selectedTask]);

  const loadSearchAssets = useCallback(async (query: string) => {
    setSearchLoading(true);
    setSearchError("");
    try {
      const { data } = await api.get<AssetsResponse>("/api/assets", {
        params: { q: query, page: 1, page_size: PAGE_SIZE },
      });
      setSearchAssets(data.assets || []);
      setSearchTotal(data.total ?? data.assets?.length ?? 0);
    } catch (e: any) {
      const msg = e?.response?.data?.error || e?.message || "资产搜索失败";
      setSearchError(msg);
      setSearchAssets([]);
      setSearchTotal(0);
      reportError(e, "资产搜索失败");
    } finally {
      setSearchLoading(false);
    }
  }, []);

  useEffect(() => {
    setSearchInput(searchQuery);
  }, [searchQuery]);

  useEffect(() => {
    if (!searchQuery) {
      setSearchAssets([]);
      setSearchTotal(0);
      setSearchError("");
      return;
    }
    loadSearchAssets(searchQuery);
  }, [searchQuery, loadSearchAssets]);

  useEffect(() => {
    if (searchQuery) {
      void loadAssetOverview();
      return;
    }
    if (!selectedProject && !selectedTask) {
      setAssetOverview({ vulnerability: { total: 0, critical: 0, high: 0, medium: 0, low: 0 } });
      return;
    }
    void loadAssetOverview();
  }, [searchQuery, selectedProject, selectedTask, loadAssetOverview]);

  // 查看单个资产的扫描进度（基于 /api/progress/asset_<id>）
  const handleViewAssetScanProgress = useCallback((assetId: number) => {
    const progressId = `asset_${assetId}`;
    setProgressModal({ visible: true, progressId });

    const interval = setInterval(async () => {
      try {
        const { data: prog } = await api.get<{ status: string; current?: number; total?: number; message?: string }>(
          `/api/progress/${progressId}`
        );
        setProgressData({
          current: prog.current ?? 0,
          total: prog.total ?? 0,
          status: prog.status,
          message: prog.message,
        });
        if (prog.status === "completed" || prog.status === "failed" || prog.status === "canceled" || prog.status === "not_found") {
          clearInterval(interval);
          setTimeout(() => { setProgressModal({ visible: false, progressId: null }); setProgressData(null); }, 1500);
        }
      } catch (err) {
        // ignore
      }
    }, 1000);
    setTimeout(() => clearInterval(interval), 600000);
  }, []);

  const loadTaskAssets = useCallback(async (tid: number, force = false) => {
    if (!force && (taskAssets[tid]?.length !== undefined || loadingTasks.has(tid))) return;
    setLoadingTasks((prev) => new Set(prev).add(tid));
    try {
      const { data } = await api.get<AssetsResponse>(`/api/tasks/${tid}/assets`, { params: { page: 1, page_size: PAGE_SIZE } });
      const firstPageAssets = data.assets || [];
      setTaskAssets((prev) => ({ ...prev, [tid]: firstPageAssets }));
      setTaskAssetPage((prev) => ({ ...prev, [tid]: 1 }));
      setTaskAssetTotal((prev) => ({ ...prev, [tid]: data.total ?? firstPageAssets.length }));
    } catch (err) {
      reportError(err, "加载资产失败");
    } finally {
      setLoadingTasks((prev) => { const n = new Set(prev); n.delete(tid); return n; });
    }
  }, [loadingTasks, taskAssets]);

  const loadMoreTaskAssets = useCallback(async (tid: number) => {
    if (loadingTasks.has(tid)) return;
    const nextPage = (taskAssetPage[tid] || 1) + 1;
    setLoadingTasks((prev) => new Set(prev).add(tid));
    try {
      const { data } = await api.get<AssetsResponse>(`/api/tasks/${tid}/assets`, { params: { page: nextPage, page_size: PAGE_SIZE } });
      const moreAssets = data.assets || [];
      setTaskAssets((prev) => ({ ...prev, [tid]: [...(prev[tid] || []), ...moreAssets] }));
      setTaskAssetPage((prev) => ({ ...prev, [tid]: nextPage }));
      setTaskAssetTotal((prev) => ({ ...prev, [tid]: data.total ?? prev[tid] ?? moreAssets.length }));
    } catch (err) {
      reportError(err, "加载更多资产失败");
    } finally {
      setLoadingTasks((prev) => { const n = new Set(prev); n.delete(tid); return n; });
    }
  }, [loadingTasks, taskAssetPage]);

  // 停止或重新扫描单个资产（根据是否已有扫描结果决定）
  const handleStopOrRescanAsset = useCallback(async (asset: Asset) => {
    try {
      if (asset.last_scan_status) {
        // 已经有扫描结果，视为“重新扫描”
        await api.post(`/api/assets/${asset.id}/rescan`);
        message.success("已触发重新扫描");
      } else {
        // 尚无扫描结果，视为“停止当前扫描”
        await api.post(`/api/assets/${asset.id}/scan/stop`);
        message.success("已请求停止该资产的扫描");
      }
      if (selectedTask) {
        await loadTaskAssets(selectedTask, true);
      }
    } catch (err) {
      reportError(err, "操作失败");
    }
  }, [selectedTask, loadTaskAssets]);

  useEffect(() => {
    setProjects((projectsQuery.data as Project[]) || []);
  }, [projectsQuery.data]);

  // 加载所有任务，用于项目概览中的任务数量统计
  useEffect(() => {
    const data = (allTasksQuery.data as Task[]) || [];
    const counts: Record<number, number> = {};
    let total = 0;
    data.forEach((t) => {
      if (t.project_id != null) {
        counts[t.project_id] = (counts[t.project_id] ?? 0) + 1;
        total += 1;
      }
    });
    setTaskCounts(counts);
    setTotalTasks(total);
  }, [allTasksQuery.data]);

  useEffect(() => {
    if (searchQuery) return;
    if (!projectId) return;
    const pid = parseInt(projectId, 10);
    setSelectedProject(pid);
    setSelectedTask(taskId ? parseInt(taskId, 10) : null);
  }, [projectId, taskId, searchQuery]);

  // 全局"当前项目"变化 → 同步页面选中(仅当未通过路由指定项目时)
  useEffect(() => {
    if (projectId || searchQuery) return;
    if (currentProjectId != null && currentProjectId !== selectedProject) {
      setSelectedProject(currentProjectId);
      setSelectedTask(null);
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [currentProjectId]);

  useEffect(() => {
    const tasks = (projectTasksQuery.data as Task[]) || [];
    if (selectedProject == null) {
      setProjectTasks(tasks);
      return;
    }
    // 防止切项目瞬间使用到上一个项目的旧任务数据
    setProjectTasks(tasks.filter((t) => t.project_id === selectedProject));
  }, [projectTasksQuery.data, selectedProject]);

  useEffect(() => {
    if (selectedTask && !projectTasks.some((t) => t.id === selectedTask)) {
      setSelectedTask(null);
    }
  }, [selectedTask, projectTasks]);

  useEffect(() => {
    if (!selectedProject) return;
    if (selectedTask) return;
    if (projectTasksQuery.isFetching) return;
    if (!projectTasks.length) return;
    // setSelectedTask(projectTasks[0].id);
  }, [selectedProject, selectedTask, projectTasks, projectTasksQuery.isFetching]);

  useEffect(() => {
    if (!selectedTask) return;
    loadTaskAssets(selectedTask);
  }, [selectedTask, loadTaskAssets]);

  // /assets 路由下：如果存在项目，默认选中第一个项目（任务列表平铺展示，不默认选任务）
  useEffect(() => {
    if (searchQuery) return;
    if (projectId || taskId) return; // 带参数的路由维持原有行为
    if (!projects.length) return;
    if (selectedProject) return; // 已经有选择时不再自动切换

    const firstProject = projects[0];
    setSelectedProject(firstProject.id);
    setSelectedTask(null);
  }, [projects, projectId, taskId, selectedProject, searchQuery]);

  useEffect(() => {
    const data = taskGraphQuery.data as { nodes: any[]; edges: any[] } | undefined;
    if (!data) return;
    const safeNodes = Array.isArray(data.nodes) ? data.nodes : [];
    const safeEdges = Array.isArray(data.edges)
      ? data.edges.filter((e: any) => e && e.source && e.target)
      : [];
    setGraphData({ nodes: safeNodes, edges: safeEdges });
    const colors: Record<string, string> = {};
    safeNodes.forEach((node: any) => {
      if (node.type === "task") {
        colors[node.id] = stableColorForTask(String(node.id));
      }
    });
    setTaskColorMap(colors);
  }, [taskGraphQuery.data]);

  useEffect(() => {
    setGraphLoading(taskGraphQuery.isFetching);
  }, [taskGraphQuery.isFetching]);

  const handleProjectSelect = useCallback((pid: number) => {
    if (searchQuery) setSearchParams({});
    setSelectedProject(pid);
    setProjectTasks([]);
    setSelectedTask(null);
    setTaskAssets({});
    setTaskAssetPage({});
    setTaskAssetTotal({});
    setGraphData({ nodes: [], edges: [] });
  }, [searchQuery, setSearchParams]);

  const handleTaskSelect = useCallback((tid: number) => {
    if (searchQuery) setSearchParams({});
    setSelectedTask(tid);
    if (!taskAssets[tid]?.length) loadTaskAssets(tid);
  }, [loadTaskAssets, taskAssets, searchQuery, setSearchParams]);

  const onChartClick = (params: any) => {
    if (params.dataType === 'node') {
      const { type, task_id, asset_id } = params.data;

      // 如果点击的是任务节点
      if (type === 'task' && task_id) {
        handleTaskSelect(task_id);
      } 
      
      // 如果点击的是资产节点
      else if (type === 'site' && asset_id) {
        // 这里的路由跳转根据你的实际路径修改，通常是 /assets/:id
        message.info(`正在跳转至资产详情...`);
        // 如果使用 react-router:
        // history.push(`/assets/${asset_id}`);
        // 或者直接在新窗口打开:
        window.open(`/assets/${asset_id}`, '_blank');
      } else {
        message.warning("该节点缺少有效的资产 ID，无法跳转");
      }
    }
  };

  useEffect(() => {
    if (!selectedTask || !autoRefresh) return;
    const t = setInterval(() => loadTaskAssets(selectedTask, true), 5000);
    return () => clearInterval(t);
  }, [selectedTask, autoRefresh, loadTaskAssets]);

  const handleBatchScreenshot = useCallback(async () => {
    if (!selectedTask) return;
    try {
      const { data } = await api.post<{ success: boolean; message?: string; count: number; progress_id?: string }>(
        "/api/assets/batch-screenshot",
        null,
        { params: { task_id: selectedTask } }
      );
      if (!data.success) {
        reportError(err, "批量截图失败");
        return;
      }
      message.success(data.message || `已触发 ${data.count} 个截图任务`);
      const progressId = data.progress_id;
      if (progressId) {
        setProgressModal({ visible: true, progressId });
        const interval = setInterval(async () => {
          try {
            const { data: prog } = await api.get<{ status: string; current: number; total: number; message?: string }>(
              progressId.startsWith("/") ? progressId : `/api/progress/${progressId}`
            );
            setProgressData(prog);
            if (prog.status === "completed" || prog.status === "failed") {
              clearInterval(interval);
              loadTaskAssets(selectedTask, true);
              setTimeout(() => { setProgressModal({ visible: false, progressId: null }); setProgressData(null); }, 2000);
            }
          } catch (err) { /* ignore */ }
        }, 1000);
        setTimeout(() => clearInterval(interval), 600000);
      } else {
        loadTaskAssets(selectedTask, true);
      }
    } catch (err) {
      reportError(err, "批量截图失败");
    }
  }, [selectedTask, loadTaskAssets]);

  const handleSaveNote = useCallback(async () => {
    if (noteModal.assetId == null) return;
    try {
      await api.put(`/api/assets/${noteModal.assetId}/note`, { note: noteModal.note || null });
      message.success("备注已保存");
      setNoteModal({ visible: false, assetId: null, note: "" });
      if (selectedTask) loadTaskAssets(selectedTask, true);
    } catch (err) {
      reportError(err, "保存失败");
    }
  }, [noteModal.assetId, noteModal.note, selectedTask, loadTaskAssets]);

  const handleSingleScreenshot = useCallback(async (assetId: number) => {
    try {
      const { data } = await api.post<{ success: boolean; progress_id?: string; message?: string }>(`/api/assets/${assetId}/screenshot`);
      message.success(data.message || "截图任务已提交");
      if (data.progress_id) {
        setProgressModal({ visible: true, progressId: data.progress_id });
        const interval = setInterval(async () => {
          try {
            const { data: prog } = await api.get<{ status: string; current?: number; total?: number; message?: string }>(`/api/progress/${data.progress_id}`);
            setProgressData({
              current: prog.current ?? 0,
              total: prog.total ?? 100,
              status: prog.status,
              message: prog.message,
            });
            if (prog.status === "completed" || prog.status === "failed" || prog.status === "canceled" || prog.status === "not_found") {
              clearInterval(interval);
              if (selectedTask) await loadTaskAssets(selectedTask, true);
              setTimeout(() => {
                setProgressModal({ visible: false, progressId: null });
                setProgressData(null);
              }, 1500);
            }
          } catch (err) {
            // ignore
          }
        }, 1000);
        setTimeout(() => clearInterval(interval), 600000);
      } else {
        setTimeout(() => selectedTask && loadTaskAssets(selectedTask, true), 3000);
      }
    } catch (err) {
      reportError(err, "提交失败");
    }
  }, [selectedTask, loadTaskAssets]);

  const openAssetAIPanel = useCallback((asset: Asset) => {
    navigate(`/assets/${asset.id}`);
  }, [navigate]);

  const sendAssetAIMessage = useCallback(async (text?: string) => {
    if (!assetAIAsset) return;
    const question = (text ?? assetAIInput).trim();
    if (!question || assetAILoading) return;

    const userMsg = { role: "user" as const, content: question };
    const nextMessages = [...assetAIMessages, userMsg];
    setAssetAIMessages(nextMessages);
    setAssetAIInput("");
    setAssetAILoading(true);

    try {
      const payload = {
        project_id: selectedProject ?? undefined,
        task_id: selectedTask ?? undefined,
        asset_id: assetAIAsset.id,
        messages: nextMessages.slice(-8).map((m) => ({ role: m.role, content: m.content })),
      };
      const response = await fetch("/api/ai/chat", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(payload),
      });
      if (!response.ok || !response.body) {
        throw new Error(`HTTP ${response.status}`);
      }
      const reader = response.body.getReader();
      const decoder = new TextDecoder("utf-8");
      let buffer = "";
      let full = "";

      setAssetAIMessages((prev) => [...prev, { role: "assistant", content: "" }]);

      while (true) {
        const { value, done } = await reader.read();
        if (done) break;
        buffer += decoder.decode(value, { stream: true });
        const lines = buffer.split("\n");
        buffer = lines.pop() || "";
        for (const rawLine of lines) {
          const line = rawLine.trim();
          if (!line.startsWith("data:")) continue;
          const data = line.slice(5).trim();
          if (!data || data === "[DONE]") continue;
          try {
            const parsed = JSON.parse(data);
            const delta = parsed?.choices?.[0]?.delta?.content;
            if (typeof delta === "string" && delta) {
              full += delta;
              setAssetAIMessages((prev) => {
                const copy = [...prev];
                for (let i = copy.length - 1; i >= 0; i -= 1) {
                  if (copy[i].role === "assistant") {
                    copy[i] = { ...copy[i], content: full };
                    break;
                  }
                }
                return copy;
              });
            }
          } catch (err) {
            // ignore
          }
        }
      }
    } catch (e: any) {
      setAssetAIMessages((prev) => [
        ...prev,
        { role: "assistant", content: `分析失败：${e?.message || "未知错误"}` },
      ]);
    } finally {
      setAssetAILoading(false);
    }
  }, [assetAIAsset, assetAIInput, assetAILoading, assetAIMessages, selectedProject, selectedTask]);

  return (
    <div style={{ width: "100%", minWidth: 0 }}>
      {/* 当前项目选择条(右上角) */}
      <div style={{ display: "flex", justifyContent: "flex-end", alignItems: "center", gap: 8, marginBottom: 12 }}>
        <span style={{ color: "#64748b", fontSize: 13 }}>当前项目</span>
        <Select
          style={{ minWidth: 240 }}
          placeholder="选择要查看的项目"
          value={selectedProject ?? undefined}
          allowClear
          onClear={() => setCurrentProjectId(null)}
          onChange={(v) => {
            const id = typeof v === "number" ? v : null;
            selectCurrentProject(id);
            setSelectedProject(id);
            setSelectedTask(null);
          }}
          options={projects.map((p) => ({ value: p.id, label: p.name }))}
        />
      </div>
      <div
      style={{
        display: "flex",
        flexDirection: isCompact ? "column" : "row",
        gap: 16,
        width: "100%",
        minWidth: 0,
        alignItems: "flex-start",
      }}
    >
      <aside
        style={{
          flex: isCompact ? "0 0 auto" : "0 0 300px",
          width: isCompact ? "100%" : 300,
          minWidth: 0,
          background: "#f8fafc",
          border: "1px solid #e2e8f0",
          borderRadius: 12,
          padding: 16,
        }}
      >
        <div>
          {isSearchMode ? (
            <SearchFacetPanel
              assets={currentAssets}
              total={currentAssetTotal}
              query={searchQuery}
              onQuickQuery={(value) => {
                setSearchInput(value);
                setSearchParams({ q: value });
              }}
            />
          ) : (
            <>
              <Card
                size="small"
                style={{ borderRadius: 14, marginBottom: 16, border: "1px solid #dbeafe", background: "linear-gradient(135deg, #eff6ff 0%, #ffffff 70%)" }}
                styles={{ body: { padding: 14 } }}
              >
                <Space direction="vertical" size={8} style={{ width: "100%" }}>
                  <Space align="center" style={{ width: "100%", justifyContent: "space-between" }}>
                    <Space>
                      <AppstoreOutlined style={{ color: "#1677ff" }} />
                      <Text strong>项目资产导航</Text>
                    </Space>
                    <Tag color="blue">{projects.length} 项目</Tag>
                  </Space>
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    选择项目后查看任务，选择任务后展示该任务资产。
                  </Text>
                  <Divider style={{ margin: "4px 0" }} />
                  <Space direction="vertical" size={4} style={{ width: "100%" }}>
                    <Text type="secondary" style={{ fontSize: 12 }}>当前项目</Text>
                    <Text strong ellipsis style={{ fontSize: 15 }}>
                      {selectedProjectObj?.name || "未选择项目"}
                    </Text>
                    <Space size={6} wrap>
                      <Tag color="geekblue">任务 {selectedProject ? (taskCounts[selectedProject] ?? projectTasks.length) : 0}</Tag>
                      <Tag color="purple">资产 {selectedTask ? currentAssetTotal : selectedProjectObj?.asset_count ?? 0}</Tag>
                      {selectedTaskObj ? <Tag color="green">当前任务 #{selectedTaskObj.id}</Tag> : null}
                    </Space>
                  </Space>
                </Space>
              </Card>

              <Card
                size="small"
                title={<Space><SearchOutlined style={{ color: "#64748b" }} /><span>项目列表</span></Space>}
                style={{ borderRadius: 14, marginBottom: 16 }}
                styles={{ body: { padding: 12 } }}
                extra={<Badge count={filteredProjects.length} showZero color="#1677ff" />}
              >
                <Space direction="vertical" size={10} style={{ width: "100%" }}>
                  <Input
                    allowClear
                    prefix={<SearchOutlined style={{ color: "#94a3b8" }} />}
                    placeholder="搜索项目名称"
                    value={projectKeyword}
                    onChange={(e) => setProjectKeyword(e.target.value)}
                  />
                  <div style={{ maxHeight: 300, overflowY: "auto", paddingRight: 4 }}>
                    <Space direction="vertical" size={8} style={{ width: "100%" }}>
                      {filteredProjects.map((p) => {
                        const active = selectedProject === p.id;
                        const count = taskCounts[p.id] ?? 0;
                        return (
                          <div
                            key={p.id}
                            onClick={() => handleProjectSelect(p.id)}
                            style={{
                              cursor: "pointer",
                              borderRadius: 12,
                              border: active ? "1px solid #60a5fa" : "1px solid #e2e8f0",
                              background: active ? "#eff6ff" : "#fff",
                              padding: "12px 12px",
                              boxShadow: "none",
                              transition: "border-color .18s ease, background .18s ease",
                            }}
                          >
                            <Space direction="vertical" size={6} style={{ width: "100%" }}>
                              <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8, width: "100%" }}>
                                <Text strong={active} ellipsis style={{ flex: 1, minWidth: 0 }}>
                                  {p.name}
                                </Text>
                                <Tag color={active ? "blue" : "default"} style={{ marginInlineEnd: 0, flexShrink: 0 }}>#{p.id}</Tag>
                              </div>
                              <Space size={6} wrap>
                                <Tag color="cyan">{count} 任务</Tag>
                                {typeof p.asset_count === "number" ? <Tag color="purple">{p.asset_count} 资产</Tag> : null}
                              </Space>
                            </Space>
                          </div>
                        );
                      })}
                      {filteredProjects.length === 0 && <Empty description="未找到项目" image={Empty.PRESENTED_IMAGE_SIMPLE} />}
                    </Space>
                  </div>
                </Space>
              </Card>

              <Card
                size="small"
                title={<Space><FolderOpenOutlined style={{ color: "#64748b" }} /><span>当前项目任务</span></Space>}
                style={{ borderRadius: 14 }}
                styles={{ body: { padding: 12 } }}
                extra={<Badge count={projectTasks.length} showZero color="#13c2c2" />}
              >
                {!selectedProject ? (
                  <Empty description="先选择项目" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ) : projectTasksQuery.isFetching && projectTasks.length === 0 ? (
                  <Skeleton active paragraph={{ rows: 3 }} />
                ) : projectTasks.length === 0 ? (
                  <Empty description="该项目暂无任务" image={Empty.PRESENTED_IMAGE_SIMPLE} />
                ) : (
                  <Space direction="vertical" size={8} style={{ width: "100%" }}>
                    <Button
                      block
                      size="small"
                      type={!selectedTask ? "primary" : "default"}
                      onClick={() => setSelectedTask(null)}
                    >
                      项目总览 / 图谱
                    </Button>
                    {projectTasks.map((task) => {
                      const active = selectedTask === task.id;
                      const info = TASK_TYPE_MAP[task.task_type] ?? { label: task.task_type, color: "default" };
                      return (
                        <div
                          key={task.id}
                          onClick={() => handleTaskSelect(task.id)}
                          style={{
                            cursor: "pointer",
                            borderRadius: 12,
                            border: active ? "1px solid #34d399" : "1px solid #e2e8f0",
                            background: active ? "#ecfdf5" : "#fff",
                            padding: "10px 12px",
                            transition: "border-color .18s ease, background .18s ease",
                          }}
                        >
                          <Space direction="vertical" size={6} style={{ width: "100%" }}>
                            <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", gap: 8, width: "100%" }}>
                              <Text strong={active} ellipsis style={{ flex: 1, minWidth: 0 }}>{task.name}</Text>
                              <Tag color={info.color} style={{ marginInlineEnd: 0, flexShrink: 0 }}>{info.label}</Tag>
                            </div>
                            <Space size={6} wrap>
                              <Tag>#{task.id}</Tag>
                              <Tag color="blue">资产 {task.asset_count ?? taskAssetTotal[task.id] ?? 0}</Tag>
                              {task.enable_nuclei ? <Tag color="red">Nuclei</Tag> : null}
                            </Space>
                          </Space>
                        </div>
                      );
                    })}
                  </Space>
                )}
              </Card>
            </>
          )}
        </div>
      </aside>

      <main style={{ flex: 1, minWidth: 0, width: "100%" }}>
        <div>
          {/* 项目概览 */}
          {projectsLoading && projects.length === 0 ? (
            <Card style={{ marginBottom: 20, borderRadius: 12 }}>
              <Skeleton active paragraph={{ rows: 1 }} />
            </Card>
          ) : projects.length > 0 && (
            <Card
              style={{ marginBottom: 20, borderRadius: 12 }}
              styles={{ body: { padding: "16px 20px" } }}
              title="项目概览"
            >
              <Space direction="vertical" style={{ width: "100%" }} size={12}>
                <Space size={32}>
                  <Text type="secondary">项目总数</Text>
                  <Text strong>{projects.length}</Text>
                  <Text type="secondary" style={{ marginLeft: 24 }}>任务总数</Text>
                  <Text strong>{totalTasks}</Text>
                </Space>
                <Space wrap size={[12, 8]}>
                  {projects.map((p) => (
                    <Tag
                      key={p.id}
                      color={selectedProject === p.id ? "blue" : undefined}
                      style={{ cursor: "pointer", padding: "4px 10px" }}
                      onClick={() => handleProjectSelect(p.id)}
                    >
                      {p.name}（{taskCounts[p.id] ?? 0} 个任务）
                    </Tag>
                  ))}
                </Space>
                <VulnerabilityOverviewCards stats={assetOverview.vulnerability} />
              </Space>
            </Card>
          )}

          {isSearchMode ? (
            <>
              <Card
                style={{ marginBottom: 20, borderRadius: 16, border: "1px solid #dbeafe", background: "linear-gradient(135deg, #eff6ff 0%, #ffffff 72%)" }}
                styles={{ body: { padding: "20px 22px" } }}
              >
                <Space direction="vertical" size={16} style={{ width: "100%" }}>
                  <Space align="start" style={{ width: "100%", justifyContent: "space-between", flexWrap: "wrap", gap: 12 }}>
                    <Space direction="vertical" size={6}>
                      <Space>
                        <SearchOutlined style={{ color: "#1677ff" }} />
                        <Text strong style={{ fontSize: 16 }}>资产全局搜索</Text>
                        <Tag color="blue">{currentAssetTotal} 个结果</Tag>
                        {searchLoading ? <Tag color="processing">搜索中...</Tag> : null}
                      </Space>
                      <Text type="secondary">
                        当前查询：<Text code>{searchQuery}</Text>
                      </Text>
                    </Space>
                    <Space wrap>
                      <Button
                        icon={<ReloadOutlined />}
                        loading={searchLoading}
                        onClick={() => searchQuery && loadSearchAssets(searchQuery)}
                      >
                        重新搜索
                      </Button>
                      <Button
                        onClick={() => {
                          setSearchParams({});
                          setSearchInput("");
                        }}
                      >
                        退出搜索模式
                      </Button>
                    </Space>
                  </Space>

                  <Input.Search
                    value={searchInput}
                    allowClear
                    size="large"
                    placeholder={'例如 ip="10.0.0.1"、domain="example.com"、ip.port IN (80,443)'}
                    enterButton="搜索资产"
                    onChange={(e) => setSearchInput(e.target.value)}
                    onSearch={(value) => {
                      const next = value.trim();
                      if (next) setSearchParams({ q: next });
                    }}
                  />

                  <Space wrap>
                    <Text type="secondary">快捷查询：</Text>
                    {searchExamples.map((example) => (
                      <Tag
                        key={example}
                        color={example === searchQuery ? "blue" : "default"}
                        style={{ cursor: "pointer", padding: "4px 10px" }}
                        onClick={() => {
                          setSearchInput(example);
                          setSearchParams({ q: example });
                        }}
                      >
                        {example}
                      </Tag>
                    ))}
                  </Space>

                  {searchError ? <Alert type="error" showIcon message={searchError} /> : null}
                  <VulnerabilityOverviewCards stats={assetOverview.vulnerability} />
                  <StatsBar stats={assetStats} />
                </Space>
              </Card>

              <Card
                styles={{ body: { padding: 24 } }}
                style={{ borderRadius: 16, minHeight: 400 }}
                title={
                  <Space>
                    <SafetyOutlined style={{ color: "#1677ff" }} />
                    <span>搜索结果</span>
                    <Text type="secondary">共 {currentAssetTotal} 条</Text>
                  </Space>
                }
              >
                {showInitialLoading ? (
                  <div style={{ textAlign: "center", padding: 80 }}><Spin size="large" /></div>
                ) : currentAssets.length === 0 ? (
                  <Empty description="没有匹配的资产" style={{ padding: 60 }} />
                ) : (
                  <div className={`smooth-content ${showSoftRefreshing ? "is-refreshing" : ""}`}>
                    <Alert
                      showIcon
                      type="info"
                      style={{ marginBottom: 20, borderRadius: 10 }}
                      message={`已为你找到 ${currentAssetTotal} 个与查询条件匹配的资产`}
                      description="当前布局参考 FOFA 的搜索结果页：左侧聚合统计，右侧按资产卡片展示基础信息、指纹、状态与操作。"
                    />
                    <Space direction="vertical" size={16} style={{ width: "100%" }}>
                      {currentAssets.map((asset) => (
                        <SearchResultCard
                          key={asset.id}
                          asset={asset}
                          onEditNote={(id, note) => setNoteModal({ visible: true, assetId: id, note })}
                          onScreenshot={handleSingleScreenshot}
                          onScreenshotClick={(url) => setScreenshotModal({ visible: true, url })}
                          onStopScan={(id) => {
                            const a = currentAssets.find((x) => x.id === id);
                            if (a) handleStopOrRescanAsset(a);
                          }}
                          onOpenAI={openAssetAIPanel}
                        />
                      ))}
                    </Space>
                  </div>
                )}
              </Card>
            </>
          ) : !selectedProject ? (
            <Empty description="请从左侧选择项目" />
            // projectsLoading ? (
            //   <Card style={{ borderRadius: 12, marginTop: 40 }}>
            //     <Skeleton active title paragraph={{ rows: 3 }} />
            //   </Card>
            // ) : (
            //   <Empty description="请从左侧选择项目" style={{ marginTop: 120 }} styles={{ image: { height: 80 } }} />
            // )
          ) : !selectedTask ? (
            <Row gutter={[16, 16]}>
              <Col xs={24} xl={9} xxl={8}>
                <Card
                  title={selectedProjectObj?.name ?? "项目"}
                  style={{ borderRadius: 12, height: "100%" }}
                  styles={{ body: { padding: 16 } }}
                >
                  {projectTasks.length === 0 ? (
                    <Empty description="暂无任务" />
                  ) : (
                    <>
                      <div
                        style={{
                          display: "flex",
                          justifyContent: "space-between",
                          alignItems: "center",
                          marginBottom: 16,
                          flexWrap: "wrap",
                          gap: 8,
                        }}
                      >
                        <Space size="middle" wrap>
                          <Text strong>{selectedProjectObj?.name}</Text>
                          <Text type="secondary">共 {projectTasks.length} 个任务</Text>
                        </Space>
                      </div>
                      <Row gutter={[16, 16]}>
                        {projectTasks.map((task) => {
                          const info =
                            TASK_TYPE_MAP[task.task_type] ?? { label: task.task_type, color: "default" };
                          return (
                            <Col xs={24} sm={12} xl={24} xxl={12} key={task.id}>
                              <Card
                                size="small"
                                style={{ borderRadius: 10, height: "100%", cursor: "pointer" }}
                                onClick={() => handleTaskSelect(task.id)}
                              >
                                <Space direction="vertical" size={8} style={{ width: "100%" }}>
                                  <Space wrap>
                                    <Text strong>{task.name}</Text>
                                    <Tag color={info.color}>{info.label}</Tag>
                                  </Space>
                                  <Text type="secondary" style={{ fontSize: 12 }}>
                                    任务 ID {task.id}
                                  </Text>
                                  <Text type="secondary" style={{ fontSize: 12 }}>
                                    资产数：{task.asset_count ?? 0}
                                  </Text>
                                </Space>
                              </Card>
                            </Col>
                          );
                        })}
                      </Row>
                    </>
                  )}
                </Card>
              </Col>
              <Col xs={24} xl={15} xxl={16}>
                <Card
                  title={
                    <Space>
                      <ApartmentOutlined />
                      <span>站点关联图谱</span>
                    </Space>
                  }
                  style={{ borderRadius: 12, height: "100%" }}
                  styles={{ body: { padding: 12 } }}
                >
                  {graphLoading ? (
                    <div style={{ textAlign: "center", padding: 100 }}><Spin tip="加载关联数据..." /></div>
                  ) : !graphData.nodes.length ? (
                    <Empty description="暂无关联数据" />
                  ) : (
                    <div style={{ height: "clamp(360px, 55vh, 680px)", width: "100%" }}>
                      <ReactECharts 
                        option={getGraphOption(graphData)} 
                        style={{ height: "100%", width: "100%" }}
                        onEvents={{ click: onChartClick }}
                        notMerge={true}
                      />
                    </div>
                  )}
                </Card>
              </Col>
            </Row>
          ) : (
            <>
              <div style={{ marginBottom: 16 }}>
                <div style={{ display: "flex", alignItems: "center", justifyContent: "space-between", flexWrap: "wrap", gap: 12, marginBottom: 12 }}>
                  <Space size="middle" wrap>
                    <Link to="/assets"><Text type="secondary">攻击面管理</Text></Link>
                    <Text type="secondary">/</Text>
                    <Text>{selectedProjectObj?.name}</Text>
                    <Text type="secondary">/</Text>
                    <Text strong>{selectedTaskObj?.name}</Text>
                    <Text type="secondary">共 {currentAssets.length}/{currentAssetTotal || currentAssets.length} 个资产</Text>
                    {showSoftRefreshing && <Tag color="processing">刷新中...</Tag>}
                  </Space>
                  <Space wrap>
                    <ViewModeSegmented value={assetViewMode} onChange={setAssetViewMode} />
                    <Switch checkedChildren="自动刷新" unCheckedChildren="关闭" checked={autoRefresh} onChange={setAutoRefresh} />
                    <Button type="primary" icon={<CameraOutlined />} onClick={handleBatchScreenshot}>批量截图</Button>
                    <Button icon={<ReloadOutlined />} onClick={() => loadTaskAssets(selectedTask!, true)} loading={isLoading}>刷新</Button>
                  </Space>
                </div>
                <Button 
                  icon={<ArrowLeftOutlined />} 
                  onClick={() => setSelectedTask(null)}
                  style={{ marginBottom: 16 }}
                >
                  返回项目任务列表
                </Button>
                <StatsBar stats={assetStats} />
              </div>

              <Card styles={{ body: { padding: 16 } }} style={{ borderRadius: 12, minHeight: 400, minWidth: 0 }}>
                {showInitialLoading ? (
                  <div style={{ textAlign: "center", padding: 80 }}><Spin size="large" /></div>
                ) : currentAssets.length === 0 ? (
                  <Empty description="该任务暂无资产" style={{ padding: 60 }} />
                ) : (
                  <div className={`smooth-content ${showSoftRefreshing ? "is-refreshing" : ""}`}>
                    {assetViewMode === "card" ? (
                      <Row gutter={[16, 16]}>
                        {currentAssets.map((asset) => (
                          <AssetCard
                            key={asset.id}
                            asset={asset}
                            onEditNote={(id, note) => setNoteModal({ visible: true, assetId: id, note })}
                            onScreenshot={handleSingleScreenshot}
                            onScreenshotClick={(url) => setScreenshotModal({ visible: true, url })}
                            onStopScan={(id) => {
                              const a = currentAssets.find(x => x.id === id);
                              if (a) {
                                handleStopOrRescanAsset(a);
                              }
                            }}
                            onOpenAI={openAssetAIPanel}
                          />
                        ))}
                      </Row>
                    ) : (
                      <Table
                        dataSource={currentAssets}
                        rowKey={(r) => String(r.id)}
                        pagination={{ pageSize: 20, showTotal: (total) => `共 ${total} 个资产` }}
                        scroll={{ x: "max-content" }}
                        columns={[
                          {
                            title: "资产",
                            key: "asset",
                            width: 320,
                            render: (_: unknown, r: Asset) => (
                              <Link to={`/assets/${r.id}`} target="_blank" rel="noopener noreferrer">
                                <Space size={4}>
                                  <LinkOutlined />
                                  <Text ellipsis style={{ maxWidth: 280 }}>
                                    {r.title || r.domain || r.ip || r.unique_key || "未命名"}
                                  </Text>
                                </Space>
                              </Link>
                            ),
                          },
                          { title: "IP", dataIndex: "ip", key: "ip", width: 140, render: (v?: string) => v || "-" },
                          { title: "端口", dataIndex: "port", key: "port", width: 90, render: (v?: number) => v ?? "-" },
                          { title: "协议", dataIndex: "protocol", key: "protocol", width: 90, render: (v?: string) => v || "-" },
                          {
                            title: "状态码",
                            key: "status_code",
                            width: 90,
                            render: (_: unknown, r: Asset) => {
                              const code = r.tags?.status_code;
                              return typeof code === "number" ? <Tag color={code < 400 ? "green" : "red"}>{code}</Tag> : "-";
                            },
                          },
                          { title: "标题", dataIndex: "title", key: "title", width: 220, ellipsis: true, render: (v?: string) => v || "-" },
                          { title: "指纹数", dataIndex: "fingerprint_count", key: "fingerprint_count", width: 90, render: (v?: number) => v ?? 0 },
                          {
                            title: "最后发现",
                            dataIndex: "last_seen_at",
                            key: "last_seen_at",
                            width: 160,
                            render: (v?: string) => (v ? new Date(v).toLocaleString("zh-CN") : "-"),
                          },
                        ]}
                      />
                    )}
                    <div style={{ textAlign: "center", marginTop: 24 }}>
                      {hasMoreAssets ? (
                        <Button loading={isLoading} onClick={() => selectedTask && loadMoreTaskAssets(selectedTask)}>
                          加载更多资产（已加载 {currentAssets.length}/{currentAssetTotal}）
                        </Button>
                      ) : (
                        <Text type="secondary">已加载当前任务全部资产</Text>
                      )}
                    </div>
                  </div>
                )}
              </Card>
            </>
          )}
        </div>
      </main>

      <Drawer
        title={assetAIAsset ? `资产 AI 分析 #${assetAIAsset.id}` : "资产 AI 分析"}
        placement="right"
        width="min(720px, 90vw)"
        open={assetAIPanelOpen}
        onClose={() => setAssetAIPanelOpen(false)}
      >
        {assetAIAsset ? (
          <Space direction="vertical" size={12} style={{ width: "100%" }}>
            <Card size="small" styles={{ body: { padding: 12 } }}>
              <Text strong>规则初判</Text>
              <div style={{ marginTop: 8, fontSize: 13, color: "#444" }}>
                {buildAssetRulePreview(assetAIAsset)}
              </div>
              <Divider style={{ margin: "10px 0" }} />
              <Space wrap>
                <Button size="small" onClick={() => sendAssetAIMessage("请基于最新扫描结果分析该资产的漏洞风险和攻击面。")}>
                  一键分析
                </Button>
                <Button size="small" onClick={() => sendAssetAIMessage("请给出该资产的高优先级修复建议，按紧急程度排序。")}>
                  修复建议
                </Button>
              </Space>
            </Card>
            <Card size="small" styles={{ body: { padding: 12, maxHeight: "48vh", overflowY: "auto" } }}>
              <Space direction="vertical" size={10} style={{ width: "100%" }}>
                {assetAIMessages.map((m, idx) => (
                  <div
                    key={`ai_${idx}`}
                    style={{
                      background: m.role === "assistant" ? "#f6ffed" : "#f5f5f5",
                      border: "1px solid #f0f0f0",
                      borderRadius: 8,
                      padding: "8px 10px",
                      whiteSpace: "pre-wrap",
                      fontSize: 13,
                    }}
                  >
                    <Text type="secondary" style={{ fontSize: 12 }}>
                      {m.role === "assistant" ? "AI" : "你"}
                    </Text>
                    <div style={{ marginTop: 4 }}>{m.content}</div>
                  </div>
                ))}
                {assetAIMessages.length === 0 && <Empty description="输入问题后开始分析" image={Empty.PRESENTED_IMAGE_SIMPLE} />}
              </Space>
            </Card>
            <Input.TextArea
              rows={4}
              value={assetAIInput}
              onChange={(e) => setAssetAIInput(e.target.value)}
              placeholder="例如：这个资产是否存在高危漏洞？依据是什么？"
            />
            <Button type="primary" loading={assetAILoading} onClick={() => sendAssetAIMessage()}>
              发送分析请求
            </Button>
          </Space>
        ) : (
          <Empty description="请选择资产" />
        )}
      </Drawer>

      <Modal
        open={screenshotModal.visible}
        onCancel={() => setScreenshotModal({ visible: false, url: "" })}
        footer={null}
        width="min(1100px, calc(100vw - 32px))"
        style={{ top: 20 }}
        styles={{ body: { padding: 0, textAlign: "center", background: "#000" } }}
      >
        <img src={screenshotModal.url} alt="截图" style={{ maxWidth: "100%", maxHeight: "85vh", objectFit: "contain" }} />
      </Modal>

      <Modal
        open={noteModal.visible}
        title="编辑备注"
        width="min(560px, calc(100vw - 32px))"
        styles={{ body: { maxHeight: "65vh", overflowY: "auto" } }}
        onOk={handleSaveNote}
        onCancel={() => setNoteModal({ visible: false, assetId: null, note: "" })}
        okText="保存"
      >
        <TextArea rows={5} value={noteModal.note} onChange={(e) => setNoteModal((m) => ({ ...m, note: e.target.value }))} placeholder="备注内容" maxLength={1000} showCount />
      </Modal>

      <Modal
        open={progressModal.visible}
        title="批量截图进度"
        width="min(520px, calc(100vw - 32px))"
        footer={null}
        onCancel={() => { setProgressModal({ visible: false, progressId: null }); setProgressData(null); }}
      >
        {progressData ? (
          <>
            <Progress percent={progressData.total > 0 ? Math.round((progressData.current / progressData.total) * 100) : 0} status={progressData.status === "completed" ? "success" : progressData.status === "failed" ? "exception" : "active"} format={() => `${progressData.current}/${progressData.total}`} />
            <div style={{ marginTop: 16 }}><Tag color={progressData.status === "completed" ? "green" : progressData.status === "failed" ? "red" : "blue"}>{progressData.status === "completed" ? "完成" : progressData.status === "failed" ? "失败" : "进行中"}</Tag> {progressData.message && <Text>{progressData.message}</Text>}</div>
          </>
        ) : (
          <Spin />
        )}
      </Modal>
      </div>
    </div>
  );
}

export default AssetListPage;
