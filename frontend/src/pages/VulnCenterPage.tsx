import { useCallback, useEffect, useMemo, useState } from "react";
import { useNavigate } from "react-router-dom";
import {
  Button,
  Card,
  Col,
  Empty,
  Input,
  Row,
  Select,
  Space,
  Table,
  Tag,
  Typography,
} from "antd";
import type { ColumnsType, TablePaginationConfig } from "antd/es/table";
import { BugOutlined, DownloadOutlined, ReloadOutlined, SearchOutlined } from "@ant-design/icons";
import { reportError } from "../api/client";
import { listProjectsV1, type DistProject } from "../api/dist";
import { listVulns, vulnExportUrl, type VulnRow } from "../api/vulns";
import EllipsisText from "../components/EllipsisText";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";

const { Text } = Typography;

function riskColor(v?: string) {
  const s = (v || "").toLowerCase();
  if (s === "critical" || s === "危急" || s === "严重") return "magenta";
  if (s === "high" || s === "高" || s === "critical") return "red";
  if (s === "medium" || s === "中") return "orange";
  return "gold";
}

function statusLabel(s: number) {
  if (s === 0) return $t("已验证");
  if (s === 2) return $t("验证失败");
  return $t("待验证");
}

function assetLabel(r: VulnRow) {
  const host = r.asset_domain || r.asset_ip || "";
  if (r.asset_port) return host ? `${host}:${r.asset_port}` : `:${r.asset_port}`;
  return host;
}

export default function VulnCenterPage() {
  const navigate = useNavigate();
  const [loading, setLoading] = useState(false);
  const [rows, setRows] = useState<VulnRow[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [q, setQ] = useState("");
  const [appliedQ, setAppliedQ] = useState("");
  const [risk, setRisk] = useState<string | undefined>();
  const [service, setService] = useState<string | undefined>();
  const [projectId, setProjectId] = useState<string | undefined>();
  const [projects, setProjects] = useState<DistProject[]>([]);
  const [sort, setSort] = useState("id");
  const [order, setOrder] = useState<"asc" | "desc">("desc");

  useEffect(() => {
    listProjectsV1()
      .then((res) => {
        const data = res.data as { list?: DistProject[] } | DistProject[];
        setProjects(Array.isArray(data) ? data : data.list || []);
      })
      .catch(() => undefined);
  }, []);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listVulns({
        q: appliedQ || undefined,
        risk: risk || undefined,
        service: service || undefined,
        project_id: projectId || undefined,
        sort,
        order,
        page,
        page_size: pageSize,
      });
      setRows(res.data?.list || []);
      setTotal(res.data?.total || 0);
    } catch (err) {
      reportError(err, $t("加载漏洞列表失败"));
    } finally {
      setLoading(false);
    }
  }, [appliedQ, risk, service, projectId, sort, order, page, pageSize]);

  useEffect(() => {
    void load();
  }, [load]);

  const columns: ColumnsType<VulnRow> = useMemo(
    () => [
      {
        title: $t("漏洞"),
        dataIndex: "name",
        key: "name",
        ellipsis: true,
        render: (_: unknown, r: VulnRow) => <EllipsisText value={r.name} />,
      },
      {
        title: $t("类型"),
        dataIndex: "service",
        key: "service",
        width: 120,
        ellipsis: true,
        render: (v: string, r: VulnRow) => <EllipsisText value={v || r.service} />,
      },
      {
        title: $t("风险"),
        dataIndex: "risk",
        key: "risk",
        width: 90,
        sorter: true,
        render: (v: string) => <Tag color={riskColor(v)}>{v || "—"}</Tag>,
      },
      {
        title: $t("资产"),
        key: "asset",
        ellipsis: true,
        render: (_: unknown, r: VulnRow) =>
          r.asset_id ? (
            <EllipsisText value={assetLabel(r)} to={`/assets/${r.asset_id}`} />
          ) : (
            <EllipsisText value="" />
          ),
      },
      {
        title: $t("服务"),
        dataIndex: "service",
        key: "svc2",
        width: 110,
        ellipsis: true,
        render: (v: string) => <EllipsisText value={v} />,
      },
      {
        title: $t("项目"),
        key: "project",
        width: 140,
        ellipsis: true,
        render: (_: unknown, r: VulnRow) =>
          r.project_id ? (
            <EllipsisText value={r.project_name || $t("项目 #{0}", r.project_id)} to={`/projects/${r.project_id}`} />
          ) : (
            <EllipsisText value="" />
          ),
      },
      {
        title: $t("来源任务"),
        key: "task",
        ellipsis: true,
        render: (_: unknown, r: VulnRow) =>
          r.task_id ? (
            <EllipsisText value={r.task_name || $t("任务 #{0}", r.task_id)} to={`/tasks/${r.task_id}`} />
          ) : (
            <EllipsisText value="" />
          ),
      },
      {
        title: $t("状态"),
        dataIndex: "status",
        key: "status",
        width: 100,
        render: (v: number) => <Tag>{statusLabel(v)}</Tag>,
      },
      {
        title: $t("时间"),
        dataIndex: "first_seen",
        key: "time",
        width: 170,
        sorter: true,
        className: "cell-nowrap",
        render: (v?: string | null) => formatDateTime(v),
      },
    ],
    []
  );

  const onTableChange = (pag: TablePaginationConfig, _f: unknown, sorter: any) => {
    if (pag.current) setPage(pag.current);
    if (pag.pageSize) setPageSize(pag.pageSize);
    const s = Array.isArray(sorter) ? sorter[0] : sorter;
    if (s?.order) {
      const map: Record<string, string> = { risk: "risk", time: "time", name: "name" };
      setSort(map[s.columnKey as string] || "id");
      setOrder(s.order === "ascend" ? "asc" : "desc");
    }
  };

  return (
    <div className="page-fill">
      <div className="page-toolbar">
        <div style={{ display: "flex", alignItems: "center", flexWrap: "wrap", gap: 8 }}>
          <BugOutlined style={{ fontSize: 20, color: "#64748b" }} />
          <span style={{ fontSize: 20, fontWeight: 600 }}>{$t("漏洞中心")}</span>
          <Text type="secondary">{$t("汇总所有资产上已确认的扫描命中，已去掉未证实的重复结果。")}</Text>
        </div>
        <Space wrap>
          <Button icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>
            {$t("刷新")}
          </Button>
          <Button
            icon={<DownloadOutlined />}
            href={vulnExportUrl({
              q: appliedQ || undefined,
              risk: risk || undefined,
              service: service || undefined,
              project_id: projectId || undefined,
              sort,
              order,
            })}
          >
            {$t("导出")}
          </Button>
        </Space>
      </div>

      <Card size="small" className="page-static">
        <Row gutter={[16, 12]} align="middle">
          <Col xs={24} sm={12} md={8}>
            <Input
              allowClear
              prefix={<SearchOutlined />}
              placeholder={$t("搜索名称、描述、IP 或域名")}
              value={q}
              onChange={(e) => setQ(e.target.value)}
              onPressEnter={() => {
                setPage(1);
                setAppliedQ(q.trim());
              }}
            />
          </Col>
          <Col xs={24} sm={12} md={4}>
            <Select
              allowClear
              placeholder={$t("风险")}
              style={{ width: "100%" }}
              value={risk}
              onChange={(v) => {
                setPage(1);
                setRisk(v);
              }}
              options={[
                { value: "危急", label: $t("危急") },
                { value: "高", label: $t("高") },
                { value: "中", label: $t("中") },
                { value: "低", label: $t("低") },
              ]}
            />
          </Col>
          <Col xs={24} sm={12} md={4}>
            <Input
              allowClear
              placeholder={$t("服务 / 类型，如 SSH")}
              value={service}
              onChange={(e) => setService(e.target.value || undefined)}
              onPressEnter={() => {
                setPage(1);
                void load();
              }}
              onBlur={() => setPage(1)}
            />
          </Col>
          <Col xs={24} sm={12} md={8}>
            <Select
              allowClear
              showSearch
              optionFilterProp="label"
              placeholder={$t("全部项目")}
              style={{ width: "100%" }}
              value={projectId}
              onChange={(v) => {
                setPage(1);
                setProjectId(v);
              }}
              options={projects.map((p) => ({ value: String(p.id), label: p.name }))}
            />
          </Col>
        </Row>
      </Card>

      <Card className="page-fill-card">
        <Table
          rowKey={(r) => `${r.id}-${r.asset_id ?? 0}`}
          loading={loading}
          dataSource={rows}
          columns={columns}
          scroll={{ x: 1100 }}
          locale={{ emptyText: <Empty description={$t("暂无已确认的漏洞")} /> }}
          onRow={(r) => ({
            style: { cursor: "pointer" },
            onClick: (e) => {
              const t = e.target as HTMLElement;
              if (t.closest("a")) return;
              if (r.asset_id) navigate(`/assets/${r.asset_id}?tab=vulns`);
            },
          })}
          pagination={{
            current: page,
            pageSize,
            total,
            showSizeChanger: true,
            showTotal: (n) => $t("共 {0} 条", n),
          }}
          onChange={onTableChange}
        />
      </Card>
    </div>
  );
}
