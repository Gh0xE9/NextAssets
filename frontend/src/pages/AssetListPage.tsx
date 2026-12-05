import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useNavigate, useParams, useSearchParams } from "react-router-dom";
import {
  Button,
  Card,
  Checkbox,
  Col,
  Empty,
  Form,
  Input,
  message,
  Modal,
  Pagination,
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
  ApiOutlined,
  ExclamationCircleOutlined,
  FileTextOutlined,
  LinkOutlined,
  GlobalOutlined,
  PlusOutlined,
  ReloadOutlined,
} from "@ant-design/icons";
import { api, reportError } from "../api";
import { exportAssets, exportProject } from "../api/product";
import type { AssetOverviewResponse } from "../api/types";
import StatChips, { type StatChipItem } from "../components/StatChips";
import AssetGraphEcharts from "../components/AssetGraphEcharts";
import { useProjectsQuery } from "../hooks/useAppQueries";
import { useCurrentProject } from "../utils/currentProject";
import { usePerm } from "../hooks/usePerm";
import { useViewMode, ViewModeSegmented } from "../hooks/useViewMode";
import RowActions from "../components/RowActions";
import SelectionBar from "../components/SelectionBar";
import PageHeader from "../components/PageHeader";
import { useRowSelection } from "../hooks/useRowSelection";
import { batchAssets, countryLabel, isIntranetCountry, isUnknownCountry} from "../api/dist";
import {
  ColumnPickerButton,
  InlineSourceTasks,
  pickColumns,
  resultCountColumns,
  sumResultCounts,
  useColumnPicker,
  type PickableColumn,
} from "../components/AssetTableKit";
import type { AssetResultTotals } from "../api/types";

import { $t, $td, lang } from "../i18n";
import { formatDateTime } from "../utils/format";
import EllipsisText from "../components/EllipsisText";
import ImportResultsModal from "../components/ImportResultsModal";
import { ImportOutlined } from "@ant-design/icons";
const { Text } = Typography;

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
  counts?: AssetResultTotals;
}

/** Columns the user can toggle in the Asset Center list; persisted per browser. */
const ASSET_PICKABLE: PickableColumn[] = [
  { key: "ip", title: "IP", locked: true },
  { key: "domain", title: $t("域名") },
  { key: "port", title: $t("端口") },
  { key: "service", title: $t("服务") },
  { key: "title", title: $t("标题") },
  { key: "country", title: $t("国家") },
  { key: "tags", title: $t("标签") },
  { key: "source_tasks", title: $t("来源任务") },
  { key: "count_sensitive", title: $t("敏感信息") },
  { key: "count_api", title: $t("API 接口") },
  { key: "count_urls", title: "URL" },
  { key: "count_js", title: $t("JS 文件") },
  { key: "count_vulns", title: $t("漏洞") },
  { key: "create_time", title: $t("首次发现") },
  { key: "actions", title: $t("操作"), locked: true },
];
const ASSET_DEFAULT_COLUMNS = [
  "domain", "port", "service", "title", "country", "source_tasks",
  "count_sensitive", "count_api", "count_urls", "count_vulns", "create_time",
];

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
  return formatDateTime(value);
}

function truncateText(text: string, max: number) {
  return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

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

function renderCountry(asset: V1Asset) {
  const icon = asset.country_icon ?? "";
  const country = asset.country ?? "";
  if (isIntranetCountry(country, asset.country_code) || isUnknownCountry(country, asset.country_code)) {
    return <Text type="secondary">{countryLabel(country, asset.country_code)}</Text>;
  }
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
  const shown = tags.slice(0, 2);
  const rest = tags.length - shown.length;
  return (
    <span className="inline-tags">
      {shown.map((t) => (
        <Tag key={t} style={{ marginInlineEnd: 0 }}>
          {truncateText(t, 16)}
        </Tag>
      ))}
      {rest > 0 && (
        <Tooltip title={tags.slice(2).join(", ")}>
          <Tag style={{ marginInlineEnd: 0 }}>+{rest}</Tag>
        </Tooltip>
      )}
    </span>
  );
}

function renderSourceTasks(asset: V1Asset) {
  return <InlineSourceTasks tasks={asset.source_tasks} />;
}

function AssetListPage() {
  const perm = usePerm();
  const navigate = useNavigate();
  const routeParams = useParams<{ projectId?: string; taskId?: string }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const urlQuery = searchParams.get("q")?.trim() || "";
  const isSearchMode = urlQuery !== "";
  const [currentProjectId, selectCurrentProject] = useCurrentProject();

  useEffect(() => {
    const pid = Number(routeParams.projectId);
    if (Number.isFinite(pid) && pid > 0 && pid !== currentProjectId) {
      selectCurrentProject(pid);
    }
  }, [routeParams.projectId, currentProjectId, selectCurrentProject]);
  
  const serverMode = isSearchMode || !currentProjectId;
  const [viewMode, setViewMode] = useViewMode("assets", "list");
  const [activeTab, setActiveTab] = useState("list");

  const projectsQuery = useProjectsQuery();

  const [importOpen, setImportOpen] = useState(false);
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

  const assetKey = useCallback((a: V1Asset) => a.id, []);
  const columnPicker = useColumnPicker("asset-center", ASSET_DEFAULT_COLUMNS);
  const [assetModalOpen, setAssetModalOpen] = useState(false);
  const [editingAsset, setEditingAsset] = useState<V1Asset | null>(null);
  const [submitting, setSubmitting] = useState(false);
  const [form] = Form.useForm<AssetFormValues>();

  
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
    setPage(1);
    if (currentProjectId) {
      void loadProjectAssets(currentProjectId);
    } else {
      setProjectAssets([]);
      setProjectAssetsTotal(0);
    }
  }, [currentProjectId, loadProjectAssets]);

  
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

  
  
  const projectMaxPage = Math.max(1, Math.ceil(projectAssetsTotal / pageSize));
  const projectPage = Math.min(page, projectMaxPage);
  const tableData = useMemo(() => {
    if (serverMode) return searchAssets;
    const start = (projectPage - 1) * pageSize;
    return projectAssets.slice(start, start + pageSize);
  }, [serverMode, searchAssets, projectAssets, projectPage, pageSize]);

  const totalCount = serverMode ? searchTotal : projectAssetsTotal;
  const loading = serverMode ? searchLoading : projectLoading;
  const assetSel = useRowSelection(tableData, assetKey);
  useEffect(() => { assetSel.clear(); /* eslint-disable-next-line react-hooks/exhaustive-deps */ }, [currentProjectId, urlQuery]);

  const domainCount = useMemo(
    () => new Set(projectAssets.filter((a) => a.domain).map((a) => a.domain as string)).size,
    [projectAssets]
  );
  const ipCount = useMemo(
    () => new Set(projectAssets.filter((a) => a.ip).map((a) => a.ip as string)).size,
    [projectAssets]
  );

  // Prefer server totals for the whole scope; fall back to the loaded project rows.
  const resultTotals = overview.results ?? sumResultCounts(projectAssets);
  const statItemsAll: StatChipItem[] = [
    { key: "total", title: $t("总资产"), value: totalCount, icon: <DatabaseOutlined style={{ color: "#64748b" }} /> },
    { key: "domains", title: $t("域名"), value: currentProjectId ? domainCount : "-", icon: <GlobalOutlined style={{ color: "#64748b" }} /> },
    { key: "ips", title: "IP", value: currentProjectId ? ipCount : "-", icon: <ApartmentOutlined style={{ color: "#64748b" }} /> },
    { key: "vulns", title: $t("漏洞"), value: overview.vulnerability.total, icon: <BugOutlined style={{ color: "#b91c1c" }} /> },
    { key: "sensitive", title: $t("敏感信息"), value: resultTotals.sensitive, icon: <ExclamationCircleOutlined style={{ color: "#b91c1c" }} /> },
    { key: "api", title: $t("API 接口"), value: resultTotals.api, icon: <ApiOutlined style={{ color: "#64748b" }} /> },
    { key: "urls", title: "URL", value: resultTotals.urls, icon: <LinkOutlined style={{ color: "#64748b" }} /> },
    ...(resultTotals.js ? [{ key: "js", title: $t("JS 文件"), value: resultTotals.js, icon: <FileTextOutlined style={{ color: "#64748b" }} /> }] : []),
  ];
  // Domain / IP counts are only meaningful inside a project; hide them instead of showing "-".
  const statItems = statItemsAll.filter((s) => s.value !== "-");

  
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

  useEffect(() => {
    if (!assetModalOpen) return;
    if (editingAsset) {
      form.setFieldsValue({
        ip: editingAsset.ip ?? "",
        domain: editingAsset.domain ?? "",
        tags: parseAssetTags(editingAsset.tags),
      });
    } else {
      form.resetFields();
    }
  }, [assetModalOpen, editingAsset, form]);

  const openCreateModal = () => {
    setEditingAsset(null);
    setAssetModalOpen(true);
  };

  const openEditModal = (asset: V1Asset) => {
    setEditingAsset(asset);
    setAssetModalOpen(true);
  };

  const handleModalSubmit = async () => {
    let values: AssetFormValues;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    const ip = (values.ip ?? "").trim();
    const domain = (values.domain ?? "").trim();
    const tags = (values.tags ?? []).join(",");
    setSubmitting(true);
    try {
      if (editingAsset) {
        await api.put(`/api/v1/assets/${editingAsset.id}`, {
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
    } catch (err) {
      reportError(err, $t("保存失败"));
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
        try {
          await api.delete(`/api/v1/assets/${asset.id}`);
          message.success($t("删除成功"));
          assetSel.setSelected((keys) => keys.filter((k) => k !== asset.id));
          refresh();
        } catch (err) {
          reportError(err, $t("删除失败"));
        }
      },
    });
  };

  const [tagModalOpen, setTagModalOpen] = useState(false);
  const [tagDraft, setTagDraft] = useState<string[]>([]);
  const [tagSaving, setTagSaving] = useState(false);

  const handleBatchDelete = () => {
    if (!assetSel.selected.length) return;
    Modal.confirm({
      title: $t("确认删除选中的 {0} 个资产?", assetSel.selected.length),
      content: $t("此操作不可恢复"),
      okText: $t("删除"),
      okType: "danger",
      cancelText: $t("取消"),
      onOk: async () => {
        try {
          const { data } = await batchAssets({ action: "delete", ids: assetSel.selected });
          message.success($t("已删除 {0} 个资产", data.ok ?? assetSel.selected.length));
          assetSel.clear();
          refresh();
        } catch (err) {
          reportError(err, $t("删除失败"));
        }
      },
    });
  };

  const handleBatchTags = async () => {
    if (!tagDraft.length) return;
    setTagSaving(true);
    try {
      const { data } = await batchAssets({ action: "add_tags", ids: assetSel.selected, tags: tagDraft });
      message.success($t("已为 {0} 个资产添加标签", data.ok ?? assetSel.selected.length));
      setTagModalOpen(false);
      setTagDraft([]);
      assetSel.clear();
      refresh();
    } catch (err) {
      reportError(err, $t("添加标签失败"));
    } finally {
      setTagSaving(false);
    }
  };

  const handleExportSelected = async (format: "csv" | "json" = "csv") => {
    const ids = assetSel.selected.map((id) => Number(id)).filter((n) => n > 0);
    if (!ids.length) {
      message.warning($t("请先选择要导出的资产"));
      return;
    }
    try {
      const name = await exportAssets({ ids, format });
      message.success($t("已导出 {0}", name));
    } catch (err) {
      reportError(err, $t("导出失败"));
    }
  };

  const handleExportAll = async (format: "csv" | "json" = "csv") => {
    try {
      let name: string;
      if (!isSearchMode && currentProjectId) {
        name = await exportProject(currentProjectId, format);
      } else {
        name = await exportAssets({ query: urlQuery, format });
      }
      message.success($t("已导出全部匹配结果（最多 50000 条）: {0}", name));
    } catch (err) {
      reportError(err, $t("导出失败"));
    }
  };

  const assetSelectionBar = (
    <SelectionBar count={assetSel.selected.length} onClear={assetSel.clear}>
      <Button size="small" onClick={() => void handleExportSelected("csv")}>{$t("导出选中 CSV")}</Button>
      <Button size="small" onClick={() => void handleExportSelected("json")}>{$t("导出选中报告")}</Button>
      {perm.canWrite && (
        <>
          <Button size="small" onClick={() => { setTagDraft([]); setTagModalOpen(true); }}>{$t("添加标签")}</Button>
          <Button size="small" danger icon={<DeleteOutlined />} onClick={handleBatchDelete}>{$t("删除")}</Button>
        </>
      )}
    </SelectionBar>
  );

  const renderActions = (asset: V1Asset) => (
    <RowActions
      actions={[
        { key: "detail", label: $t("详情"), onClick: () => navigate(`/assets/${asset.id}`) },
        ...(perm.canWrite
          ? [
              { key: "edit", label: $t("编辑"), onClick: () => openEditModal(asset) },
              { key: "delete", label: $t("删除"), danger: true, onClick: () => confirmDeleteAsset(asset) },
            ]
          : []),
      ]}
    />
  );

  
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
        <ColumnPickerButton
          columns={ASSET_PICKABLE}
          visible={columnPicker.visible}
          onChange={columnPicker.setVisible}
          onReset={columnPicker.reset}
        />
        <Button onClick={() => void handleExportAll("csv")}>{$t("导出全部 CSV")}</Button>
        <Button onClick={() => void handleExportAll("json")}>{$t("导出全部 JSON")}</Button>
      </Space>
    </div>
  );

  const assetTable = (
    <>
      {tableToolbar}
      {assetSelectionBar}
      <Table<V1Asset>
        rowKey={(r) => r.id}
        dataSource={tableData}
        loading={loading}
        scroll={{ x: "max-content" }}
        rowSelection={assetSel.rowSelection}
        pagination={{
          current: serverMode ? page : projectPage,
          pageSize,
          total: totalCount,
          showSizeChanger: true,
          pageSizeOptions: PAGE_SIZE_OPTIONS,
          showTotal: (t) => $t("共 {0} 个资产", t),
          onChange: handlePageChange,
        }}
        className="compact-table asset-table"
        size="middle"
        columns={pickColumns([
          {
            title: "IP",
            dataIndex: "ip",
            key: "ip",
            width: 140,
            ellipsis: { showTitle: false },
            render: (v?: string, r?: V1Asset) => <EllipsisText value={v} to={r ? `/assets/${r.id}` : undefined} />,
          },
          {
            title: $t("域名"),
            dataIndex: "domain",
            key: "domain",
            width: 200,
            ellipsis: { showTitle: false },
            render: (v?: string, r?: V1Asset) => <EllipsisText value={v} to={r ? `/assets/${r.id}` : undefined} />,
          },
          {
            title: $t("端口"),
            key: "port",
            width: 90,
            ellipsis: { showTitle: false },
            render: (_: unknown, r: V1Asset) => <EllipsisText value={contextPort(r)} />,
          },
          {
            title: $t("服务"),
            key: "service",
            width: 130,
            ellipsis: { showTitle: false },
            render: (_: unknown, r: V1Asset) => <EllipsisText value={contextService(r)} />,
          },
          {
            title: $t("标题"),
            key: "title",
            width: 200,
            ellipsis: { showTitle: false },
            render: (_: unknown, r: V1Asset) => <EllipsisText value={contextTitle(r)} />,
          },
          {
            title: $t("国家"),
            key: "country",
            width: 150,
            ellipsis: true,
            className: "cell-nowrap",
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
            width: 200,
            render: (_: unknown, r: V1Asset) => renderSourceTasks(r),
          },
          ...resultCountColumns<V1Asset>(),
          {
            title: $t("首次发现"),
            dataIndex: "create_time",
            key: "create_time",
            width: 170,
            className: "cell-nowrap",
            render: (v?: string) => formatTime(v),
          },
          {
            title: $t("操作"),
            key: "actions",
            fixed: "right" as const,
            width: 130,
            className: "cell-nowrap",
            render: (_: unknown, r: V1Asset) => renderActions(r),
          },
        ], ASSET_PICKABLE, columnPicker.visible)}
      />
    </>
  );

  const assetCards = (
    <>
      {tableToolbar}
      {assetSelectionBar}
      {loading ? (
        <div className="page-center" style={{ padding: 80 }}>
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
                  <Space size={8} style={{ maxWidth: "100%" }}>
                  <Checkbox
                    checked={assetSel.selected.includes(asset.id)}
                    onChange={(e) => assetSel.rowSelection.onSelect(asset, e.target.checked, [], e.nativeEvent)}
                    onClick={(e) => e.stopPropagation()}
                  />
                  <Link to={`/assets/${asset.id}`} style={{ minWidth: 0, maxWidth: "100%" }}>
                    <Text strong ellipsis={{ tooltip: asset.domain || asset.ip || `#${asset.id}` }} style={{ maxWidth: 180 }}>
                      {asset.domain || asset.ip || `#${asset.id}`}
                    </Text>
                  </Link>
                  </Space>
                }
              >
                <Space orientation="vertical" size={6} style={{ width: "100%", fontSize: 12 }}>
                  <div><Text type="secondary">IP: </Text>{asset.ip || "-"}</div>
                  <div><Text type="secondary">{$t("端口:")} </Text>{contextPort(asset) || "-"}</div>
                  <div><Text type="secondary">{$t("服务:")} </Text>{contextService(asset) || "-"}</div>
                  <div><Text type="secondary">{$t("标题:")} </Text>{contextTitle(asset) || "-"}</div>
                  <div><Text type="secondary">{$t("国家:")} </Text>{renderCountry(asset)}</div>
                  <div><Text type="secondary">{$t("标签:")} </Text>{renderAssetTags(asset)}</div>
                  <div><Text type="secondary">{$t("来源任务:")} </Text>{renderSourceTasks(asset)}</div>
                  <div><Text type="secondary">{$t("首次发现:")} </Text>{formatTime(asset.create_time)}</div>
                </Space>
                <div style={{ marginTop: 12, textAlign: "right" }}>{renderActions(asset)}</div>
              </Card>
            </Col>
          ))}
        </Row>
      )}
      <div style={{ marginTop: 16, display: "flex", justifyContent: "flex-end" }}>
        <Pagination
          current={serverMode ? page : projectPage}
          pageSize={pageSize}
          total={totalCount}
          showSizeChanger
          pageSizeOptions={PAGE_SIZE_OPTIONS}
          showTotal={(t) => $t("共 {0} 个资产", t)}
          onChange={handlePageChange}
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
    <div className="page-fill">
      <PageHeader
        icon={<DatabaseOutlined />}
        title={$t("资产中心")}
        badge={
          routeParams.taskId ? (
            <Link to={`/tasks/${routeParams.taskId}`}>
              <Tag color="blue">{$t("任务 #{0}", routeParams.taskId)}</Tag>
            </Link>
          ) : undefined
        }
        extra={
          <Space size={10} wrap>
            <Space size={6}>
              <Text type="secondary">{$t("当前项目")}</Text>
              <Select
                style={{ width: 190 }}
                placeholder={$t("全部项目")}
                value={currentProjectId ?? undefined}
                allowClear
                loading={projectsQuery.isLoading}
                options={(projectsQuery.data ?? []).map((p) => ({ value: p.id, label: p.name }))}
                onChange={handleProjectChange}
              />
            </Space>
            <Input.Search
              style={{ width: 340, maxWidth: "100%" }}
              placeholder={$t("DSL 搜索,如 ip=\"1.2.3.4\" && country_code=\"US\"")}
              enterButton={$t("搜索")}
              allowClear
              value={searchInput}
              onChange={(e) => setSearchInput(e.target.value)}
              onSearch={handleSearch}
            />
            {perm.canWrite && <Button icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>{$t("导入结果")}</Button>}
            {perm.canWrite && <Button type="primary" icon={<PlusOutlined />} onClick={openCreateModal}>{$t("新增资产")}</Button>}
            <ViewModeSegmented value={viewMode} onChange={setViewMode} />
          </Space>
        }
      />

      <ImportResultsModal open={importOpen} onClose={() => setImportOpen(false)} onImported={refresh} />

      {}
      <StatChips items={statItems} loading={projectsQuery.isLoading} />

      {}
      <Card className="page-fill-card" styles={{ body: { padding: 16 } }}>
        <Tabs
          className="fill-tabs"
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

      {}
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
      <Modal
        open={tagModalOpen}
        title={$t("为选中资产添加标签")}
        okText={$t("添加")}
        cancelText={$t("取消")}
        confirmLoading={tagSaving}
        onOk={() => void handleBatchTags()}
        onCancel={() => setTagModalOpen(false)}
        destroyOnHidden
      >
        <Select
          mode="tags"
          style={{ width: "100%" }}
          value={tagDraft}
          onChange={setTagDraft}
          tokenSeparators={[","]}
          placeholder={$t("输入标签后回车,可添加多个")}
        />
      </Modal>
    </div>
  );
}

export default AssetListPage;
