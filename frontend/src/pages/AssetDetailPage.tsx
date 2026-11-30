import { reportError } from "../api/client";
import { useEffect, useRef, useState } from "react";
import { useParams, Link, useNavigate } from "react-router-dom";
import { api, Asset } from "../api";
import {
  Card,
  Tag,
  Typography,
  Descriptions,
  Tabs,
  Space,
  Spin,
  Empty,
  Row,
  Col,
  Divider,
  Timeline,
  Alert,
  Badge,
  message,
  Table,
  Select,
  Progress,
  Button,
  Popconfirm,
  Tooltip,
  Modal,
  Input,
} from "antd";
import {
  ArrowLeftOutlined,
  LinkOutlined,
  GlobalOutlined,
  SafetyOutlined,
  FileTextOutlined,
  CodeOutlined,
  FileSearchOutlined,
  LeftOutlined,
  RightOutlined,
} from "@ant-design/icons";
import { APIEndpoint, AssetSnapshot, ChangeLog, CORSResult, DirectoryScan, Fingerprint, JSEndpoint, JSIntelSummary, JSSourceMap, SensitiveInfo, SnapshotData, SpiderResult } from "../api/types";

const { Title, Text, Paragraph } = Typography;

type AssetDetailResponse = {
  asset: Asset;
  api_endpoints?: APIEndpoint[];
  sensitive_infos?: SensitiveInfo[];
  api_endpoint_count?: number;
  sensitive_info_count?: number;
};


function AssetDetailPage() {
  const params = useParams();
  const id = Number(params.id);
  const navigate = useNavigate();

  const [asset, setAsset] = useState<Asset | null>(null);
  const [noteOpen, setNoteOpen] = useState(false);
  const [noteDraft, setNoteDraft] = useState("");
  const [noteSaving, setNoteSaving] = useState(false);

  async function saveNote() {
    if (!asset) return;
    try {
      setNoteSaving(true);
      const res = await api.put<{ note: string }>(`/api/assets/${asset.id}/note`, { note: noteDraft.trim() });
      setAsset({ ...asset, note: res.data.note });
      setNoteOpen(false);
      message.success("备注已保存");
    } catch (e) {
      reportError(e, "保存备注失败");
    } finally {
      setNoteSaving(false);
    }
  }
  const [changes, setChanges] = useState<ChangeLog[]>([]);
  const [snapshots, setSnapshots] = useState<AssetSnapshot[]>([]);
  const [loading, setLoading] = useState(true);
  const [activeTab, setActiveTab] = useState<string>("response");
  const [apiEndpoints, setApiEndpoints] = useState<APIEndpoint[]>([]);
  const [jsEndpoints, setJsEndpoints] = useState<JSEndpoint[]>([]);
  const [jsIntel, setJsIntel] = useState<JSIntelSummary | null>(null);
  const [sensitiveInfos, setSensitiveInfos] = useState<SensitiveInfo[]>([]);
  const [directoryScans, setDirectoryScans] = useState<DirectoryScan[]>([]);
  const [fingerprints, setFingerprints] = useState<Fingerprint[]>([]);
  const [spiderResults, setSpiderResults] = useState<SpiderResult[]>([]);
  const [corsResults, setCorsResults] = useState<CORSResult[]>([]);
  const [jsSourceMaps, setJsSourceMaps] = useState<JSSourceMap[]>([]);
  const [apiStatusFilter, setApiStatusFilter] = useState<string | undefined>(undefined);
  const [apiKeyword, setApiKeyword] = useState<string>("");
  const [directoryScanFilter, setDirectoryScanFilter] = useState<string>("all");
  const [sensitiveInfoProgress, setSensitiveInfoProgress] = useState<any>(null);
  const [leftCollapsed, setLeftCollapsed] = useState(false);
  const [leftPanelWidth, setLeftPanelWidth] = useState(320);
  const [isDraggingLeftPanel, setIsDraggingLeftPanel] = useState(false);
  const layoutRef = useRef<HTMLDivElement | null>(null);
  const snapshot: SnapshotData | null = snapshots.length > 0 ? snapshots[0].data : null;

  async function load() {
    try {
      setLoading(true);
      const [assetRes, changesRes, apiEndpointsRes, jsEndpointsRes, jsIntelRes, sensitiveInfosRes, directoryScansRes, fingerprintsRes, spiderResultsRes, corsRes, jsSourceMapsRes] = await Promise.all([
        api.get<AssetDetailResponse>(`/api/assets/${id}`),
        api.get<ChangeLog[]>(`/api/assets/${id}/changes`),
        api.get<APIEndpoint[]>(`/api/assets/${id}/api-endpoints`).catch(() => ({ data: [] })),
        api.get<JSEndpoint[]>(`/api/assets/${id}/js-endpoints`).catch(() => ({ data: [] })),
        api.get<JSIntelSummary>(`/api/assets/${id}/js-intel`).catch(() => ({ data: null as any })),
        api.get<SensitiveInfo[]>(`/api/assets/${id}/sensitive-infos`).catch(() => ({ data: [] })),
        api.get<DirectoryScan[]>(`/api/assets/${id}/directory-scans`).catch(() => ({ data: [] })),
        api.get<Fingerprint[]>(`/api/assets/${id}/fingerprints`).catch(() => ({ data: [] })),
        api.get<SpiderResult[]>(`/api/assets/${id}/spider-results`).catch(() => ({ data: [] })),
        api.get<CORSResult[]>(`/api/assets/${id}/cors`).catch(() => ({ data: [] })),
        api.get<JSSourceMap[]>(`/api/assets/${id}/js-source-maps`).catch(() => ({ data: [] })),
      ]);
      const assetData = assetRes.data?.asset || null;
      setAsset(assetData);
      setChanges(changesRes.data);
      setApiEndpoints(apiEndpointsRes.data || assetRes.data?.api_endpoints || []);
      setJsEndpoints(jsEndpointsRes.data || []);
      setJsIntel(jsIntelRes.data || null);
      setSensitiveInfos(sensitiveInfosRes.data || assetRes.data?.sensitive_infos || []);
      setDirectoryScans(directoryScansRes.data || []);
      setFingerprints(fingerprintsRes.data || []);
      setSpiderResults(spiderResultsRes.data || []);
      setCorsResults(corsRes.data || []);
      setJsSourceMaps(jsSourceMapsRes.data || []);

      if (assetData) {
        const snapshotsRes = await api.get<AssetSnapshot[]>(
          `/api/assets/${id}/snapshots`
        );
        setSnapshots(snapshotsRes.data || []);
      }
    } catch (error) {
      console.error("加载资产详情失败:", error);
    } finally {
      setLoading(false);
    }
  }


  useEffect(() => {
    if (!id) return;
    load();
  }, [id]);

  useEffect(() => {
    if (!isDraggingLeftPanel) return;
    const handleMove = (event: MouseEvent) => {
      const container = layoutRef.current;
      if (!container) return;
      const rect = container.getBoundingClientRect();
      const next = Math.min(Math.max(event.clientX - rect.left, 260), 520);
      setLeftPanelWidth(next);
    };
    const handleUp = () => setIsDraggingLeftPanel(false);
    window.addEventListener("mousemove", handleMove);
    window.addEventListener("mouseup", handleUp);
    return () => {
      window.removeEventListener("mousemove", handleMove);
      window.removeEventListener("mouseup", handleUp);
    };
  }, [isDraggingLeftPanel]);

  async function handleDelete() {
    try {
      await api.delete(`/api/assets/${id}`);
      message.success("资产已删除");
      navigate("/assets");
    } catch (e: any) {
      reportError(e, "删除失败");
    }
  }

  async function handleRescan() {
    try {
      await api.post(`/api/assets/${id}/rescan`);
      message.success("已提交重新扫描任务");
    } catch (e: any) {
      reportError(e, "重新扫描失败");
    }
  }

  // 轮询敏感信息扫描进度（使用任务的progressID）
  useEffect(() => {
    if (!id || !asset || !asset.task_id) return;
    
    const progressId = `task_${asset.task_id}`;
    const interval = setInterval(async () => {
      try {
        const res = await api.get(`/api/progress/${progressId}`);
        if (res.data && (res.data.status === "running" || res.data.status === "completed" || res.data.status === "failed")) {
          // 只显示与敏感信息扫描相关的进度
          if (res.data.message && (res.data.message.includes("敏感信息") || res.data.message.includes("HTML") || res.data.message.includes("JS文件"))) {
            setSensitiveInfoProgress(res.data);
            // 如果已完成或失败，5秒后清除进度
            if (res.data.status === "completed" || res.data.status === "failed") {
              setTimeout(() => {
                setSensitiveInfoProgress(null);
              }, 5000);
            }
          } else {
            setSensitiveInfoProgress(null);
          }
        } else {
          setSensitiveInfoProgress(null);
        }
      } catch (error) {
        // 进度不存在，清除
        setSensitiveInfoProgress(null);
      }
    }, 2000); // 每2秒轮询一次
    
    return () => clearInterval(interval);
  }, [id, asset]);

  if (loading) {
    return (
      <div style={{ textAlign: "center", padding: 50 }}>
        <Spin size="large" />
      </div>
    );
  }

  if (!asset) {
    return <Empty description="资产不存在" />;
  }

  const latestSnapshot = snapshots[0]?.data || {};
  const raw = latestSnapshot.raw || latestSnapshot;
  const location = snapshots[0]?.data?.location;
  const components = snapshots[0]?.data?.components || [];
  const asn = raw.asn || raw.as_org || "-";
  const org = raw.org || raw.as_org || raw.company || "-";
  const country = raw.country || raw.country_name || "-";
  const city = raw.city || raw.province || "-";
  const os = raw.os || "-";
  const server = asset.tags?.server || raw.server || "-";
  const banner = asset.tags?.banner || raw.banner || "";
  const header = raw.header || "";
  const service = snapshots[0]?.data?.service;
  const certRaw = service?.cert || "";
  const certData = {
    subject: certRaw.match(/Subject: CN=(.*)/)?.[1] || "-",
    issuer: certRaw.match(/Issuer: (.*)/)?.[1] || "-",
    notBefore: certRaw.match(/Not Before: (.*) UTC/)?.[1] || "-",
    notAfter: certRaw.match(/Not After : (.*) UTC/)?.[1] || "-",
    fingerprint: certRaw.match(/Thumbprint SHA256: (.*)/)?.[1] || "-"
  };
  const fullResponse = service?.response || latestSnapshot.content_preview || "";
  const formattedHeaders = latestSnapshot.headers && typeof latestSnapshot.headers === "object"
  ? Object.entries(latestSnapshot.headers)
      .map(([key, value]) => `${key}: ${value}`)
      .join('\n')
  : "";
  const httpHeader = formattedHeaders || service?.http?.response_headers || fullResponse.split('\n\n')[0];
  const jarm = fullResponse.match(/JARM:(.*)/)?.[1];
  const cert = raw.cert || {};
  const locationDisplay = location ? (
    `${location.country_cn} · ${location.province_cn} · ${location.city_cn}`
  ) : (
    country || "未知位置"
  );
  const ispDisplay = location?.isp || "未知运营商";
  const sceneDisplay = location?.scene_cn;
  const isCDN =
    server.toLowerCase().includes("cloudflare") ||
    server.toLowerCase().includes("cdn") ||
    org.toLowerCase().includes("cloudflare");

  return (
    <div style={{ height: "calc(100vh - 112px)", minHeight: 0, display: "flex", flexDirection: "column", overflow: "hidden" }}>
      <div style={{ flex: "0 0 auto", marginBottom: 16, display: "flex", justifyContent: "space-between", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
        <Space>
          <Link to="/assets">
            <Button type="link" icon={<ArrowLeftOutlined />}>返回列表</Button>
          </Link>
          <Button size="small" onClick={handleRescan}>重新扫描</Button>
          <Button size="small" onClick={() => { setNoteDraft(asset.note ?? ""); setNoteOpen(true); }}>
            {asset.note ? "编辑备注" : "添加备注"}
          </Button>
          <Popconfirm
            title="确认删除该资产？"
            okText="删除"
            cancelText="取消"
            okButtonProps={{ danger: true }}
            onConfirm={handleDelete}
          >
            <Button danger size="small">删除资产</Button>
          </Popconfirm>
        </Space>
      </div>

      <div
        ref={layoutRef}
        className="asset-detail-layout"
        style={{
          flex: 1,
          minHeight: 0,
          display: "flex",
          overflow: "hidden",
          alignItems: "stretch",
        }}
      >
        {!leftCollapsed ? (
        <div style={{ width: leftPanelWidth, minWidth: leftPanelWidth, maxWidth: leftPanelWidth, height: "100%", overflow: "auto", paddingRight: 12, flex: "0 0 auto" }}>
          {asset.note && (
            <Card size="small" title="备注" style={{ marginBottom: 16 }} extra={<a onClick={() => { setNoteDraft(asset.note ?? ""); setNoteOpen(true); }}>编辑</a>}>
              <div style={{ whiteSpace: "pre-wrap", wordBreak: "break-word" }}>{asset.note}</div>
            </Card>
          )}
          {asset.screenshot_path && (
            <Card title="页面截图" style={{ marginBottom: 16 }}>
              <img
                src={`/api/assets/${asset.id}/screenshot`}
                alt="页面截图"
                style={{ width: "100%", height: "auto", maxHeight: 220, objectFit: "cover", borderRadius: 4, cursor: "pointer" }}
                onClick={() => window.open(`/api/assets/${asset.id}/screenshot`, "_blank")}
                onError={(e) => {
                  (e.target as HTMLImageElement).style.display = "none";
                }}
              />
            </Card>
          )}
          <Card title={latestSnapshot.title || asset.title || asset.domain || asset.ip || snapshot?.ip || "未命名资产"} style={{ marginBottom: 16 }}>
            {asset.title && (
              <Paragraph type="secondary" style={{ marginBottom: 12 }}>{asset.title}</Paragraph>
            )}
            <Descriptions column={1} bordered size="small">
              {(latestSnapshot.url || asset.ip || snapshot?.ip) && (
                <Descriptions.Item label="IP地址/URL">
                  {latestSnapshot.url ? (
                    <a href={latestSnapshot.url} target="_blank" rel="noreferrer">{latestSnapshot.url}</a>
                  ) : (
                    `${asset.ip || snapshot?.ip || "-"}:${asset.port || snapshot?.port || "-"}`
                  )}
                </Descriptions.Item>
              )}
              {(asset.domain || snapshot?.domain) && (
                <Descriptions.Item label="域名">
                  {asset.domain || snapshot?.domain}
                </Descriptions.Item>
              )}
              {(asset.domain || snapshot?.domain) && (
                <Descriptions.Item label="主机名">
                  {asset.domain || snapshot?.domain}
                </Descriptions.Item>
              )}
              {(asn || snapshot?.asn) && (
                <Descriptions.Item label="自治域编号">
                  <Space>
                    <Text>{asn || snapshot?.asn}</Text>
                    {location?.asname && <Tag color="orange">{location.asname}</Tag>}
                  </Space>
                </Descriptions.Item>
              )}
              {locationDisplay && locationDisplay !== "未知位置" && (
                <Descriptions.Item label="地理位置">
                  <Space direction="vertical" size={0}>
                    <Space>
                      <GlobalOutlined style={{ color: '#1890ff' }} />
                      <Text>{locationDisplay}</Text>
                      {sceneDisplay && <Tag color="blue">{sceneDisplay}</Tag>}
                    </Space>
                    {(ispDisplay || location?.gps) && (
                      <Text type="secondary" style={{ fontSize: '12px' }}>
                        {ispDisplay} {location?.gps ? `(${location.gps[0]}, ${location.gps[1]})` : ""}
                      </Text>
                    )}
                  </Space>
                </Descriptions.Item>
              )}
              {(components.length > 0 || (server && server !== "-")) && (
                <Descriptions.Item label="网站服务器">
                  <Space wrap size={[0, 8]}>
                    {components.length > 0 ? (
                      components.map((comp: any) => (
                        <Badge
                          key={comp.id}
                          count={comp.product_name_cn}
                          style={{ 
                            backgroundColor: '#108ee9',
                            color: '#fff',
                            cursor: 'default'
                          }}
                        />
                      ))
                    ) : (
                      <Text type="secondary">{server}</Text>
                    )}
                  </Space>
                </Descriptions.Item>
              )}
              {cert.subject?.cn && (
                <Descriptions.Item label="证书 CN">{cert.subject.cn}</Descriptions.Item>
              )}
              {(asset.first_seen_at || apiEndpoints[0]?.created_at) && (
                <Descriptions.Item label="首次发现">
                  {new Date(asset.first_seen_at || apiEndpoints[0].created_at).toLocaleString()}
                </Descriptions.Item>
              )}
              {(apiEndpoints[0]?.updated_at) && (
                <Descriptions.Item label="最后发现">
                  {new Date(apiEndpoints[0].updated_at).toLocaleString()}
                </Descriptions.Item>
              )}
            </Descriptions>
          </Card>

          <Card title="扫描状况概览" style={{ marginBottom: 16 }}>
            <Descriptions column={1} size="small">
              <Descriptions.Item label="API端点"><Badge count={apiEndpoints.length} showZero /></Descriptions.Item>
              <Descriptions.Item label="敏感信息"><Badge count={sensitiveInfos.length} showZero /></Descriptions.Item>
              <Descriptions.Item label="JS端点"><Badge count={jsEndpoints.length} showZero /></Descriptions.Item>
              <Descriptions.Item label="目录扫描"><Badge count={directoryScans.length} showZero /></Descriptions.Item>
              <Descriptions.Item label="指纹"><Badge count={fingerprints.length} showZero /></Descriptions.Item>
              <Descriptions.Item label="爬虫"><Badge count={spiderResults.length} showZero /></Descriptions.Item>
              <Descriptions.Item label="CORS"><Badge count={corsResults.length} showZero /></Descriptions.Item>
              <Descriptions.Item label="JS Source Map"><Badge count={jsSourceMaps.length} showZero /></Descriptions.Item>
            </Descriptions>
          </Card>
        </div>
        ) : null}
        <div
          style={{
            width: 18,
            minWidth: 18,
            maxWidth: 18,
            display: "flex",
            justifyContent: "center",
            alignItems: "center",
            minHeight: 0,
            height: "100%",
            flex: "0 0 auto",
            cursor: leftCollapsed ? "default" : "col-resize",
            position: "relative",
          }}
          onMouseDown={(event) => {
            if (leftCollapsed) return;
            event.preventDefault();
            setIsDraggingLeftPanel(true);
          }}
        >
          <div style={{ width: 1, height: "100%", background: "#e2e8f0" }} />
          <Button
            shape="circle"
            type="default"
            size="small"
            icon={leftCollapsed ? <RightOutlined /> : <LeftOutlined />}
            onClick={(event) => {
              event.stopPropagation();
              setLeftCollapsed((v) => !v);
            }}
            style={{
              position: "absolute",
              width: 22,
              height: 22,
              minWidth: 22,
              padding: 0,
              border: "1px solid #dbe3ee",
              background: "#ffffff",
            }}
          />
        </div>
        <div style={{ flex: 1, minWidth: 0, height: "100%", display: "flex", flexDirection: "column", overflow: "hidden", paddingLeft: 12 }}>
                  <Row gutter={16} style={{ minHeight: 0 }}>
        <Col xs={24} lg={24} style={{ height: "100%", display: "flex", flexDirection: "column" }}>
          <Card title="响应信息" style={{ marginBottom: 16 }}>
            <Tabs 
              activeKey={activeTab} 
              onChange={(key) => setActiveTab(key as string)} 
              size="small" 
              items={[
                {
                  key: "response",
                  label: <span><FileTextOutlined /> 端口响应</span>,
                  children: fullResponse ? (
                    <div style={{ position: 'relative' }}>
                      <Paragraph>
                        <pre style={{ background: "#f5f5f5", padding: 12, borderRadius: 4, fontSize: 11, maxHeight: 300, overflow: 'auto' }}>
                          {fullResponse}
                        </pre>
                      </Paragraph>
                      {jarm && <Tag color="magenta" style={{ marginTop: 8 }}>JARM: {jarm}</Tag>}
                    </div>
                  ) : (
                    <Empty description="暂无端口响应信息" />
                  ),
                },
                {
                  key: "cert",
                  label: <span><SafetyOutlined /> 证书详情</span>,
                  children: certRaw ? (
                    <Descriptions column={1} bordered size="small" layout="vertical">
                      <Descriptions.Item label="使用者 (Subject CN)">
                        <Text copyable strong>{certData.subject}</Text>
                      </Descriptions.Item>
                      <Descriptions.Item label="颁发者 (Issuer)">
                        <Text type="secondary">{certData.issuer}</Text>
                      </Descriptions.Item>
                      <Descriptions.Item label="有效期">
                        <Space direction="vertical" size={0}>
                          <Text>起: {certData.notBefore}</Text>
                          <Text>止: {certData.notAfter}</Text>
                        </Space>
                      </Descriptions.Item>
                      <Descriptions.Item label="SHA256 指纹">
                        <Text type="secondary" style={{ fontSize: 10 }}>{certData.fingerprint}</Text>
                      </Descriptions.Item>
                      <Descriptions.Item label="原始文本">
                        <Button size="small" onClick={() => {
                          Modal.info({ title: '完整证书内容', content: <pre style={{ fontSize: 10, maxHeight: "65vh", overflow: "auto", whiteSpace: "pre-wrap", wordBreak: "break-all" }}>{certRaw}</pre>, width: "min(920px, calc(100vw - 32px))" });
                        }}>查看完整证书</Button>
                      </Descriptions.Item>
                    </Descriptions>
                  ) : <Empty description="暂无证书信息" />,
                },
                {
                  key: "http",
                  label: <span><LinkOutlined /> HTTP 头</span>,
                  children: httpHeader ? (
                    <Paragraph>
                      <pre style={{ background: "#2d2d2d", color: "#ccc", padding: 12, borderRadius: 4, fontSize: 11 }}>
                        {httpHeader}
                      </pre>
                    </Paragraph>
                  ) : <Empty description="暂无 HTTP 响应头信息" />,
                },
              ]} 
            />
          </Card>
          <Card 
            title="扫描结果" 
            style={{ flex: 1, display: "flex", flexDirection: "column", minHeight: 0 }}
            styles={{ body: { flex: 1, overflow: "hidden", display: "flex", flexDirection: "column", padding: "0 16px" } }}
          >
            <Tabs
              defaultActiveKey="api"
              type="card"
              style={{ height: "100%", display: "flex", flexDirection: "column" }}
              // 这里的 className 确保 Antd 内部内容区能撑满高度
              className="custom-scan-tabs"
              items={[
                {
                  key: "api",
                  label: <>API端点 <Badge count={apiEndpoints.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      {/* 筛选区域 */}
                      <Space style={{ marginBottom: 12 }}>
                        <span>状态码：</span>
                        <Select
                          allowClear
                          placeholder="全部"
                          style={{ width: 120 }}
                          value={apiStatusFilter}
                          onChange={setApiStatusFilter}
                        >
                          <Select.Option value="2xx">2xx</Select.Option>
                          <Select.Option value="4xx">4xx</Select.Option>
                          <Select.Option value="5xx">5xx</Select.Option>
                        </Select>
                        <span>关键词：</span>
                        <input
                          style={{ width: 240, padding: 4, borderRadius: 4, border: "1px solid #d9d9d9" }}
                          placeholder="在 URL / 响应内容 中搜索"
                          value={apiKeyword}
                          onChange={(e) => setApiKeyword(e.target.value)}
                        />
                      </Space>
                      {(() => {
                        const filtered = apiEndpoints.filter((ep) => {
                          // 状态码筛选
                          if (apiStatusFilter) {
                            const code = ep.status_code ?? 0;
                            if (apiStatusFilter === "2xx" && (code < 200 || code >= 300)) return false;
                            if (apiStatusFilter === "4xx" && (code < 400 || code >= 500)) return false;
                            if (apiStatusFilter === "5xx" && code < 500) return false;
                          }
                          // 关键词筛选（URL / 标题 / 响应节选）
                          if (apiKeyword.trim()) {
                            const kw = apiKeyword.trim().toLowerCase();
                            const text =
                              (ep.url || "") +
                              " " +
                              (ep.title || "") +
                              " " +
                              (ep.response_preview || "");
                            if (!text.toLowerCase().includes(kw)) return false;
                          }
                          return true;
                        });
                        return filtered.length ? (
                          <Table
                            dataSource={filtered}
                            rowKey="id"
                            size="small"
                            pagination={{ pageSize: 20 }}
                            columns={[
                              {
                                title: "方法",
                                dataIndex: "method",
                                width: 80,
                                render: (m: string) => <Tag color="blue">{m}</Tag>,
                              },
                              {
                                title: "URL",
                                dataIndex: "url",
                                ellipsis: true,
                                render: (url: string) => (
                                  <a href={url} target="_blank" rel="noopener noreferrer">
                                    {url}
                                  </a>
                                ),
                              },
                              {
                                title: "状态码",
                                dataIndex: "status_code",
                                width: 90,
                                render: (code?: number) =>
                                  code != null ? (
                                    <Tag color={code === 200 ? "green" : code >= 400 ? "orange" : "blue"}>
                                      {code}
                                    </Tag>
                                  ) : (
                                    "-"
                                  ),
                              },
                              {
                                title: "长度",
                                dataIndex: "response_length",
                                width: 90,
                                sorter: (a: APIEndpoint, b: APIEndpoint) =>
                                  (a.response_length ?? -1) - (b.response_length ?? -1),
                                sortDirections: ["descend", "ascend"],
                                render: (n?: number) => n ?? "-",
                              },
                              {
                                title: "响应节选",
                                dataIndex: "response_preview",
                                ellipsis: true,
                                render: (text?: string) =>
                                  text
                                    ? text.length > 80
                                      ? text.slice(0, 80) + "..."
                                      : text
                                    : "-",
                              },
                            ]}
                          />
                        ) : (
                          <Empty description="暂无匹配的 API 端点" />
                        );
                      })()}
                    </div>
                  ),
                },
                {
                  key: "sensitive",
                  label: <>敏感信息 <Badge count={sensitiveInfos.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      {sensitiveInfoProgress && (
                        <div style={{ marginBottom: 16 }}><Progress percent={Math.round((sensitiveInfoProgress.current / (sensitiveInfoProgress.total || 1)) * 100)} size="small" /></div>
                      )}
                      {sensitiveInfos.length > 0 ? sensitiveInfos.map(info => (
                        <Card key={info.id} size="small" style={{ marginBottom: 12, borderLeft: "4px solid #ff4d4f" }} 
                          title={<Space><Tag color="red">{info.info_type.toUpperCase()}</Tag><Text strong>{info.field_name || "未知字段"}</Text></Space>}
                          extra={<Text type="secondary" style={{ fontSize: 12 }}>ID: {info.id}</Text>}
                        >
                          <Descriptions column={1} size="small" layout="horizontal">
                            <Descriptions.Item label={<><CodeOutlined /> 匹配内容</>}>
                              <Text code style={{ wordBreak: "break-all", color: "#cf1322", background: "#fff1f0" }}>{info.value || "null"}</Text>
                            </Descriptions.Item>
                            {info.file_path && (
                              <Descriptions.Item label={<><FileSearchOutlined /> 来源文件</>}>
                                <Tooltip title={info.file_path}>
                                  <a href={info.file_path} target="_blank" rel="noreferrer" style={{ wordBreak: "break-all" }}>{info.file_path}</a>
                                </Tooltip>
                              </Descriptions.Item>
                            )}
                            <Descriptions.Item label="发现详情">
                              <Space split={<Divider type="vertical" />}>
                                <span>行号: <Text strong>{info.line_number || "0"}</Text></span>
                                <span>时间: {new Date(info.created_at).toLocaleString()}</span>
                              </Space>
                            </Descriptions.Item>
                          </Descriptions>
                        </Card>
                      )) : <Empty />}
                    </div>
                  )
                },
                {
                  key: "js",
                  label: <>JS端点 <Badge count={jsEndpoints.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      {jsIntel ? (
                        <Alert
                          type="info"
                          showIcon
                          style={{ marginBottom: 12 }}
                          message={`JS静态研判：端点 ${jsIntel.total_endpoints}，含参数 ${jsIntel.with_parameters}，需复核 ${jsIntel.review_required}`}
                          description={`鉴权线索 ${jsIntel.auth_related}，高风险暴露面 ${jsIntel.high_risk_surface}`}
                        />
                      ) : null}
                      {jsIntel?.items?.length ? (
                        <Table
                          dataSource={jsIntel.items}
                          rowKey="id"
                          size="small"
                          pagination={{ pageSize: 20 }}
                          columns={[
                            {
                              title: "方法",
                              dataIndex: "method",
                              width: 90,
                              render: (value: string) => <Tag color="blue">{value || "GET"}</Tag>,
                            },
                            {
                              title: "URL",
                              dataIndex: "url",
                              ellipsis: true,
                            },
                            {
                              title: "参数",
                              dataIndex: "parameters",
                              render: (value?: string[]) => value?.length ? value.join(", ") : "-",
                            },
                            {
                              title: "鉴权线索",
                              dataIndex: "auth_indicators",
                              render: (value?: string[]) => value?.length ? value.join(", ") : "-",
                            },
                            {
                              title: "风险标签",
                              dataIndex: "risk_tags",
                              render: (value?: string[]) => value?.length ? value.map((item) => <Tag key={item} color="orange">{item}</Tag>) : "-",
                            },
                            {
                              title: "定位",
                              key: "location",
                              width: 100,
                              render: (_, row: any) => row.line_number ? `L${row.line_number}` : "-",
                            },
                          ]}
                          expandable={{
                            expandedRowRender: (row: any) => (
                              <Space direction="vertical" size={6} style={{ width: "100%" }}>
                                {row.source ? <Typography.Text type="secondary">来源: {row.source}</Typography.Text> : null}
                                {row.header_keys?.length ? <Typography.Text type="secondary">Headers: {row.header_keys.join(", ")}</Typography.Text> : null}
                                {row.context ? <Typography.Text code>{row.context}</Typography.Text> : null}
                              </Space>
                            ),
                          }}
                        />
                      ) : jsEndpoints.length ? (
                        <Table
                          dataSource={jsEndpoints}
                          rowKey="id"
                          size="small"
                          pagination={{ pageSize: 20 }}
                          columns={[
                            { title: "方法", dataIndex: "method", width: 90, render: (value: string) => <Tag color="blue">{value || "GET"}</Tag> },
                            { title: "URL", dataIndex: "url", ellipsis: true },
                            { title: "参数", dataIndex: "parameters", render: (value?: Record<string, unknown>) => Array.isArray((value as any)?.items) ? (value as any).items.join(", ") : "-" },
                          ]}
                        />
                      ) : (
                        <Empty description="暂无 JS 端点数据" />
                      )}
                    </div>
                  )
                },
                {
                  key: "directory",
                  label: <>目录扫描 <Badge count={directoryScans.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      <Space style={{ marginBottom: 12 }}>
                        <span>状态码：</span>
                        <Select value={directoryScanFilter} onChange={setDirectoryScanFilter} style={{ width: 120 }}
                          options={[{ value: "all", label: "全部" }, ...Array.from(new Set(directoryScans.map((s) => s.status_code ?? s.status))).filter(Boolean).sort().map((c) => ({ value: String(c), label: String(c) }))]} />
                        <Text type="secondary">内置常见路径字典,限速探测,仅记录状态码/长度/标题</Text>
                      </Space>
                      <Table
                        dataSource={directoryScans.filter(s => directoryScanFilter === "all" || (s.status_code ?? s.status) === parseInt(directoryScanFilter))}
                        rowKey="id" size="small" pagination={{ pageSize: 20 }} locale={{ emptyText: <Empty description="未发现可访问路径(创建任务时开启「目录探测」)" /> }}
                        columns={[
                          { title: "URL", dataIndex: "url", ellipsis: true, render: (v: string) => <a href={v} target="_blank" rel="noreferrer noopener">{v}</a> },
                          { title: "状态码", dataIndex: "status_code", width: 90, render: (v, r) => { const c = v ?? r.status; return <Tag color={c < 300 ? "green" : c < 400 ? "blue" : "orange"}>{c}</Tag>; } },
                          { title: "长度", dataIndex: "response_length", width: 90 },
                          { title: "标题", dataIndex: "title", ellipsis: true, render: (v) => v || "-" },
                          { title: "类型", dataIndex: "content_type", width: 180, ellipsis: true, render: (v) => v || "-" },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "spider",
                  label: <>爬虫 <Badge count={spiderResults.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>同源爬取,最多 2 层 / 30 页,不跟随外部链接</Text>
                      <Table
                        dataSource={spiderResults} rowKey="id" size="small" pagination={{ pageSize: 20 }}
                        locale={{ emptyText: <Empty description="暂无爬虫数据(创建任务时开启「同源爬虫」)" /> }}
                        columns={[
                          { title: "URL", dataIndex: "url", ellipsis: true, render: (v: string) => <a href={v} target="_blank" rel="noreferrer noopener">{v}</a> },
                          { title: "状态码", dataIndex: "status_code", width: 90, render: (v) => <Tag color={v < 300 ? "green" : v < 400 ? "blue" : "orange"}>{v}</Tag> },
                          { title: "深度", dataIndex: "depth", width: 70 },
                          { title: "长度", dataIndex: "response_length", width: 90 },
                          { title: "标题", dataIndex: "title", ellipsis: true, render: (v) => v || "-" },
                          { title: "类型", dataIndex: "content_type", width: 180, ellipsis: true, render: (v) => v || "-" },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "cors",
                  label: <>CORS <Badge count={corsResults.filter((c) => c.is_vulnerable).length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>发送带外部 Origin 与 null Origin 的 GET 请求,只检查响应头</Text>
                      <Table
                        dataSource={corsResults} rowKey="id" size="small" pagination={false}
                        locale={{ emptyText: <Empty description="暂无 CORS 检查数据" /> }}
                        expandable={{ expandedRowRender: (r) => r.vulnerability_reason || "未返回 CORS 头,浏览器默认同源策略生效", rowExpandable: () => true }}
                        columns={[
                          { title: "请求 Origin", dataIndex: "origin", width: 260, ellipsis: true },
                          { title: "Allow-Origin", dataIndex: "access_control_allow_origin", ellipsis: true, render: (v) => v || <Text type="secondary">未返回</Text> },
                          { title: "Allow-Credentials", dataIndex: "access_control_allow_credentials", width: 140, render: (v) => v || "-" },
                          { title: "Allow-Methods", dataIndex: "access_control_allow_methods", ellipsis: true, render: (v) => v || "-" },
                          { title: "结论", dataIndex: "is_vulnerable", width: 120, render: (v, r) => v ? <Tag color={r.severity === "中" ? "orange" : "gold"}>配置不当{r.severity ? ` · ${r.severity}` : ""}</Tag> : <Tag color="green">正常</Tag> },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "sourcemap",
                  label: <>Source Map <Badge count={jsSourceMaps.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>检查同源 JS 的 SourceMap 响应头、sourceMappingURL 注释与 .map 后缀,仅列出源文件名,不还原源码</Text>
                      <Table
                        dataSource={jsSourceMaps} rowKey="id" size="small" pagination={false}
                        locale={{ emptyText: <Empty description="未发现可访问的 Source Map" /> }}
                        expandable={{ expandedRowRender: (r) => <div>{(r.sources || []).map((s) => <Tag key={s} style={{ marginBottom: 4 }}>{s}</Tag>)}{(r.source_count || 0) > (r.sources || []).length && <Text type="secondary">… 共 {r.source_count} 个</Text>}</div>, rowExpandable: (r) => (r.sources || []).length > 0 }}
                        columns={[
                          { title: "Map URL", dataIndex: "url", ellipsis: true },
                          { title: "来源 JS", dataIndex: "source_js_url", ellipsis: true },
                          { title: "发现方式", dataIndex: "via", width: 110, render: (v) => ({ header: "响应头", comment: "注释", suffix: ".map 后缀" } as Record<string, string>)[v as string] || v || "-" },
                          { title: "源文件数", dataIndex: "source_count", width: 100 },
                          { title: "大小", dataIndex: "response_length", width: 100 },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "fingerprint",
                  label: <>指纹 <Badge count={fingerprints.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      {fingerprints.length === 0 && <Empty description="暂无指纹数据" />}
                      {fingerprints.map(fp => (
                        <Card key={fp.id} size="small" style={{ marginBottom: 8 }}>
                          <Tag color="purple">{fp.name}</Tag> {fp.product}
                        </Card>
                      ))}
                    </div>
                  )
                },
                {
                  key: "changes",
                  label: <>变更 <Badge count={changes.length} size="small" /></>,
                  children: (
                    <div style={{ height: "100%", overflowY: "auto", paddingTop: 16 }}>
                      <Timeline>
                        {changes.map(c => {
                          const color = { new_port: "green", offline: "red", online: "cyan", title_change: "orange" }[c.change_type] ?? "blue";
                          const d = c.diff ? Object.values(c.diff)[0] : undefined;
                          return (
                            <Timeline.Item key={c.id} color={color}>
                              <Space size={6} wrap>
                                <Text type="secondary">{new Date(c.created_at).toLocaleString("zh-CN", { hour12: false })}</Text>
                                <Tag color={color}>{c.label ?? c.change_type}</Tag>
                                {c.port ? <Text code>{c.ip}:{c.port}</Text> : null}
                                {d && (d.old != null && d.old !== "" ? <span><Text delete type="secondary">{String(d.old)}</Text> → {String(d.new ?? "")}</span> : <span>{String(d.new ?? "")}</span>)}
                                {c.task_id ? <a onClick={() => navigate(`/tasks/${c.task_id}`)}>任务 #{c.task_id}</a> : null}
                              </Space>
                            </Timeline.Item>
                          );
                        })}
                      </Timeline>
                    </div>
                  )
                }
              ].filter((t) => !(t.key === "changes" && changes.length === 0))}
            />
          </Card>
        </Col>
                  </Row>
        </div>
      </div>
      <Modal
        title="资产备注"
        open={noteOpen}
        onCancel={() => setNoteOpen(false)}
        onOk={() => void saveNote()}
        confirmLoading={noteSaving}
        okText="保存"
        cancelText="取消"
        destroyOnHidden
      >
        <Input.TextArea rows={6} value={noteDraft} onChange={(e) => setNoteDraft(e.target.value)} maxLength={2000} showCount placeholder="例如:负责人、用途、处置进度" autoFocus />
      </Modal>
    </div>
  );
}

export default AssetDetailPage;
