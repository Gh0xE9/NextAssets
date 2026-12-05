import { useCallback, useEffect, useMemo, useState } from "react";
import { Link, useSearchParams } from "react-router-dom";
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Descriptions,
  Empty,
  Input,
  Popconfirm,
  Select,
  Space,
  Table,
  Tabs,
  Tag,
  Tooltip,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  ApartmentOutlined,
  ClearOutlined,
  GlobalOutlined,
  LinkOutlined,
  SearchOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import EquityGraph from "../components/EquityGraph";
import PageHeader from "../components/PageHeader";
import TaskCreateModal, { emitTaskCreated } from "../components/TaskCreateModal";
import { reportError } from "../api/client";
import {
  clearIntelHistory,
  getIntelStatus,
  listIntelHistory,
  queryEquity,
  queryICP,
  type EquityResult,
  type ICPRecord,
  type ICPResult,
  type IntelAssetMatch,
  type IntelQueryLog,
  type IntelStatus,
} from "../api/intel";
import { usePerm } from "../hooks/usePerm";
import { useRowSelection } from "../hooks/useRowSelection";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";

const { Text, Paragraph } = Typography;

const PROVIDER_LABEL: Record<string, string> = {
  qichacha: $t("企查查"),
  tianyancha: $t("天眼查"),
};

function providerName(p: string) {
  return PROVIDER_LABEL[p] ?? p;
}

// A filed "domain" cell may list several hosts separated by ; , | or spaces.
// IMPORTANT: never split on "." because dots are domain separators!
function splitDomains(v: string | undefined): string[] {
  const out: string[] = [];
  for (const part of (v ?? "").split(/[;,|/\s，；]+/)) {
    const d = part.trim().toLowerCase().replace(/^www\./, "");
    if (d && !out.includes(d)) out.push(d);
  }
  return out;
}

function NotConfigured({ admin }: { admin: boolean }) {
  return (
    <Alert
      type="warning"
      showIcon
      style={{ padding: "4px 12px" }}
      title={
        <span>
          {admin ? (
            <>
              {$t("尚未配置企业情报数据源凭证，")}
              <Link to="/settings?tab=intel">{$t("前往系统设置")}</Link>
            </>
          ) : (
            $t("尚未配置企业情报数据源凭证，请联系管理员在系统设置中配置")
          )}
        </span>
      }
    />
  );
}

function QueryHistory({ refreshKey }: { refreshKey: number }) {
  const [rows, setRows] = useState<IntelQueryLog[]>([]);
  const [total, setTotal] = useState(0);
  const [loading, setLoading] = useState(false);
  const perm = usePerm();

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listIntelHistory(30, 0);
      setRows(res.data.items || []);
      setTotal(res.data.total || 0);
    } catch (e) {
      reportError(e);
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    void load();
  }, [load, refreshKey]);

  const columns: ColumnsType<IntelQueryLog> = [
    {
      title: $t("时间"),
      dataIndex: "created_at",
      width: 170,
      render: (v: string) => formatDateTime(v),
    },
    { title: $t("用户"), dataIndex: "username", width: 110, ellipsis: true },
    {
      title: $t("类型"),
      dataIndex: "kind",
      width: 90,
      render: (v: string) => (v === "icp" ? $t("ICP 备案") : $t("股权穿透")),
    },
    { title: $t("关键字"), dataIndex: "keyword", ellipsis: true },
    {
      title: $t("数据源"),
      dataIndex: "provider",
      width: 100,
      render: (v: string) => providerName(v),
    },
    {
      title: $t("结果"),
      dataIndex: "status",
      width: 110,
      render: (s: string, r: IntelQueryLog) => {
        if (s === "cached") return <Tag color="default">{$t("缓存命中")}</Tag>;
        if (s === "error") {
          return (
            <Tooltip title={r.error}>
              <Tag color="error">{$t("失败")}</Tag>
            </Tooltip>
          );
        }
        return <Tag color="success">{$t("{0} 条", r.count)}</Tag>;
      },
    },
    {
      title: $t("耗时"),
      dataIndex: "duration_ms",
      width: 90,
      render: (v: number) => (v ? `${v} ms` : "—"),
    },
  ];

  return (
    <Card
      size="small"
      className="page-static"
      style={{ marginTop: 12 }}
      title={$t("查询记录") + ` (${total})`}
      extra={
        perm.isAdmin ? (
          <Popconfirm
            title={$t("确定清空查询记录?")}
            onConfirm={() => void clearIntelHistory().then(load).catch(reportError)}
          >
            <Button size="small" icon={<ClearOutlined />}>
              {$t("清空")}
            </Button>
          </Popconfirm>
        ) : undefined
      }
    >
      <Paragraph type="secondary" style={{ marginTop: 0, marginBottom: 8, fontSize: 12 }}>
        {$t("数据源按次计费。同一关键字 24 小时内重复查询走本地缓存，不重复计费；勾选「强制刷新」会重新向数据源查询。")}
      </Paragraph>
      <Table
        size="small"
        rowKey="id"
        loading={loading}
        dataSource={rows}
        columns={columns}
        pagination={false}
        scroll={{ x: 900 }}
        locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("暂无查询记录")} /> }}
      />
    </Card>
  );
}

interface IcpRow {
  key: string;
  rec: ICPRecord;
}

function IcpTab({ status, onQueried }: { status: IntelStatus | null; onQueried: () => void }) {
  const perm = usePerm();
  const [keyword, setKeyword] = useState("");
  const [refresh, setRefresh] = useState(false);
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<ICPResult | null>(null);
  const [scanOpen, setScanOpen] = useState(false);
  const [prefill, setPrefill] = useState("");

  const rows = useMemo<IcpRow[]>(() => (result?.records ?? []).map((rec, idx) => ({ key: String(idx), rec })), [result]);
  const selection = useRowSelection<IcpRow>(rows, (r) => r.key);

  const lookup = async () => {
    const k = keyword.trim();
    if (!k) {
      message.warning($t("请输入企业名称或域名"));
      return;
    }
    setLoading(true);
    try {
      const res = await queryICP({ keyword: k, refresh });
      setResult(res.data);
      selection.clear();
      onQueried();
    } catch (e) {
      reportError(e, $t("查询失败"));
    } finally {
      setLoading(false);
    }
  };

  const allDomains = useMemo(() => {
    const out: string[] = [];
    for (const r of result?.records ?? []) for (const d of splitDomains(r.domain)) if (!out.includes(d)) out.push(d);
    return out;
  }, [result]);

  const openScan = (domains: string[]) => {
    const uniq = Array.from(new Set(domains.filter(Boolean)));
    if (!uniq.length) {
      message.warning($t("没有可扫描的域名"));
      return;
    }
    setPrefill(uniq.join("\n"));
    setScanOpen(true);
  };

  const matchByDomain = useMemo(() => {
    const m = new Map<string, IntelAssetMatch>();
    for (const a of result?.asset_matches ?? []) m.set(a.domain.toLowerCase(), a);
    return m;
  }, [result]);

  const columns: ColumnsType<IcpRow> = [
    {
      title: $t("备案号"),
      dataIndex: ["rec", "license_no"],
      width: 200,
      render: (v: string) => (
        <Text copyable={{ text: v }} style={{ fontFamily: "var(--font-mono, monospace)" }}>
          {v || "—"}
        </Text>
      ),
    },
    {
      title: $t("域名"),
      dataIndex: ["rec", "domain"],
      render: (v: string) => {
        const domains = splitDomains(v);
        if (!domains.length) return "—";
        return (
          <Space orientation="vertical" size={0}>
            {domains.map((d) => {
              const hit = matchByDomain.get(d);
              return (
                <div key={d}>
                  <Text style={{ fontFamily: "var(--font-mono, monospace)" }}>{d}</Text>
                  {hit && (
                    <Link to={`/assets/${hit.asset_id}`} style={{ marginLeft: 8 }}>
                      <Tag color="blue" style={{ marginInlineEnd: 0 }}>
                        <LinkOutlined /> {$t("已在资产中心")} {hit.ip}
                      </Tag>
                    </Link>
                  )}
                </div>
              );
            })}
          </Space>
        );
      },
    },
    { title: $t("网站名称"), dataIndex: ["rec", "site_name"], ellipsis: true, render: (v: string) => v || "—" },
    { title: $t("主办单位"), dataIndex: ["rec", "owner"], ellipsis: true, render: (v: string) => v || "—" },
    { title: $t("性质"), dataIndex: ["rec", "nature"], width: 90, render: (v: string) => (v ? <Tag>{v}</Tag> : "—") },
    { title: $t("审核日期"), dataIndex: ["rec", "publish_date"], width: 120, render: (v: string) => v || "—" },
    {
      title: $t("网址"),
      dataIndex: ["rec", "site_url"],
      width: 180,
      ellipsis: true,
      render: (v: string) =>
        v ? (
          <Tooltip title={v}>
            <Text style={{ fontFamily: "var(--font-mono, monospace)" }}>{v}</Text>
          </Tooltip>
        ) : (
          "—"
        ),
    },
  ];

  return (
    <>
      <Card size="small" className="page-static">
        <Paragraph type="secondary" style={{ marginTop: 0 }}>
          {$t("输入主办单位名称可拉取该企业全部备案网站，域名可直接下发扫描；也支持按域名反查备案主体。")}
        </Paragraph>
        <Space.Compact style={{ width: "100%", maxWidth: 720 }}>
          <Input
            size="large"
            prefix={<GlobalOutlined style={{ color: "var(--na-text-3)" }} />}
            placeholder={$t("企业名称，如：腾讯科技（深圳）有限公司；或域名，如：example.com")}
            value={keyword}
            onChange={(e) => setKeyword(e.target.value)}
            onPressEnter={() => void lookup()}
            allowClear
          />
          <Button size="large" type="primary" icon={<SearchOutlined />} loading={loading} onClick={() => void lookup()}>
            {$t("查询")}
          </Button>
        </Space.Compact>
        <div style={{ marginTop: 10, display: "flex", gap: 12, alignItems: "center", flexWrap: "wrap" }}>
          <Checkbox checked={refresh} onChange={(e) => setRefresh(e.target.checked)}>
            {$t("强制刷新（忽略 24 小时缓存）")}
          </Checkbox>
          {status && !status.configured && <NotConfigured admin={perm.isAdmin} />}
          {status?.configured && (
            <Text type="secondary">
              {$t("数据源")}: <b>{providerName(status.provider)}</b>
            </Text>
          )}
          {status?.provider === "qichacha" && (
            <Text type="secondary">{$t("企查查的备案接口按企业查询；按域名反查请切换到天眼查。")}</Text>
          )}
        </div>
      </Card>

      {result && (
        <Card
          size="small"
          className="page-static"
          style={{ marginTop: 12 }}
          title={
            <Space wrap>
              <span>{result.company || result.keyword}</span>
              <Tag color={result.by === "domain" ? "geekblue" : "green"}>
                {result.by === "domain" ? $t("按域名") : $t("按企业")}
              </Tag>
              <Tag>{providerName(result.provider)}</Tag>
              {result.cached && <Tag color="default">{$t("缓存")}</Tag>}
              <Text type="secondary" style={{ fontWeight: 400 }}>
                {$t("更新于 {0}", formatDateTime(result.fetched_at))}
              </Text>
            </Space>
          }
          extra={
            perm.canWrite && allDomains.length > 0 ? (
              <Space>
                <Tooltip title={$t("将所选记录的域名下发为扫描任务")}>
                  <Button
                    size="small"
                    icon={<ThunderboltOutlined />}
                    disabled={!selection.selected.length}
                    onClick={() =>
                      openScan(
                        selection.selected.flatMap((k) => splitDomains(rows[Number(k)]?.rec.domain))
                      )
                    }
                  >
                    {$t("扫描所选")}
                  </Button>
                </Tooltip>
                <Button size="small" type="primary" icon={<ThunderboltOutlined />} onClick={() => openScan(allDomains)}>
                  {$t("扫描全部域名")} ({allDomains.length})
                </Button>
              </Space>
            ) : undefined
          }
        >
          {rows.length === 0 ? (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("未查询到备案记录")} />
          ) : (
            <>
              <Descriptions size="small" column={{ xs: 1, md: 3 }} style={{ marginBottom: 8 }}>
                <Descriptions.Item label={$t("备案网站")}>{rows.length}</Descriptions.Item>
                <Descriptions.Item label={$t("可扫描域名")}>{allDomains.length}</Descriptions.Item>
                <Descriptions.Item label={$t("已在资产中心")}>{result.asset_matches?.length ?? 0}</Descriptions.Item>
              </Descriptions>
              <Table
                size="small"
                rowKey="key"
                dataSource={rows}
                columns={columns}
                pagination={rows.length > 20 ? { pageSize: 20, size: "small" } : false}
                scroll={{ x: 1000 }}
                rowSelection={perm.canWrite ? selection.rowSelection : undefined}
              />
            </>
          )}
        </Card>
      )}

      <TaskCreateModal
        open={scanOpen}
        onClose={() => {
          setScanOpen(false);
          setPrefill("");
          emitTaskCreated();
        }}
        initialTargets={prefill}
      />
    </>
  );
}

function EquityTab({ status, onQueried }: { status: IntelStatus | null; onQueried: () => void }) {
  const perm = usePerm();
  const [company, setCompany] = useState("");
  const [level, setLevel] = useState(4);
  const [refresh, setRefresh] = useState(false);
  const [loading, setLoading] = useState(false);
  const [result, setResult] = useState<EquityResult | null>(null);
  const [trail, setTrail] = useState<string[]>([]);

  const lookup = useCallback(
    async (name: string) => {
      const k = name.trim();
      if (!k) {
        message.warning($t("请输入企业名称"));
        return;
      }
      setLoading(true);
      try {
        const res = await queryEquity({ company: k, level, refresh });
        setResult(res.data);
        setCompany(k);
        setTrail((prev) => (prev[prev.length - 1] === k ? prev : [...prev, k]));
        onQueried();
      } catch (e) {
        reportError(e, $t("查询失败"));
      } finally {
        setLoading(false);
      }
    },
    [level, refresh, onQueried]
  );

  const isDown = result?.direction === "down";
  const levelLocked = status?.provider === "tianyancha";

  return (
    <>
      <Card size="small" className="page-static">
        <Paragraph type="secondary" style={{ marginTop: 0 }}>
          {$t("以企业为中心展示股权关系图，箭头由持股方指向被投企业；点击节点可继续穿透该企业，不同层级以颜色区分。")}
        </Paragraph>
        <Space wrap style={{ width: "100%" }}>
          <Input
            size="large"
            style={{ width: 420, maxWidth: "100%" }}
            prefix={<ApartmentOutlined style={{ color: "var(--na-text-3)" }} />}
            placeholder={$t("企业名称，如：腾讯科技（深圳）有限公司")}
            value={company}
            onChange={(e) => setCompany(e.target.value)}
            onPressEnter={() => void lookup(company)}
            allowClear
          />
          <Select
            size="large"
            style={{ width: 150 }}
            value={level}
            onChange={setLevel}
            options={[1, 2, 3, 4].map((n) => ({ value: n, label: $t("穿透 {0} 层", n) }))}
            disabled={levelLocked}
          />
          <Button size="large" type="primary" icon={<SearchOutlined />} loading={loading} onClick={() => void lookup(company)}>
            {$t("查询")}
          </Button>
          <Checkbox checked={refresh} onChange={(e) => setRefresh(e.target.checked)}>
            {$t("强制刷新")}
          </Checkbox>
          {status && !status.configured && <NotConfigured admin={perm.isAdmin} />}
          {status?.provider === "tianyancha" && (
            <Text type="secondary">{$t("天眼查返回实际控制权投资链，穿透层数由接口决定。")}</Text>
          )}
        </Space>
        {trail.length > 0 && (
          <div style={{ marginTop: 10, display: "flex", gap: 6, flexWrap: "wrap", alignItems: "center" }}>
            <Text type="secondary">{$t("查询路径")}:</Text>
            {trail.map((t, i) => (
              <Tag
                key={`${t}-${i}`}
                color={i === trail.length - 1 ? "blue" : "default"}
                style={{ cursor: i === trail.length - 1 ? "default" : "pointer" }}
                onClick={() => {
                  if (i !== trail.length - 1) void lookup(t);
                }}
              >
                {t}
              </Tag>
            ))}
            <Button size="small" type="text" icon={<ClearOutlined />} onClick={() => setTrail([])}>
              {$t("清除")}
            </Button>
          </div>
        )}
      </Card>

      {result && (
        <Card
          size="small"
          className="page-static"
          style={{ marginTop: 12 }}
          title={
            <Space wrap>
              <span>{result.root?.name || result.keyword}</span>
              <Tag color={isDown ? "green" : "geekblue"}>{isDown ? $t("对外投资穿透") : $t("实际控制权")}</Tag>
              <Tag>{providerName(result.provider)}</Tag>
              {result.cached && <Tag color="default">{$t("缓存")}</Tag>}
            </Space>
          }
          extra={
            <Space size={16}>
              <Text type="secondary">{$t("节点")} {result.node_count}</Text>
              <Text type="secondary">{$t("深度")} {result.depth}</Text>
              <Text type="secondary">{$t("更新于 {0}", formatDateTime(result.fetched_at))}</Text>
            </Space>
          }
        >
          <EquityGraph result={result} onSelect={(name) => void lookup(name)} />
        </Card>
      )}
    </>
  );
}

export default function IntelPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const [status, setStatus] = useState<IntelStatus | null>(null);
  const [refreshKey, setRefreshKey] = useState(0);
  const tab = searchParams.get("tab") === "equity" ? "equity" : "icp";

  useEffect(() => {
    getIntelStatus()
      .then((res) => setStatus(res.data))
      .catch(() => undefined);
  }, []);

  const onQueried = useCallback(() => setRefreshKey((k) => k + 1), []);

  return (
    <div className="page-fill">
      <PageHeader
        icon={<ApartmentOutlined />}
        title={$t("企业情报")}
        subtitle={$t("ICP 备案与股权穿透；按企业拉取备案域名后可直接下发扫描。")}
      />

      <Tabs
        activeKey={tab}
        onChange={(k) => setSearchParams({ tab: k }, { replace: true })}
        items={[
          {
            key: "icp",
            label: (
              <span>
                <GlobalOutlined /> {$t("ICP 备案查询")}
              </span>
            ),
            children: <IcpTab status={status} onQueried={onQueried} />,
          },
          {
            key: "equity",
            label: (
              <span>
                <ApartmentOutlined /> {$t("股权穿透")}
              </span>
            ),
            children: <EquityTab status={status} onQueried={onQueried} />,
          },
        ]}
      />

      <QueryHistory refreshKey={refreshKey} />
    </div>
  );
}
