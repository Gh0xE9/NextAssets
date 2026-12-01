import { useCallback, useEffect, useMemo, useState } from "react";
import {
  Alert,
  Button,
  Card,
  Checkbox,
  Col,
  Form,
  Input,
  InputNumber,
  Row,
  Select,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import {
  CloudDownloadOutlined,
  DeleteOutlined,
  ReloadOutlined,
  SearchOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { reportError } from "../api";
import {
  countPassive,
  deletePassiveJob,
  getPassiveJob,
  listPassiveAssets,
  listPassiveJobs,
  pullPassive,
  resolvePassiveTargets,
  type CountResult,
  type PassiveAsset,
  type PassiveJob,
  type PassivePlatform,
} from "../api/passive";
import TaskCreateModal, { emitTaskCreated } from "../components/TaskCreateModal";
import { useRowSelection } from "../hooks/useRowSelection";
import SelectionBar from "../components/SelectionBar";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";

const { Title, Text, Paragraph } = Typography;
const { TextArea } = Input;

const PLATFORMS: { value: PassivePlatform; label: string; hint: string }[] = [
  { value: "fofa", label: "FOFA", hint: 'domain="gh0xe9.top"' },
  { value: "hunter", label: "Hunter", hint: 'domain="gh0xe9.top"' },
  { value: "quake", label: "Quake", hint: 'domain:"gh0xe9.top"' },
];

function PassiveMappingPage() {
  const [selected, setSelected] = useState<PassivePlatform[]>(["fofa"]);
  const [queries, setQueries] = useState<Record<string, string>>({
    fofa: 'domain="gh0xe9.top"',
    hunter: 'domain="gh0xe9.top"',
    quake: 'domain:"gh0xe9.top"',
  });
  const [counts, setCounts] = useState<CountResult[]>([]);
  const [counting, setCounting] = useState(false);
  const [pullSize, setPullSize] = useState(20);
  const [pulling, setPulling] = useState(false);
  const [jobs, setJobs] = useState<PassiveJob[]>([]);
  const [jobsTotal, setJobsTotal] = useState(0);
  const [activeJobId, setActiveJobId] = useState<number | null>(null);
  const [assets, setAssets] = useState<PassiveAsset[]>([]);
  const [assetsTotal, setAssetsTotal] = useState(0);
  const [loadingJobs, setLoadingJobs] = useState(false);
  const [loadingAssets, setLoadingAssets] = useState(false);
  const [assetPage, setAssetPage] = useState(1);
  const assetPageSize = 20;
  const [scanOpen, setScanOpen] = useState(false);
  const [prefillTargets, setPrefillTargets] = useState<string>("");
  const selection = useRowSelection<PassiveAsset>(assets, (a) => a.id);

  const platformPayload = useMemo(
    () =>
      selected.map((p) => ({
        platform: p,
        query: (queries[p] || "").trim(),
      })),
    [selected, queries]
  );

  const loadJobs = useCallback(async () => {
    setLoadingJobs(true);
    try {
      const res = await listPassiveJobs(50, 0);
      setJobs(res.data.items || []);
      setJobsTotal(res.data.total || 0);
    } catch (e) {
      reportError(e);
    } finally {
      setLoadingJobs(false);
    }
  }, []);

  const loadAssets = useCallback(async (jobId: number, page = assetPage) => {
    setLoadingAssets(true);
    try {
      const res = await listPassiveAssets(jobId, { limit: assetPageSize, offset: (page - 1) * assetPageSize });
      setAssets(res.data.items || []);
      setAssetsTotal(res.data.total || 0);
    } catch (e) {
      reportError(e);
    } finally {
      setLoadingAssets(false);
    }
  }, [assetPage]);

  useEffect(() => {
    void loadJobs();
  }, [loadJobs]);

  useEffect(() => {
    if (activeJobId == null) return;
    void loadAssets(activeJobId, assetPage);
    const job = jobs.find((j) => j.id === activeJobId);
    if (!job || (job.status !== "pulling" && job.status !== "pending")) return;
    const t = setInterval(async () => {
      try {
        const res = await getPassiveJob(activeJobId);
        setJobs((prev) => prev.map((j) => (j.id === activeJobId ? res.data : j)));
        await loadAssets(activeJobId);
        if (res.data.status === "completed" || res.data.status === "failed") {
          clearInterval(t);
          void loadJobs();
        }
      } catch {
        /* ignore poll errors */
      }
    }, 2000);
    return () => clearInterval(t);
  }, [activeJobId]); // eslint-disable-line react-hooks/exhaustive-deps

  const onCount = async () => {
    if (selected.length === 0) {
      message.warning($t("请至少勾选一个测绘平台"));
      return;
    }
    if (platformPayload.some((p) => !p.query)) {
      message.warning($t("已勾选的平台必须填写查询语法"));
      return;
    }
    setCounting(true);
    try {
      const res = await countPassive(platformPayload);
      setCounts(res.data.results || []);
      const ok = (res.data.results || []).filter((r) => !r.error);
      if (ok.length) {
        const maxTotal = Math.max(...ok.map((r) => Number(r.total || 0)));
        setPullSize(Math.min(20, Math.max(1, maxTotal || 20)));
      }
    } catch (e) {
      reportError(e);
    } finally {
      setCounting(false);
    }
  };

  const onPull = async () => {
    if (selected.length === 0) {
      message.warning($t("请至少勾选一个测绘平台"));
      return;
    }
    if (platformPayload.some((p) => !p.query)) {
      message.warning($t("已勾选的平台必须填写查询语法"));
      return;
    }
    setPulling(true);
    try {
      const res = await pullPassive({
        platforms: platformPayload,
        size: pullSize,
        name: $t("被动测绘") + " " + new Date().toLocaleString(),
      });
      message.success($t("已开始拉取资产"));
      setActiveJobId(res.data.id);
      await loadJobs();
    } catch (e) {
      reportError(e);
    } finally {
      setPulling(false);
    }
  };

  const openScan = (targets: string[]) => {
    if (!targets.length) {
      message.warning($t("没有可扫描的 URL / IP / 域名"));
      return;
    }
    setPrefillTargets(targets.join("\n"));
    setScanOpen(true);
  };

  const resolveAndScan = async (opts: { all?: boolean; asset_ids?: number[] }) => {
    if (!activeJobId) {
      message.warning($t("请先选择一个拉取任务"));
      return;
    }
    try {
      const res = await resolvePassiveTargets({
        job_id: activeJobId,
        all: !!opts.all,
        asset_ids: opts.asset_ids,
      });
      openScan(res.data.targets || []);
    } catch (e) {
      reportError(e);
    }
  };

  const scanSelected = () => {
    const ids = selection.selected as number[];
    if (!ids.length) {
      message.warning($t("请先勾选要扫描的资产"));
      return;
    }
    void resolveAndScan({ asset_ids: ids, all: false });
  };

  const scanAll = () => {
    void resolveAndScan({ all: true });
  };

  const totalMatched = counts.reduce((s, c) => s + (c.error ? 0 : Number(c.total || 0)), 0);

  return (
    <div className="page-fill">
      <div className="page-toolbar">
        <Title level={4} style={{ margin: 0 }}>
          {$t("被动测绘")}
        </Title>
        <Space wrap>
          <Button icon={<ReloadOutlined />} onClick={() => void loadJobs()}>
            {$t("刷新")}
          </Button>
        </Space>
      </div>

      <Card size="small" className="page-static" title={$t("从 FOFA / Hunter / Quake 拉取")}>
          <Paragraph type="secondary" style={{ marginTop: 0 }}>
            {$t("先查询数量，再输入要拉取的条数。各平台语法不同，请分别填写。密钥在系统设置中配置。")}
          </Paragraph>
          <Checkbox.Group
            value={selected}
            onChange={(v) => setSelected(v as PassivePlatform[])}
            options={PLATFORMS.map((p) => ({ label: p.label, value: p.value }))}
            style={{ marginBottom: 12 }}
          />
          <Row gutter={[12, 12]}>
            {PLATFORMS.filter((p) => selected.includes(p.value)).map((p) => (
              <Col xs={24} md={8} key={p.value}>
                <Form.Item label={`${p.label} ${$t("语法")}`} style={{ marginBottom: 0 }}>
                  <TextArea
                    rows={3}
                    value={queries[p.value]}
                    placeholder={p.hint}
                    onChange={(e) => setQueries((prev) => ({ ...prev, [p.value]: e.target.value }))}
                  />
                </Form.Item>
              </Col>
            ))}
          </Row>
          <Space wrap style={{ marginTop: 12 }}>
            <Button type="default" icon={<SearchOutlined />} loading={counting} onClick={() => void onCount()}>
              {$t("查询数量")}
            </Button>
            <InputNumber
              min={1}
              max={Math.max(1, Math.min(10000, totalMatched || 10000))}
              value={pullSize}
              onChange={(v) => setPullSize(Number(v || 1))}
              addonBefore={$t("拉取数量")}
            />
            <Button type="primary" icon={<CloudDownloadOutlined />} loading={pulling} onClick={() => void onPull()}>
              {$t("拉取资产")}
            </Button>
          </Space>
          {counts.length > 0 && (
            <div style={{ marginTop: 12, display: "grid", gap: 8 }}>
              {counts.map((c) =>
                c.error ? (
                  <Alert key={c.platform} type="error" showIcon message={`${c.platform}: ${c.error}`} />
                ) : (
                  <Alert
                    key={c.platform}
                    type="success"
                    showIcon
                    message={`${c.platform}: ${$t("匹配")} ${c.total}${$t("条")}${c.quota ? ` · ${c.quota}` : ""}`}
                  />
                )
              )}
            </div>
          )}
      </Card>

        <Row gutter={[12, 12]} className="page-fill-split">
          <Col xs={24} lg={8}>
            <Card
              size="small"
              className="page-fill-card"
              title={$t("拉取任务") + ` (${jobsTotal})`}
              loading={loadingJobs}
              styles={{ body: { padding: 0 } }}
            >
              <Table
                size="small"
                rowKey="id"
                pagination={false}
                dataSource={jobs}
                scroll={{ x: "max-content" }}
                onRow={(row) => ({
                  onClick: () => {
                    setActiveJobId(row.id);
                    setAssetPage(1);
                    selection.clear();
                  },
                  style: { cursor: "pointer", background: row.id === activeJobId ? "#f8fafc" : undefined },
                })}
                columns={[
                  { title: "ID", dataIndex: "id", width: 56 },
                  {
                    title: $t("状态"),
                    dataIndex: "status",
                    width: 90,
                    render: (s: string) => <Tag>{s}</Tag>,
                  },
                  {
                    title: $t("数量"),
                    width: 80,
                    render: (_: unknown, r: PassiveJob) => `${r.actual}/${r.requested}`,
                  },
                  {
                    title: $t("平台"),
                    dataIndex: "platforms",
                    ellipsis: true,
                  },
                  {
                    title: "",
                    width: 48,
                    render: (_: unknown, r: PassiveJob) => (
                      <Button
                        size="small"
                        type="text"
                        danger
                        icon={<DeleteOutlined />}
                        onClick={(e) => {
                          e.stopPropagation();
                          void deletePassiveJob(r.id)
                            .then(() => {
                              if (activeJobId === r.id) {
                                setActiveJobId(null);
                                setAssets([]);
                              }
                              return loadJobs();
                            })
                            .catch(reportError);
                        }}
                      />
                    ),
                  },
                ]}
              />
            </Card>
          </Col>
          <Col xs={24} lg={16}>
            <Card
              size="small"
              className="page-fill-card"
              title={
                activeJobId
                  ? `${$t("资产")} #${activeJobId} (${assetsTotal})`
                  : $t("选择左侧任务查看资产")
              }
              extra={
                <Space>
                  <Button
                    size="small"
                    icon={<ThunderboltOutlined />}
                    disabled={!selection.selected.length}
                    onClick={scanSelected}
                  >
                    {$t("扫描所选")}
                  </Button>
                  <Button size="small" type="primary" disabled={!assets.length} onClick={scanAll}>
                    {$t("扫描全部")}
                  </Button>
                </Space>
              }
              loading={loadingAssets}
            >
              {selection.selected.length > 0 && (
                <SelectionBar
                  count={selection.selected.length}
                  onClear={selection.clear}
                  actions={[
                    {
                      key: "scan",
                      label: $t("下发扫描"),
                      onClick: scanSelected,
                    },
                  ]}
                />
              )}
              <Table
                size="small"
                rowKey="id"
                dataSource={assets}
                pagination={{
                  current: assetPage,
                  pageSize: assetPageSize,
                  total: assetsTotal,
                  showSizeChanger: false,
                  onChange: (page) => {
                    setAssetPage(page);
                    if (activeJobId) void loadAssets(activeJobId, page);
                  },
                }}
                scroll={{ x: 900 }}
                rowSelection={selection.rowSelection}
                columns={[
                  { title: $t("平台"), dataIndex: "platform", width: 80 },
                  { title: "IP", dataIndex: "ip", width: 140 },
                  { title: $t("端口"), dataIndex: "port", width: 70 },
                  { title: "Host", dataIndex: "host", ellipsis: true },
                  { title: $t("域名"), dataIndex: "domain", ellipsis: true },
                  { title: "URL", dataIndex: "url", ellipsis: true },
                  { title: $t("标题"), dataIndex: "title", ellipsis: true },
                  {
                    title: $t("时间"),
                    dataIndex: "created_at",
                    width: 160,
                    render: (v: string) => formatDateTime(v),
                  },
                ]}
              />
            </Card>
          </Col>
        </Row>

      <TaskCreateModal
        open={scanOpen}
        onClose={() => {
          setScanOpen(false);
          setPrefillTargets("");
          emitTaskCreated();
        }}
        initialTargets={prefillTargets}
      />
    </div>
  );
}

export default PassiveMappingPage;
