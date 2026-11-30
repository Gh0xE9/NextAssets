import { useCallback, useEffect, useMemo, useState } from "react";
import type { Key } from "react";
import { Link, useNavigate, useSearchParams } from "react-router-dom";
import {
  Button,
  Card,
  Col,
  Empty,
  Form,
  Input,
  message,
  Modal,
  Row,
  Select,
  Space,
  Spin,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
} from "antd";
import {
  ApartmentOutlined,
  BugOutlined,
  DatabaseOutlined,
  DeleteOutlined,
  DeploymentUnitOutlined,
  GlobalOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { api, reportError } from "../api";
import type { AssetOverviewResponse } from "../api/types";
import StatChips, { type StatChipItem } from "../components/StatChips";
import AssetGraphEcharts from "../components/AssetGraphEcharts";
import { useProjectsQuery, useNodesQuery } from "../hooks/useAppQueries";
import { useCurrentProject } from "../utils/currentProject";
import { useViewMode, ViewModeSegmented } from "../hooks/useViewMode";

import { $t, $td, lang } from "../i18n";
const { Text, Title } = Typography;

/** v1 资产模型(backend model.Asset + 来源任务聚合) */
interface V1Asset {
  id: number;
  ip?: string;
  domain?: string;
  tags?: string;
  context?: string;
  status?: number;
  create_time?: string;
  update_time?: string;
  country?: string;
  country_icon?: string;
  province?: string;
  country_en?: string;
  country_code?: string;
  source_tasks?: Array<{ task_id: number; name: string; first_seen?: string | null }>;
}

interface V1AssetListResponse {
  list?: V1Asset[];
  total?: number;
}

interface AssetFormValues {
  ip: string;
  domain?: string;
  tags?: string[];
}

const PAGE_SIZE_OPTIONS = [10, 20, 50];

// ---------- context JSON 解析 ----------
function parseAssetContext(asset: V1Asset): Record<string, unknown> {
  if (!asset.context) return {};
  try {
    const parsed = JSON.parse(asset.context);
    return parsed && typeof parsed === "object" && !Array.isArray(parsed) ? parsed : {};
  } catch {
    return {};
  }
}

function contextPort(asset: V1Asset): string {
  const ctx = parseAssetContext(asset);
  const raw = ctx.port ?? ctx.ports;
  if (Array.isArray(raw)) return raw.map((v) => String(v)).filter(Boolean).join(", ");
  if (typeof raw === "string") return raw;
  if (typeof raw === "number") return String(raw);
  return "";
}

function contextService(asset: V1Asset): string {
  const s = parseAssetContext(asset).service;
  if (typeof s === "string") return s;
  if (s && typeof s === "object") {
    const o = s as Record<string, unknown>;
    const name = typeof o.name === "string" ? o.name : "";
    const server = typeof o.server === "string" ? o.server : "";
    return name || server;
  }
  return "";
}

function contextTitle(asset: V1Asset): string {
  const t = parseAssetContext(asset).title;
  if (typeof t === "string") return t;
  if (t && typeof t === "object") {
    const o = t as Record<string, unknown>;
    return typeof o.title === "string" ? o.title : "";
  }
  return "";
}

function parseAssetTags(raw?: string): string[] {
  return (raw ?? "")
    .split(/[,，;；]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

function formatTime(value?: string): string {
  if (!value) return "-";
  const d = new Date(value);
  if (Number.isNaN(d.getTime())) return "-";
  return d.toLocaleString("zh-CN");
}

function truncateText(text: string, max: number) {
  return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

/** 手工创建资产时生成确定性 hash(后端 hash 列有唯一约束,md5 位宽) */
function fnv1aHex(input: string, seed: number): string {
  let h = seed >>> 0;
  for (let i = 0; i < input.length; i += 1) {
    h ^= input.charCodeAt(i);
    h = Math.imul(h, 0x01000193) >>> 0;
  }
  return h.toString(16).padStart(8, "0");
}

function buildAssetHash(ip: string, domain: string): string {
  const key = `${ip}|${domain}`;
  return (
    fnv1aHex(key, 0x811c9dc5) +
    fnv1aHex(key, 0x19381) +
    fnv1aHex(key, 0xdeadbeef) +
    fnv1aHex(key, 0x1234567)
  ).slice(0, 32);
}

// ---------- 渲染辅助 ----------
function renderCountry(asset: V1Asset) {
  const icon = asset.country_icon ?? "";
  const country = asset.country ?? "";
  if ((!icon && !country) || country === "unknown" || country.startsWith("unknown")) return <Text type="secondary">{$t("内网 / 未知")}</Text>;
  const isUrl = /^https?:\/\//i.test(icon) || icon.includes("/");
  return (
    <Space size={4}>
      {isUrl ? (
        <img
          src={icon}
          alt=""
          style={{ width: 16, height: 12, objectFit: "cover", borderRadius: 2 }}
          onError={(e) => {
            (e.target as HTMLImageElement).style.display = "none";
          }}
        />
      ) : icon ? (
        <span>{icon}</span>
      ) : null}
      <span>{country ? $td(lang === "en" && asset.country_en ? asset.country_en : country) : "-"}</span>
    </Space>
  );
}

function renderAssetTags(asset: V1Asset) {
  const tags = parseAssetTags(asset.tags);
  if (!tags.length) return <Text type="secondary">-</Text>;
  const shown = tags.slice(0, 3);
  const rest = tags.length - shown.length;
  return (
    <Space size={4} wrap>
      {shown.map((t) => (
        <Tag key={t} style={{ marginInlineEnd: 0 }}>
          {truncateText(t, 16)}
        </Tag>
      ))}
      {rest > 0 && (
        <Tooltip title={tags.slice(3).join(", ")}>
          <Tag style={{ marginInlineEnd: 0 }}>+{rest}</Tag>
        </Tooltip>
      )}
    </Space>
  );
}

function renderSourceTasks(asset: V1Asset) {
  const tasks = asset.source_tasks ?? [];
  if (!tasks.length) return <Text type="secondary">-</Text>;
  const shown = tasks.slice(0, 2);
  const rest = tasks.length - shown.length;
  return (
    <Space size={4} wrap>
      {shown.map((t) => (
        <Tooltip key={t.task_id} title={t.name || $t("任务 #{0}", t.task_id)}>
          <Tag color="geekblue" style={{ marginInlineEnd: 0 }}>
            {truncateText(t.name || `#${t.task_id}`, 12)}
          </Tag>
        </Tooltip>
      ))}
      {rest > 0 && (
        <Tooltip title={tasks.slice(2).map((t) => t.name || `#${t.task_id}`).join(", ")}>
          <Tag style={{ marginInlineEnd: 0 }}>+{rest}</Tag>
        </Tooltip>
      )}
    </Space>
  );
}

// ---------- 主页面 ----------
function AssetListPage() {
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();
  const urlQuery = searchParams.get("q")?.trim() || "";
  const isSearchMode = urlQuery !== "";
  const [currentProjectId, selectCurrentProject] = useCurrentProject();
  // 服务端分页模式:DSL 搜索,或未选择项目时浏览全部资产
  const serverMode = isSearchMode || !currentProjectId;
  const [viewMode, setViewMode] = useViewMode("assets", "list");
  const [activeTab, setActiveTab] = useState("list");

  const projectsQuery = useProjectsQuery();
  const nodesQuery = useNodesQuery();

  const [searchInput, setSearchInput] = useState(urlQuery);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(10);

  const [projectAssets, setProjectAssets] = useState<V1Asset[]>([]);
  const [projectAssetsTotal, setProjectAssetsTotal] = useState(0);
  const [projectLoading, setProjectLoading] = useState(false);

  const [searchAssets, setSearchAssets] = useState<V1Asset[]>([]);
  const [searchTotal, setSearchTotal] = useState(0);
  const [searchLoading, setSearchLoading] = useState(false);

  const [overview, setOverview] = useState<AssetOverviewResponse>({
    vulnerability: { total: 0, critical: 0, high: 0, medium: 0, low: 0 },
  });

  const [selectedRowKeys, setSelectedRowKeys] = useState<Key[]>([]);
  const [assetModalOpen, setAssetModalOpen] = useState(false);
  const [editingAsset, setEditingAsset] = useState<V1Asset | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [form] = Form.useForm<AssetFormValues>();

  // ---------- 数据加载 ----------
  const loadOverview = useCallback(async () => {
    try {
      const params: Record<string, number> = {};
      if (currentProjectId) params.project_id = currentProjectId;
      const { data } = await api.get<AssetOverviewResponse>("/api/assets/overview", { params });
      setOverview(data);
    } catch {
      setOverview({ vulnerability: { total: 0, critical: 0, high: 0, medium: 0, low: 0 } });
    }
  }, [currentProjectId]);

  const fetchSearchAssets = useCallback(async (query: string, p: number, ps: number) => {
    setSearchLoading(true);
    try {
      const { data } = await api.post<V1AssetListResponse>("/api/v1/assets/query", {
        query,
        page: p,
        size: ps,
      });
      setSearchAssets(data.list ?? []);
      setSearchTotal(data.total ?? 0);
    } catch (err) {
      setSearchAssets([]);
      setSearchTotal(0);
      reportError(err, $t("资产搜索失败"));
    } finally {
      setSearchLoading(false);
    }
  }, []);

  const loadProjectAssets = useCallback(async (projectId: number) => {
    setProjectLoading(true);
    try {
      const { data } = await api.get<V1AssetListResponse>(`/api/v1/projects/${projectId}/assets`);
      setProjectAssets(data.list ?? []);
      setProjectAssetsTotal(data.total ?? data.list?.length ?? 0);
    } catch (err) {
      setProjectAssets([]);
      setProjectAssetsTotal(0);
      reportError(err, $t("加载项目资产失败"));
    } finally {
      setProjectLoading(false);
    }
  }, []);

  useEffect(() => {
    void loadOverview();
  }, [loadOverview]);

  useEffect(() => {
    setSelectedRowKeys([]);
    setPage(1);
    if (currentProjectId) {
      void loadProjectAssets(currentProjectId);
    } else {
      setProjectAssets([]);
      setProjectAssetsTotal(0);
    }
  }, [currentProjectId, loadProjectAssets]);

  // DSL 搜索 / 全部资产:URL ?q= 或项目变化时重新查询(始终从第 1 页开始)
  useEffect(() => {
    setSearchInput(urlQuery);
    if (!urlQuery && currentProjectId) return;
    setPage(1);
    void fetchSearchAssets(urlQuery, 1, pageSize);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [urlQuery, currentProjectId, fetchSearchAssets]);

  const refresh = useCallback(() => {
    if (serverMode) void fetchSearchAssets(urlQuery, page, pageSize);
    else if (currentProjectId) void loadProjectAssets(currentProjectId);
    void loadOverview();
  }, [currentProjectId, loadProjectAssets, serverMode, fetchSearchAssets, urlQuery, page, pageSize, loadOverview]);

  // ---------- 展示数据 ----------
  // 项目模式为客户端分页:删除后页码可能超出范围,钳制到有效页
  const projectMaxPage = Math.max(1, Math.ceil(projectAssetsTotal / pageSize));
  const projectPage = Math.min(page, projectMaxPage);
  const tableData = useMemo(() => {
    if (serverMode) return searchAssets;
    const start = (projectPage - 1) * pageSize;
    return projectAssets.slice(start, start + pageSize);
  }, [serverMode, searchAssets, projectAssets, projectPage, pageSize]);

  const totalCount = serverMode ? searchTotal : projectAssetsTotal;
  const loading = serverMode ? searchLoading : projectLoading;

  const domainCount = useMemo(
    () => new Set(projectAssets.filter((a) => a.domain).map((a) => a.domain as string)).size,
    [projectAssets]
  );
  const ipCount = useMemo(
    () => new Set(projectAssets.filter((a) => a.ip).map((a) => a.ip as string)).size,
    [projectAssets]
  );
  const onlineNodes = useMemo(
    () => (nodesQuery.data ?? []).filter((n: { status?: string }) => n.status === "online").length,
    [nodesQuery.data]
  );

  const statItems: StatChipItem[] = [
    { key: "total", title: $t("总资产"), value: totalCount, icon: <DatabaseOutlined style={{ color: "#1677ff" }} /> },
    { key: "domains", title: $t("域名"), value: currentProjectId ? domainCount : "-", icon: <GlobalOutlined style={{ color: "#52c41a" }} /> },
    { key: "ips", title: "IP", value: currentProjectId ? ipCount : "-", icon: <ApartmentOutlined style={{ color: "#faad14" }} /> },
    { key: "vulns", title: $t("漏洞"), value: overview.vulnerability.total, icon: <BugOutlined style={{ color: "#ff4d4f" }} /> },
    { key: "nodes", title: $t("在线节点"), value: onlineNodes, icon: <DeploymentUnitOutlined style={{ color: "#13c2c2" }} /> },
  ];

  // ---------- 交互 ----------
  const handleSearch = (value: string) => {
    const next = value.trim();
    if (next) setSearchParams({ q: next });
    else setSearchParams({});
  };

  const clearSearch = () => {
    setSearchInput("");
    setSearchParams({});
  };

  const handleProjectChange = (value: number | undefined) => {
    selectCurrentProject(typeof value === "number" ? value : null);
  };

  const handlePageChange = (p: number, ps: number) => {
    setPage(p);
    setPageSize(ps);
    if (serverMode) void fetchSearchAssets(urlQuery, p, ps);
  };

  const openCreateModal = () => {
    setEditingAsset(null);
    form.resetFields();
    setAssetModalOpen(true);
  };

  const openEditModal = (asset: V1Asset) => {
    setEditingAsset(asset);
    form.setFieldsValue({
      ip: asset.ip ?? "",
      domain: asset.domain ?? "",
      tags: parseAssetTags(asset.tags),
    });
    setAssetModalOpen(true);
  };

  const handleModalSubmit = async () => {
    try {
      const values = await form.validateFields();
      const ip = (values.ip ?? "").trim();
      const domain = (values.domain ?? "").trim();
      const tags = (values.tags ?? []).join(",");
      setSubmitting(true);
      if (editingAsset) {
        // 后端 Save 会整行更新,带上原对象避免丢失 context/country 等字段
        await api.put(`/api/v1/assets/${editingAsset.id}`, {
          ...editingAsset,
          ip,
          domain,
          tags,
        });
        message.success($t("资产已更新"));
      } else {
        await api.post("/api/v1/assets", {
          ip,
          domain,
          tags,
          hash: buildAssetHash(ip, domain),
          status: 1,
          project_id: currentProjectId ?? undefined,
        });
        message.success($t("资产已创建"));
      }
      setAssetModalOpen(false);
      refresh();
    } catch {
      // 表单校验失败或请求失败(拦截器已提示)
    } finally {
      setSubmitting(false);
    }
  };

  const confirmDeleteAsset = (asset: V1Asset) => {
    const name = asset.domain || asset.ip || `#${asset.id}`;
    Modal.confirm({
      title: $t("确认删除资产 {0}?", name),
      content: $t("此操作不可恢复"),
      okText: $t("删除"),
      okType: "danger",
      cancelText: $t("取消"),
      onOk: async () => {
        await api.delete(`/api/v1/assets/${asset.id}`);
        message.success($t("删除成功"));
        setSelectedRowKeys((keys) => keys.filter((k) => k !== asset.id));
        refresh();
      },
    });
  };

  const handleBatchDelete = () => {
    if (!selectedRowKeys.length) return;
    Modal.confirm({
      title: $t("确认删除选中的 {0} 个资产?", selectedRowKeys.length),
      content: $t("此操作不可恢复"),
      okText: $t("删除"),
      okType: "danger",
      cancelText: $t("取消"),
      onOk: async () => {
        const results = await Promise.allSettled(
          selectedRowKeys.map((id) =>
            api.delete(`/api/v1/assets/${id}`, { headers: { "X-Silent": "1" } })
          )
        );
        const ok = results.filter((r) => r.status === "fulfilled").length;
        const fail = results.length - ok;
        if (fail === 0) message.success($t("已删除 {0} 个资产", ok));
        else message.warning($t("已删除 {0} 个资产,{1} 个失败", ok, fail));
        setSelectedRowKeys([]);
        refresh();
      },
    });
  };

  const renderActions = (asset: V1Asset) => (
    <Space size={0}>
      <Button type="link" size="small" onClick={() => navigate(`/assets/${asset.id}`)}>
        {$t("详情")}
      </Button>
      <Button type="link" size="small" onClick={() => openEditModal(asset)}>
        {$t("编辑")}
      </Button>
      <Button type="link" size="small" danger onClick={() => confirmDeleteAsset(asset)}>
        {$t("删除")}
      </Button>
    </Space>
  );

  // ---------- 渲染 ----------
  const tableToolbar = (
    <div
      style={{
        display: "flex",
        justifyContent: "space-between",
        alignItems: "center",
        flexWrap: "wrap",
        gap: 12,
        marginBottom: 12,
      }}
    >
      <Space size={8} wrap>
        {isSearchMode && (
          <>
            <Tag color="blue" style={{ marginInlineEnd: 0 }}>{$t("全局搜索:")}{truncateText(urlQuery, 40)}</Tag>
            <Button size="small" onClick={clearSearch}>{$t("清除搜索")}</Button>
          </>
        )}
        {!isSearchMode && currentProjectId && (
          <Text type="secondary">{$t("当前项目所有任务的资产(已按资产去重)")}</Text>
        )}
        {!isSearchMode && !currentProjectId && (
          <Text type="secondary">{$t("全部资产 · 可在右上角选择项目查看项目内资产")}</Text>
        )}
      </Space>
      <Space size={8} wrap>
        <Button
          icon={<ReloadOutlined />}
          onClick={refresh}
          loading={loading}
        >
          {$t("刷新")}
        </Button>
        <Button
          danger
          icon={<DeleteOutlined />}
          disabled={!selectedRowKeys.length}
          onClick={handleBatchDelete}
        >
          {$t("批量删除")}{selectedRowKeys.length ? ` (${selectedRowKeys.length})` : ""}
        </Button>
      </Space>
    </div>
  );

  const assetTable = (
    <>
      {tableToolbar}
      <Table<V1Asset>
        rowKey={(r) => r.id}
        dataSource={tableData}
        loading={loading}
        scroll={{ x: "max-content" }}
        rowSelection={{ selectedRowKeys, onChange: (keys) => setSelectedRowKeys(keys) }}
        pagination={{
          current: serverMode ? page : projectPage,
          pageSize,
          total: totalCount,
          showSizeChanger: true,
          pageSizeOptions: PAGE_SIZE_OPTIONS,
          showTotal: (t) => $t("共 {0} 个资产", t),
          onChange: handlePageChange,
        }}
        columns={[
          {
            title: "IP",
            dataIndex: "ip",
            key: "ip",
            width: 140,
            render: (v?: string) => v || "-",
          },
          {
            title: $t("域名"),
            dataIndex: "domain",
            key: "domain",
            width: 200,
            ellipsis: true,
            render: (v?: string, r?: V1Asset) =>
              v && r ? <Link to={`/assets/${r.id}`}>{v}</Link> : "-",
          },
          {
            title: $t("端口"),
            key: "port",
            width: 90,
            render: (_: unknown, r: V1Asset) => contextPort(r) || "-",
          },
          {
            title: $t("服务"),
            key: "service",
            width: 130,
            ellipsis: true,
            render: (_: unknown, r: V1Asset) => contextService(r) || "-",
          },
          {
            title: $t("标题"),
            key: "title",
            width: 200,
            ellipsis: true,
            render: (_: unknown, r: V1Asset) => contextTitle(r) || "-",
          },
          {
            title: $t("国家"),
            key: "country",
            width: 130,
            ellipsis: true,
            render: (_: unknown, r: V1Asset) => renderCountry(r),
          },
          {
            title: $t("标签"),
            key: "tags",
            width: 180,
            render: (_: unknown, r: V1Asset) => renderAssetTags(r),
          },
          {
            title: $t("来源任务"),
            key: "source_tasks",
            width: 180,
            render: (_: unknown, r: V1Asset) => renderSourceTasks(r),
          },
          {
            title: $t("首次发现"),
            dataIndex: "create_time",
            key: "create_time",
            width: 170,
            render: (v?: string) => formatTime(v),
          },
          {
            title: $t("操作"),
            key: "actions",
            fixed: "right" as const,
            width: 170,
            render: (_: unknown, r: V1Asset) => renderActions(r),
          },
        ]}
      />
    </>
  );

  const assetCards = (
    <>
      {tableToolbar}
      {loading ? (
        <div style={{ textAlign: "center", padding: 80 }}>
          <Spin size="large" />
        </div>
      ) : tableData.length === 0 ? (
        <Empty description={$t("暂无资产")} style={{ padding: 60 }} />
      ) : (
        <Row gutter={[16, 16]}>
          {tableData.map((asset) => (
            <Col key={asset.id} xs={24} sm={12} lg={8} xl={6}>
              <Card
                size="small"
                style={{ height: "100%" }}
                styles={{ body: { padding: 16 } }}
                title={
                  <Link to={`/assets/${asset.id}`} style={{ minWidth: 0 }}>
                    <Text strong ellipsis style={{ maxWidth: 180 }}>
                      {asset.domain || asset.ip || `#${asset.id}`}
                    </Text>
                  </Link>
                }
              >
                <Space direction="vertical" size={6} style={{ width: "100%", fontSize: 12 }}>
                  <div><Text type="secondary">IP:</Text>{asset.ip || "-"}</div>
                  <div><Text type="secondary">{$t("端口:")}</Text>{contextPort(asset) || "-"}</div>
                  <div><Text type="secondary">{$t("服务:")}</Text>{contextService(asset) || "-"}</div>
                  <div><Text type="secondary">{$t("标题:")}</Text>{contextTitle(asset) || "-"}</div>
                  <div><Text type="secondary">{$t("国家:")}</Text>{renderCountry(asset)}</div>
                  <div><Text type="secondary">{$t("标签:")}</Text>{renderAssetTags(asset)}</div>
                  <div><Text type="secondary">{$t("来源任务:")}</Text>{renderSourceTasks(asset)}</div>
                  <div><Text type="secondary">{$t("首次发现:")}</Text>{formatTime(asset.create_time)}</div>
                </Space>
                <div style={{ marginTop: 12, textAlign: "right" }}>{renderActions(asset)}</div>
              </Card>
            </Col>
          ))}
        </Row>
      )}
      <div style={{ marginTop: 16, display: "flex", justifyContent: "flex-end" }}>
        <Select
          value={pageSize}
          style={{ width: 110, marginRight: 12 }}
          options={PAGE_SIZE_OPTIONS.map((v) => ({ value: v, label: $t("{0} 条/页", v) }))}
          onChange={(v) => handlePageChange(1, v)}
        />
        <Select
          value={page}
          style={{ width: 200 }}
          showSearch
          optionFilterProp="label"
          options={Array.from({ length: Math.max(1, Math.ceil(totalCount / pageSize)) }, (_, i) => ({
            value: i + 1,
            label: $t("第 {0} / {1} 页", i + 1, Math.max(1, Math.ceil(totalCount / pageSize))),
          }))}
          onChange={(v) => handlePageChange(v, pageSize)}
        />
      </div>
    </>
  );

  const listTabContent =
    viewMode === "card" ? (
      assetCards
    ) : (
      assetTable
    );

  return (
    <div style={{ width: "100%", minWidth: 0 }}>
      {/* 页头 */}
      <div
        style={{
          display: "flex",
          alignItems: "center",
          justifyContent: "space-between",
          flexWrap: "wrap",
          gap: 12,
          marginBottom: 16,
        }}
      >
        <Title level={4} style={{ margin: 0 }}>
          {$t("资产中心")}
        </Title>
        <Space size={12} wrap>
          <Space size={8}>
            <Text type="secondary">{$t("当前项目")}</Text>
            <Select
              style={{ minWidth: 200 }}
              placeholder={$t("全部项目")}
              value={currentProjectId ?? undefined}
              allowClear
              loading={projectsQuery.isLoading}
              options={(projectsQuery.data ?? []).map((p) => ({ value: p.id, label: p.name }))}
              onChange={handleProjectChange}
            />
          </Space>
          <Input.Search
            style={{ width: 360, maxWidth: "100%" }}
            placeholder={$t("DSL 搜索,如 ip=\"1.2.3.4\" && country_code=\"US\"")}
            enterButton={$t("搜索")}
            allowClear
            value={searchInput}
            onChange={(e) => setSearchInput(e.target.value)}
            onSearch={handleSearch}
          />
          <Button type="primary" icon={<PlusOutlined />} onClick={openCreateModal}>
            {$t("新增资产")}
          </Button>
          <ViewModeSegmented value={viewMode} onChange={setViewMode} />
        </Space>
      </div>

      {/* 统计行 */}
      <StatChips items={statItems} loading={projectsQuery.isLoading || nodesQuery.isLoading} />

      {/* Tabs */}
      <Card styles={{ body: { padding: 16 } }}>
        <Tabs
          activeKey={activeTab}
          onChange={setActiveTab}
          items={[
            { key: "list", label: $t("资产列表"), children: listTabContent },
            {
              key: "graph",
              label: $t("站点关联图谱"),
              children: <AssetGraphEcharts projectId={currentProjectId} />,
            },
          ]}
        />
      </Card>

      {/* 新增 / 编辑资产 Modal */}
      <Modal
        open={assetModalOpen}
        title={editingAsset ? $t("编辑资产") : $t("新增资产")}
        okText={editingAsset ? $t("保存") : $t("创建")}
        cancelText={$t("取消")}
        confirmLoading={submitting}
        onOk={handleModalSubmit}
        onCancel={() => setAssetModalOpen(false)}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" style={{ marginTop: 8 }}>
          <Form.Item
            name="ip"
            label="IP"
            rules={[{ required: true, message: $t("请输入 IP") }]}
          >
            <Input placeholder={$t("例如 192.168.1.1")} />
          </Form.Item>
          <Form.Item name="domain" label={$t("域名")}>
            <Input placeholder={$t("可选,例如 example.com")} />
          </Form.Item>
          <Form.Item name="tags" label={$t("标签")}>
            <Select
              mode="tags"
              open={false}
              tokenSeparators={[","]}
              placeholder={$t("输入后回车添加,可选")}
              style={{ width: "100%" }}
            />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}

export default AssetListPage;
