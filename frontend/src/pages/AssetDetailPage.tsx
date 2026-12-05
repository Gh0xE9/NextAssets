import { reportError } from "../api/client";
import { listAssetVulns } from "../api/product";
import { useEffect, useRef, useState } from "react";
import { useParams, Link, useNavigate, useSearchParams } from "react-router-dom";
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
  Divider,
  Timeline,
  Alert,
  Badge,
  message,
  Table,
  Select,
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
  ReloadOutlined,
  EditOutlined,
  DeleteOutlined,
} from "@ant-design/icons";
import { APIEndpoint, AssetSnapshot, ChangeLog, CORSResult, DirectoryScan, Fingerprint, JSEndpoint, JSIntelSummary, JSSourceMap, SensitiveInfo, SnapshotData, SpiderResult } from "../api/types";
import { usePerm } from "../hooks/usePerm";
import { $t, $td } from "../i18n";
import { formatDateTime } from "../utils/format";
import EllipsisText from "../components/EllipsisText";
const { Text, Paragraph } = Typography;

function safeHttpUrl(url?: string | null): string | null {
  if (!url) return null;
  const trimmed = url.trim();
  return /^https?:\/\//i.test(trimmed) ? trimmed : null;
}

type AssetDetailResponse = {
  asset: Asset;
  api_endpoints?: APIEndpoint[];
  sensitive_infos?: SensitiveInfo[];
  api_endpoint_count?: number;
  sensitive_info_count?: number;
};

const SCAN_TABS = ["api", "sensitive", "vulns", "js", "directory", "spider", "cors", "sourcemap", "fingerprint", "changes"];

function AssetDetailPage() {
  const perm = usePerm();
  const params = useParams();
  const id = Number(params.id);
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const urlTab = searchParams.get("tab") || "";
  const scanTab = SCAN_TABS.includes(urlTab) ? urlTab : "api";
  const setScanTab = (next: string) => setSearchParams({ tab: next }, { replace: true });

  const [asset, setAsset] = useState<Asset | null>(null);
  const [noteOpen, setNoteOpen] = useState(false);
  const [noteDraft, setNoteDraft] = useState("");
  const [noteSaving, setNoteSaving] = useState(false);
  const [vulns, setVulns] = useState<Array<{ id: number; name: string; description: string; risk: string; status: number }>>([]);


  async function saveNote() {
    if (!asset) return;
    try {
      setNoteSaving(true);
      const res = await api.put<{ note: string }>(`/api/assets/${asset.id}/note`, { note: noteDraft.trim() });
      setAsset({ ...asset, note: res.data.note });
      setNoteOpen(false);
      message.success($t("备注已保存"));
    } catch (e) {
      reportError(e, $t("保存备注失败"));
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
  const [apiStatusFilter, setApiStatusFilter] = useState<string[]>([]);
  const [apiKeyword, setApiKeyword] = useState<string>("");
  const [directoryScanFilter, setDirectoryScanFilter] = useState<string[]>([]);
  const [leftCollapsed, setLeftCollapsed] = useState(false);
  const [leftPanelWidth, setLeftPanelWidth] = useState(320);
  const [isDraggingLeftPanel, setIsDraggingLeftPanel] = useState(false);
  const layoutRef = useRef<HTMLDivElement | null>(null);
  const snapshot: SnapshotData | null = snapshots.length > 0 ? snapshots[0].data : null;

  async function load() {
    if (!Number.isFinite(id) || id <= 0) {
      setAsset(null);
      setLoading(false);
      return;
    }
    try {
      setLoading(true);
      const [assetRes, changesRes, apiEndpointsRes, jsEndpointsRes, jsIntelRes, sensitiveInfosRes, directoryScansRes, fingerprintsRes, spiderResultsRes, corsRes, jsSourceMapsRes] = await Promise.all([
        api.get<AssetDetailResponse>(`/api/assets/${id}`),
        api.get<ChangeLog[]>(`/api/assets/${id}/changes`).catch(() => ({ data: [] })),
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
      try {
        const vr = await listAssetVulns(id);
        setVulns(vr.data.list || []);
      } catch {
        setVulns([]);
      }

      setChanges(Array.isArray(changesRes.data) ? changesRes.data : []);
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
        const snapshotsRes = await api
          .get<AssetSnapshot[]>(`/api/assets/${id}/snapshots`)
          .catch(() => ({ data: [] }));
        setSnapshots(snapshotsRes.data || []);
      }
    } catch (error) {
      console.error($t("加载资产详情失败:"), error);
    } finally {
      setLoading(false);
    }
  }

  useEffect(() => {
    void load();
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
      message.success($t("资产已删除"));
      navigate("/assets");
    } catch (e: any) {
      reportError(e, $t("删除失败"));
    }
  }

  async function handleRescan() {
    try {
      await api.post(`/api/assets/${id}/rescan`);
      message.success($t("已提交重新扫描任务"));
    } catch (e: any) {
      reportError(e, $t("重新扫描失败"));
    }
  }

  if (loading) {
    return (
      <div className="page-fill page-center">
        <Spin size="large" />
      </div>
    );
  }

  if (!asset) {
    return (
      <div className="page-fill page-center">
        <Empty description={$t("资产不存在")} />
      </div>
    );
  }

  const latestSnapshot = snapshots[0]?.data || {};
  const raw = latestSnapshot.raw || latestSnapshot;
  const location = snapshots[0]?.data?.location;
  const components = snapshots[0]?.data?.components || [];
  const asn = raw.asn || raw.as_org || "-";
  const country = raw.country || raw.country_name || "-";
  const server = String(asset.tags?.server || raw.server || "-");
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
    country || $t("未知位置")
  );
  const ispDisplay = location?.isp || $t("未知运营商");
  const sceneDisplay = location?.scene_cn;
  const safeLatestUrl = safeHttpUrl(latestSnapshot.url);

  return (
    <div className="page-fill asset-detail-page">
      <div className="page-toolbar asset-detail-toolbar">
        <div className="asset-detail-toolbar-title">
          <Link to="/assets">
            <Button icon={<ArrowLeftOutlined />}>{$t("返回列表")}</Button>
          </Link>
          <span className="asset-detail-toolbar-host" title={asset.domain || asset.ip || ""}>
            {asset.domain || asset.ip || ""}
            {asset.port ? `:${asset.port}` : ""}
          </span>
        </div>
        {perm.canWrite && (
          <Space size={8} wrap>
            <Button icon={<ReloadOutlined />} onClick={handleRescan}>{$t("重新扫描")}</Button>
            <Button icon={<EditOutlined />} onClick={() => { setNoteDraft(asset.note ?? ""); setNoteOpen(true); }}>
              {asset.note ? $t("编辑备注") : $t("添加备注")}
            </Button>
            <Popconfirm
              title={$t("确认删除该资产？")}
              okText={$t("删除")}
              cancelText={$t("取消")}
              okButtonProps={{ danger: true }}
              onConfirm={handleDelete}
            >
              <Button danger icon={<DeleteOutlined />}>{$t("删除资产")}</Button>
            </Popconfirm>
          </Space>
        )}
      </div>

      <div
        ref={layoutRef}
        className="asset-detail-layout"
      >
        {!leftCollapsed ? (
        <div className="asset-detail-left" style={{ width: leftPanelWidth, minWidth: leftPanelWidth, maxWidth: leftPanelWidth }}>
          {asset.note && (
            <Card
              size="small"
              title={$t("备注")}
              style={{ marginBottom: 16 }}
              extra={perm.canWrite ? <a onClick={() => { setNoteDraft(asset.note ?? ""); setNoteOpen(true); }}>{$t("编辑")}</a> : undefined}
            >
              <div style={{ whiteSpace: "pre-wrap", wordBreak: "break-word" }}>{asset.note}</div>
            </Card>
          )}
          {asset.screenshot_path && (
            <Card title={$t("页面截图")} style={{ marginBottom: 16 }}>
              <img
                src={`/api/assets/${asset.id}/screenshot`}
                alt={$t("页面截图")}
                style={{ width: "100%", height: "auto", maxHeight: 220, objectFit: "cover", borderRadius: 6, cursor: "pointer" }}
                onClick={() => window.open(`/api/assets/${asset.id}/screenshot`, "_blank", "noopener,noreferrer")}
                onError={(e) => {
                  (e.target as HTMLImageElement).style.display = "none";
                }}
              />
            </Card>
          )}
          <Card title={latestSnapshot.title || asset.title || asset.domain || asset.ip || snapshot?.ip || $t("未命名资产")} style={{ marginBottom: 16 }}>
            {asset.title && (
              <Paragraph type="secondary" style={{ marginBottom: 12 }}>{asset.title}</Paragraph>
            )}
            <Descriptions column={1} bordered size="small">
              {(latestSnapshot.url || asset.ip || snapshot?.ip) && (
                <Descriptions.Item label={$t("IP地址/URL")}>
                  {safeLatestUrl ? (
                    <a href={safeLatestUrl} target="_blank" rel="noopener noreferrer">{safeLatestUrl}</a>
                  ) : latestSnapshot.url ? (
                    <Text code>{latestSnapshot.url}</Text>
                  ) : (
                    `${asset.ip || snapshot?.ip || "-"}:${asset.port || snapshot?.port || "-"}`
                  )}
                </Descriptions.Item>
              )}
              {(asset.domain || snapshot?.domain) && (
                <Descriptions.Item label={$t("域名")}>
                  {asset.domain || snapshot?.domain}
                </Descriptions.Item>
              )}
              {(asn || snapshot?.asn) && (
                <Descriptions.Item label={$t("自治域编号")}>
                  <Space>
                    <Text>{asn || snapshot?.asn}</Text>
                    {location?.asname && <Tag color="orange">{location.asname}</Tag>}
                  </Space>
                </Descriptions.Item>
              )}
              {locationDisplay && locationDisplay !== $t("未知位置") && (
                <Descriptions.Item label={$t("地理位置")}>
                  <Space orientation="vertical" size={0}>
                    <Space>
                      <GlobalOutlined style={{ color: "var(--na-primary)" }} />
                      <Text>{locationDisplay}</Text>
                      {sceneDisplay && <Tag color="blue">{sceneDisplay}</Tag>}
                    </Space>
                    {(ispDisplay || location?.gps) && (
                      <Text type="secondary" style={{ fontSize: "12px" }}>
                        {ispDisplay} {location?.gps ? `(${location.gps[0]}, ${location.gps[1]})` : ""}
                      </Text>
                    )}
                  </Space>
                </Descriptions.Item>
              )}
              {(components.length > 0 || (server && server !== "-")) && (
                <Descriptions.Item label={$t("网站服务器")}>
                  <Space wrap size={[4, 6]}>
                    {components.length > 0 ? (
                      components.map((comp: any) => (
                        <Tag key={comp.id} color="blue" style={{ marginInlineEnd: 0 }}>
                          {comp.product_name_cn}
                        </Tag>
                      ))
                    ) : (
                      <Text type="secondary">{server}</Text>
                    )}
                  </Space>
                </Descriptions.Item>
              )}
              {cert.subject?.cn && (
                <Descriptions.Item label={$t("证书 CN")}>{cert.subject.cn}</Descriptions.Item>
              )}
              {(asset.first_seen_at || apiEndpoints[0]?.created_at) && (
                <Descriptions.Item label={$t("首次发现")}>
                  {formatDateTime(asset.first_seen_at || apiEndpoints[0].created_at)}
                </Descriptions.Item>
              )}
              {(apiEndpoints[0]?.updated_at) && (
                <Descriptions.Item label={$t("最后发现")}>
                  {formatDateTime(apiEndpoints[0].updated_at)}
                </Descriptions.Item>
              )}
            </Descriptions>
          </Card>

          <Card title={$t("扫描状况概览")} className="page-fill-card">
            <div className="scan-overview-list">
              {[
                { key: "api", label: $t("API端点"), count: apiEndpoints.length },
                { key: "sensitive", label: $t("敏感信息"), count: sensitiveInfos.length },
                { key: "vulns", label: $t("漏洞"), count: vulns.length },
                { key: "js", label: $t("JS端点"), count: jsEndpoints.length },
                { key: "directory", label: $t("目录扫描"), count: directoryScans.length },
                { key: "fingerprint", label: $t("指纹"), count: fingerprints.length },
                { key: "spider", label: $t("爬虫"), count: spiderResults.length },
                { key: "cors", label: "CORS", count: corsResults.length },
                { key: "sourcemap", label: "JS Source Map", count: jsSourceMaps.length },
                ...(changes.length > 0 ? [{ key: "changes", label: $t("变更"), count: changes.length }] : []),
              ].map((item) => {
                const corsVulnerable = item.key === "cors" && corsResults.some((c) => c.is_vulnerable);
                const corsOk = item.key === "cors" && item.count > 0 && !corsVulnerable;
                const danger = (item.key === "vulns" || item.key === "sensitive") && item.count > 0;
                const color = item.count === 0 ? "#94a3b8" : corsOk ? "#10b981" : corsVulnerable || danger ? "#ef4444" : "#3b82f6";
                const active = scanTab === item.key;
                return (
                  <div
                    key={item.key}
                    className={`scan-overview-item${active ? " is-active" : ""}`}
                    style={{
                      cursor: "pointer",
                      background: active ? "var(--na-primary-soft)" : undefined,
                      borderColor: active ? "var(--na-primary)" : undefined,
                    }}
                    onClick={() => setScanTab(item.key)}
                  >
                    <span className="scan-overview-label">{item.label}</span>
                    <Badge count={item.count} showZero overflowCount={999} color={color} />
                  </div>
                );
              })}
            </div>
          </Card>
        </div>
        ) : null}
        <div
          className="asset-detail-resizer"
          style={{ cursor: leftCollapsed ? "default" : "col-resize" }}
          onMouseDown={(event) => {
            if (leftCollapsed) return;
            event.preventDefault();
            setIsDraggingLeftPanel(true);
          }}
        >
          <div className="asset-detail-resizer-line" />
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
              border: "1px solid var(--na-border)",
              background: "var(--na-bg-card)",
            }}
          />
        </div>
        <div className="asset-detail-right">
          <Card title={$t("响应信息")} className="asset-response-card">
            <Tabs
              activeKey={activeTab}
              onChange={(key) => setActiveTab(key as string)}
              size="small"
              items={[
                {
                  key: "response",
                  label: <span><FileTextOutlined /> {$t("端口响应")}</span>,
                  children: fullResponse ? (
                    <div style={{ position: "relative" }}>
                      <Paragraph>
                        <pre className="na-code-pre" style={{ maxHeight: 280, overflow: "auto", fontSize: 12 }}>
                          {fullResponse}
                        </pre>
                      </Paragraph>
                      {jarm && <Tag color="magenta" style={{ marginTop: 8 }}>JARM: {jarm}</Tag>}
                    </div>
                  ) : (
                    <Empty description={$t("暂无端口响应信息")} />
                  ),
                },
                {
                  key: "cert",
                  label: <span><SafetyOutlined /> {$t("证书详情")}</span>,
                  children: certRaw ? (
                    <Descriptions column={1} bordered size="small" layout="vertical">
                      <Descriptions.Item label={$t("使用者 (Subject CN)")}>
                        <Text copyable strong>{certData.subject}</Text>
                      </Descriptions.Item>
                      <Descriptions.Item label={$t("颁发者 (Issuer)")}>
                        <Text type="secondary">{certData.issuer}</Text>
                      </Descriptions.Item>
                      <Descriptions.Item label={$t("有效期")}>
                        <Space orientation="vertical" size={0}>
                          <Text>{$t("起:")} {certData.notBefore}</Text>
                          <Text>{$t("止:")} {certData.notAfter}</Text>
                        </Space>
                      </Descriptions.Item>
                      <Descriptions.Item label={$t("SHA256 指纹")}>
                        <Text type="secondary" style={{ fontSize: 11, fontFamily: "var(--na-font-mono)" }}>{certData.fingerprint}</Text>
                      </Descriptions.Item>
                      <Descriptions.Item label={$t("原始文本")}>
                        <Button size="small" onClick={() => {
                          Modal.info({ title: $t("完整证书内容"), content: <pre className="na-code-pre" style={{ fontSize: 11, maxHeight: "65vh", overflow: "auto", whiteSpace: "pre-wrap", wordBreak: "break-all" }}>{certRaw}</pre>, width: "min(920px, calc(100vw - 32px))" });
                        }}>{$t("查看完整证书")}</Button>
                      </Descriptions.Item>
                    </Descriptions>
                  ) : <Empty description={$t("暂无证书信息")} />,
                },
                {
                  key: "http",
                  label: <span><LinkOutlined /> {$t("HTTP 头")}</span>,
                  children: httpHeader ? (
                    <Paragraph>
                      <pre className="na-code-pre" style={{ maxHeight: 280, overflow: "auto", fontSize: 12 }}>
                        {httpHeader}
                      </pre>
                    </Paragraph>
                  ) : <Empty description={$t("暂无 HTTP 响应头信息")} />,
                },
              ]}
            />
          </Card>
          <Card
            title={$t("扫描结果")}
            className="page-fill-card asset-scan-card"
            styles={{ body: { padding: "0 24px 20px", overflow: "hidden", display: "flex", flexDirection: "column" } }}
          >
            <Tabs
              activeKey={scanTab}
              onChange={setScanTab}
              type="card"
              className="custom-scan-tabs fill-tabs"
              items={[
                {
                  key: "api",
                  label: <>{$t("API端点")} <Badge count={apiEndpoints.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      {}
                      <Space size={8} wrap className="scan-filter-bar">
                        <span>{$t("状态码：")}</span>
                        <Select
                          mode="multiple"
                          allowClear
                          maxTagCount="responsive"
                          placeholder={$t("全部")}
                          style={{ minWidth: 160 }}
                          value={apiStatusFilter}
                          onChange={setApiStatusFilter}
                          options={[{ value: "2xx", label: "2xx" }, { value: "4xx", label: "4xx" }, { value: "5xx", label: "5xx" }]}
                        />
                        <span>{$t("关键词：")}</span>
                        <Input
                          allowClear
                          style={{ width: 260 }}
                          placeholder={$t("在 URL / 响应内容 中搜索")}
                          value={apiKeyword}
                          onChange={(e) => setApiKeyword(e.target.value)}
                        />
                      </Space>
                      {(() => {
                        const filtered = apiEndpoints.filter((ep) => {
                          
                          if (apiStatusFilter.length) {
                            const code = ep.status_code ?? 0;
                            const hit = apiStatusFilter.some((f) =>
                              (f === "2xx" && code >= 200 && code < 300) ||
                              (f === "4xx" && code >= 400 && code < 500) ||
                              (f === "5xx" && code >= 500)
                            );
                            if (!hit) return false;
                          }
                          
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
                                title: $t("方法"),
                                dataIndex: "method",
                                width: 80,
                                render: (m: string) => <Tag color="blue">{m}</Tag>,
                              },
                              {
                                title: "URL",
                                dataIndex: "url",
                                ellipsis: true,
                                render: (url: string) => {
                                  const safe = safeHttpUrl(url);
                                  return safe ? (
                                    <a href={safe} target="_blank" rel="noopener noreferrer">{url}</a>
                                  ) : (
                                    <span>{url}</span>
                                  );
                                },
                              },
                              {
                                title: $t("状态码"),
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
                                title: $t("长度"),
                                dataIndex: "response_length",
                                width: 90,
                                sorter: (a: APIEndpoint, b: APIEndpoint) =>
                                  (a.response_length ?? -1) - (b.response_length ?? -1),
                                sortDirections: ["descend", "ascend"],
                                render: (n?: number) => n ?? "-",
                              },
                              {
                                title: $t("响应节选"),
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
                          <Empty description={$t("暂无匹配的 API 端点")} />
                        );
                      })()}
                    </div>
                  ),
                },
                {
                  key: "sensitive",
                  label: <>{$t("敏感信息")} <Badge count={sensitiveInfos.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      {sensitiveInfos.length > 0 ? sensitiveInfos.map(info => {
                        const safeFileUrl = safeHttpUrl(info.file_path);
                        return (
                        <Card key={info.id} size="small" style={{ marginBottom: 12, borderLeft: "4px solid #ef4444" }}
                          title={<Space><Tag color="red">{info.info_type.toUpperCase()}</Tag><Text strong>{info.field_name || $t("未知字段")}</Text></Space>}
                          extra={<Text type="secondary" style={{ fontSize: 12 }}>ID: {info.id}</Text>}
                        >
                          <Descriptions column={1} size="small" layout="horizontal">
                            <Descriptions.Item label={<><CodeOutlined /> {$t("匹配内容")}</>}>
                              <Text code type="danger" style={{ wordBreak: "break-all" }}>{info.value || "null"}</Text>
                            </Descriptions.Item>
                            {info.file_path && (
                              <Descriptions.Item label={<><FileSearchOutlined /> {$t("来源文件")}</>}>
                                <Tooltip title={info.file_path}>
                                  {safeFileUrl ? (
                                    <a href={safeFileUrl} target="_blank" rel="noopener noreferrer" style={{ wordBreak: "break-all" }}>{info.file_path}</a>
                                  ) : (
                                    <Text code style={{ wordBreak: "break-all" }}>{info.file_path}</Text>
                                  )}
                                </Tooltip>
                              </Descriptions.Item>
                            )}
                            <Descriptions.Item label={$t("发现详情")}>
                              <Space separator={<Divider orientation="vertical" />}>
                                <span>{$t("行号:")} <Text strong>{info.line_number || "0"}</Text></span>
                                <span>{$t("时间:")} {formatDateTime(info.created_at)}</span>
                              </Space>
                            </Descriptions.Item>
                          </Descriptions>
                        </Card>
                        );
                      }) : <Empty />}
                    </div>
                  )
                },
                {
                  key: "vulns",
                  label: <>{$t("漏洞")} <Badge count={vulns.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      {vulns.length ? (
                        <Table
                          rowKey="id"
                          dataSource={vulns}
                          pagination={{ pageSize: 20, hideOnSinglePage: true }}
                          columns={[
                            { title: $t("名称"), dataIndex: "name", ellipsis: true, render: (v: string) => <EllipsisText value={v} /> },
                            { title: $t("风险"), dataIndex: "risk", width: 100, render: (v: string) => <Tag color={v === "critical" || v === "高" || v === "high" || v === "危急" ? "red" : v === "medium" || v === "中" ? "orange" : "gold"}>{v || "—"}</Tag> },
                            { title: $t("描述"), dataIndex: "description", ellipsis: true, render: (v: string) => <EllipsisText value={v} /> },
                            { title: $t("状态"), dataIndex: "status", width: 100, render: (v: number) => <Tag>{v === 0 ? $t("已验证") : v === 2 ? $t("验证失败") : $t("待验证")}</Tag> },
                          ]}
                          expandable={{ expandedRowRender: (r) => <Paragraph style={{ margin: 0, whiteSpace: "pre-wrap" }}>{r.description}</Paragraph> }}
                        />
                      ) : (
                        <Empty description={$t("尚未关联到该资产的漏洞")} />
                      )}
                    </div>
                  ),
                },
                {
                  key: "js",
                  label: <>{$t("JS端点")} <Badge count={jsEndpoints.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      {jsIntel ? (
                        <Alert
                          type="info"
                          showIcon
                          style={{ marginBottom: 12 }}
                          title={$t("JS静态研判：端点 {0}，含参数 {1}，需复核 {2}", jsIntel.total_endpoints, jsIntel.with_parameters, jsIntel.review_required)}
                          description={$t("鉴权线索 {0}，高风险暴露面 {1}", jsIntel.auth_related, jsIntel.high_risk_surface)}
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
                              title: $t("方法"),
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
                              title: $t("参数"),
                              dataIndex: "parameters",
                              render: (value?: string[]) => value?.length ? value.join(", ") : "-",
                            },
                            {
                              title: $t("鉴权线索"),
                              dataIndex: "auth_indicators",
                              render: (value?: string[]) => value?.length ? value.join(", ") : "-",
                            },
                            {
                              title: $t("风险标签"),
                              dataIndex: "risk_tags",
                              render: (value?: string[]) => value?.length ? value.map((item) => <Tag key={item} color="orange">{item}</Tag>) : "-",
                            },
                            {
                              title: $t("定位"),
                              key: "location",
                              width: 100,
                              render: (_, row: any) => row.line_number ? `L${row.line_number}` : "-",
                            },
                          ]}
                          expandable={{
                            expandedRowRender: (row: any) => (
                              <Space orientation="vertical" size={6} style={{ width: "100%" }}>
                                {row.source ? <Typography.Text type="secondary">{$t("来源:")} {row.source}</Typography.Text> : null}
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
                            { title: $t("方法"), dataIndex: "method", width: 90, render: (value: string) => <Tag color="blue">{value || "GET"}</Tag> },
                            { title: "URL", dataIndex: "url", ellipsis: true },
                            { title: $t("参数"), dataIndex: "parameters", render: (value?: Record<string, unknown>) => Array.isArray((value as any)?.items) ? (value as any).items.join(", ") : "-" },
                          ]}
                        />
                      ) : (
                        <Empty description={$t("暂无 JS 端点数据")} />
                      )}
                    </div>
                  )
                },
                {
                  key: "directory",
                  label: <>{$t("目录扫描")} <Badge count={directoryScans.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      <Space size={8} wrap className="scan-filter-bar">
                        <span>{$t("状态码：")}</span>
                        <Select
                          mode="multiple"
                          allowClear
                          maxTagCount="responsive"
                          value={directoryScanFilter}
                          onChange={setDirectoryScanFilter}
                          style={{ minWidth: 160 }}
                          placeholder={$t("全部")}
                          options={Array.from(new Set(directoryScans.map((s) => s.status_code ?? s.status))).filter(Boolean).sort().map((c) => ({ value: String(c), label: String(c) }))}
                        />
                        <Text type="secondary">{$t("内置常见路径字典,限速探测,仅记录状态码/长度/标题")}</Text>
                      </Space>
                      <Table
                        dataSource={directoryScans.filter(s => !directoryScanFilter.length || directoryScanFilter.includes(String(s.status_code ?? s.status)))}
                        rowKey="id" size="small" pagination={{ pageSize: 20 }} locale={{ emptyText: <Empty description={$t("未发现可访问路径(创建任务时开启「目录探测」)")} /> }}
                        columns={[
                          {
                            title: "URL",
                            dataIndex: "url",
                            ellipsis: true,
                            render: (v: string) => {
                              const safe = safeHttpUrl(v);
                              return safe ? <a href={safe} target="_blank" rel="noreferrer noopener">{v}</a> : <span>{v}</span>;
                            },
                          },
                          { title: $t("状态码"), dataIndex: "status_code", width: 90, render: (v, r) => { const c = v ?? r.status; return <Tag color={c < 300 ? "green" : c < 400 ? "blue" : "orange"}>{c}</Tag>; } },
                          { title: $t("长度"), dataIndex: "response_length", width: 90 },
                          { title: $t("标题"), dataIndex: "title", ellipsis: true, render: (v) => v || "-" },
                          { title: $t("类型"), dataIndex: "content_type", width: 180, ellipsis: true, render: (v) => v || "-" },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "spider",
                  label: <>{$t("爬虫")} <Badge count={spiderResults.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>{$t("同源爬取,最多 2 层 / 30 页,不跟随外部链接")}</Text>
                      <Table
                        dataSource={spiderResults} rowKey="id" size="small" pagination={{ pageSize: 20 }}
                        locale={{ emptyText: <Empty description={$t("暂无爬虫数据(创建任务时开启「同源爬虫」)")} /> }}
                        columns={[
                          {
                            title: "URL",
                            dataIndex: "url",
                            ellipsis: true,
                            render: (v: string) => {
                              const safe = safeHttpUrl(v);
                              return safe ? <a href={safe} target="_blank" rel="noreferrer noopener">{v}</a> : <span>{v}</span>;
                            },
                          },
                          { title: $t("状态码"), dataIndex: "status_code", width: 90, render: (v) => <Tag color={v < 300 ? "green" : v < 400 ? "blue" : "orange"}>{v}</Tag> },
                          { title: $t("深度"), dataIndex: "depth", width: 70 },
                          { title: $t("长度"), dataIndex: "response_length", width: 90 },
                          { title: $t("标题"), dataIndex: "title", ellipsis: true, render: (v) => v || "-" },
                          { title: $t("类型"), dataIndex: "content_type", width: 180, ellipsis: true, render: (v) => v || "-" },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "cors",
                  label: <>CORS <Badge count={corsResults.filter((c) => c.is_vulnerable).length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>{$t("发送带外部 Origin 与 null Origin 的 GET 请求,只检查响应头")}</Text>
                      <Table
                        dataSource={corsResults} rowKey="id" size="small" pagination={false}
                        locale={{ emptyText: <Empty description={$t("暂无 CORS 检查数据")} /> }}
                        expandable={{ expandedRowRender: (r) => r.vulnerability_reason || $t("未返回 CORS 头,浏览器默认同源策略生效"), rowExpandable: () => true }}
                        columns={[
                          { title: $t("请求 Origin"), dataIndex: "origin", width: 260, ellipsis: true },
                          { title: "Allow-Origin", dataIndex: "access_control_allow_origin", ellipsis: true, render: (v) => v || <Text type="secondary">{$t("未返回")}</Text> },
                          { title: "Allow-Credentials", dataIndex: "access_control_allow_credentials", width: 140, render: (v) => v || "-" },
                          { title: "Allow-Methods", dataIndex: "access_control_allow_methods", ellipsis: true, render: (v) => v || "-" },
                          { title: $t("结论"), dataIndex: "is_vulnerable", width: 120, render: (v, r) => v ? <Tag color={r.severity === "中" ? "orange" : "gold"}>{$t("配置不当")}{r.severity ? ` · ${$td(r.severity)}` : ""}</Tag> : <Tag color="green">{$t("正常")}</Tag> },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "sourcemap",
                  label: <>Source Map <Badge count={jsSourceMaps.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>{$t("检查同源 JS 的 SourceMap 响应头、sourceMappingURL 注释与 .map 后缀,仅列出源文件名,不还原源码")}</Text>
                      <Table
                        dataSource={jsSourceMaps} rowKey="id" size="small" pagination={false}
                        locale={{ emptyText: <Empty description={$t("未发现可访问的 Source Map")} /> }}
                        expandable={{ expandedRowRender: (r) => <div>{(r.sources || []).map((s) => <Tag key={s} style={{ marginBottom: 4 }}>{s}</Tag>)}{(r.source_count || 0) > (r.sources || []).length && <Text type="secondary">{$t("… 共 {0} 个", r.source_count)}</Text>}</div>, rowExpandable: (r) => (r.sources || []).length > 0 }}
                        columns={[
                          { title: "Map URL", dataIndex: "url", ellipsis: true },
                          { title: $t("来源 JS"), dataIndex: "source_js_url", ellipsis: true },
                          { title: $t("发现方式"), dataIndex: "via", width: 110, render: (v) => ({ header: $t("响应头"), comment: $t("注释"), suffix: $t(".map 后缀") } as Record<string, string>)[v as string] || v || "-" },
                          { title: $t("源文件数"), dataIndex: "source_count", width: 100 },
                          { title: $t("大小"), dataIndex: "response_length", width: 100 },
                        ]}
                      />
                    </div>
                  )
                },
                {
                  key: "fingerprint",
                  label: <>{$t("指纹")} <Badge count={fingerprints.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      {fingerprints.length === 0 && <Empty description={$t("暂无指纹数据")} />}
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
                  label: <>{$t("变更")} <Badge count={changes.length} size="small" /></>,
                  children: (
                    <div className="scan-tab-body">
                      <Timeline
                        items={changes.map((c) => {
                          const color = { new_port: "green", offline: "red", online: "cyan", title_change: "orange" }[c.change_type] ?? "blue";
                          const d = c.diff ? Object.values(c.diff)[0] : undefined;
                          return {
                            key: c.id,
                            color,
                            content: (
                              <Space size={6} wrap>
                                <Text type="secondary">{formatDateTime(c.created_at)}</Text>
                                <Tag color={color}>{c.label ?? c.change_type}</Tag>
                                {c.port ? <Text code>{c.ip}:{c.port}</Text> : null}
                                {d &&
                                  (d.old != null && d.old !== "" ? (
                                    <span>
                                      <Text delete type="secondary">{String(d.old)}</Text> → {$td(String(d.new ?? ""))}
                                    </span>
                                  ) : (
                                    <span>{$td(String(d.new ?? ""))}</span>
                                  ))}
                                {c.task_id ? <a onClick={() => navigate(`/tasks/${c.task_id}`)}>{$t("任务 #")}{c.task_id}</a> : null}
                              </Space>
                            ),
                          };
                        })}
                      />
                    </div>
                  ),
                }
              ].filter((t) => !(t.key === "changes" && changes.length === 0))}
            />
          </Card>
        </div>
      </div>
      <Modal
        title={$t("资产备注")}
        open={noteOpen}
        onCancel={() => setNoteOpen(false)}
        onOk={() => void saveNote()}
        confirmLoading={noteSaving}
        okText={$t("保存")}
        cancelText={$t("取消")}
        destroyOnHidden
      >
        <Input.TextArea rows={6} value={noteDraft} onChange={(e) => setNoteDraft(e.target.value)} maxLength={2000} showCount placeholder={$t("例如:负责人、用途、处置进度")} autoFocus />
      </Modal>
    </div>
  );
}

export default AssetDetailPage;
