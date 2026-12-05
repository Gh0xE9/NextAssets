import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Button, Card, Col, Empty, Row, Select, Space, Statistic, Table, Tabs, Tag, Typography, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { HistoryOutlined, SwapOutlined } from "@ant-design/icons";
import { ChangeHistoryTable } from "../components/ProjectMonitor";
import PageHeader from "../components/PageHeader";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";
import { api, reportError } from "../api";
import { compareDiff, suggestDiff, type DiffChange, type DiffResult, type DiffSnapshot } from "../api/product";

const { Text } = Typography;

type TaskOpt = { id: number; name: string; finished_at?: string; project_id?: number };
type Project = { id: number; name: string };

function host(s: DiffSnapshot) {
  const h = s.domain || s.ip || s.key;
  return s.port ? `${h}:${s.port}` : h;
}

export default function AssetChangesPage() {
  const [projects, setProjects] = useState<Project[]>([]);
  const [projectId, setProjectId] = useState<number | undefined>();
  const [tasks, setTasks] = useState<TaskOpt[]>([]);
  const [fromTask, setFromTask] = useState<number | undefined>();
  const [toTask, setToTask] = useState<number | undefined>();
  const [diff, setDiff] = useState<DiffResult | null>(null);
  const [loading, setLoading] = useState(false);

  useEffect(() => {
    void api.get<{ list?: Project[] }>("/api/v1/projects").then((r) => setProjects(r.data.list || [])).catch(() => undefined);
  }, []);

  useEffect(() => {
    let cancelled = false;
    setFromTask(undefined);
    setToTask(undefined);
    setDiff(null);

    const run = async () => {
      try {
        const { data } = await suggestDiff(projectId);
        if (cancelled) return;
        setTasks(data.items || []);
        if (data.from_task && data.to_task) {
          setFromTask(data.from_task);
          setToTask(data.to_task);
          setLoading(true);
          try {
            const res = await compareDiff(data.from_task, data.to_task);
            if (!cancelled) setDiff(res.data);
          } catch (err) {
            if (!cancelled) reportError(err, $t("对比失败"));
          } finally {
            if (!cancelled) setLoading(false);
          }
        }
      } catch (err) {
        if (!cancelled) reportError(err, $t("加载扫描列表失败"));
      }
    };

    void run();
    return () => {
      cancelled = true;
    };
  }, [projectId]);

  const runCompare = async () => {
    if (!fromTask || !toTask) {
      message.warning($t("请选择要对比的两次扫描"));
      return;
    }
    if (fromTask === toTask) {
      message.warning($t("请选择两次不同的扫描"));
      return;
    }
    setLoading(true);
    try {
      const { data } = await compareDiff(fromTask, toTask);
      setDiff(data);
    } catch (err) {
      reportError(err, $t("对比失败"));
    } finally {
      setLoading(false);
    }
  };

  const taskLabel = (t: TaskOpt) => `#${t.id} ${t.name}${t.finished_at ? " · " + formatDateTime(t.finished_at, false) : ""}`;

  const snapCols: ColumnsType<DiffSnapshot> = [
    {
      title: $t("资产"),
      render: (_: unknown, r: DiffSnapshot) => (r.asset_id ? <Link to={`/assets/${r.asset_id}`}>{host(r)}</Link> : host(r)),
    },
    { title: $t("服务"), dataIndex: "service", width: 140, render: (v?: string) => v || "—" },
    { title: $t("标题"), dataIndex: "title", ellipsis: true, render: (v?: string) => v || "—" },
  ];

  const changedCols: ColumnsType<DiffChange> = [
    {
      title: $t("资产"),
      render: (_: unknown, r: DiffChange) => {
        const h = r.domain || r.ip || r.key;
        const label = r.port ? `${h}:${r.port}` : h;
        return r.asset_id ? <Link to={`/assets/${r.asset_id}`}>{label}</Link> : label;
      },
    },
    {
      title: $t("变化字段"),
      dataIndex: "fields",
      width: 180,
      render: (fs: string[]) =>
        (fs || []).map((f) => (
          <Tag key={f}>{f === "service" ? $t("服务") : f === "title" ? $t("标题") : f === "domain" ? $t("域名") : f}</Tag>
        )),
    },
    {
      title: $t("之前"),
      render: (_: unknown, r: DiffChange) => `${r.from?.service || "—"} ${r.from?.title || ""}`.trim(),
    },
    {
      title: $t("之后"),
      render: (_: unknown, r: DiffChange) => `${r.to?.service || "—"} ${r.to?.title || ""}`.trim(),
    },
  ];

  return (
    <div className="page-fill">
      <PageHeader
        icon={<HistoryOutlined />}
        title={$t("资产变更")}
        subtitle={$t("对比两次扫描的资产清单，查看新增、消失的资产以及端口与服务变化。")}
      />
      <Card className="page-fill-card">
        <Tabs
          items={[
            {
              key: "diff",
              label: $t("扫描对比"),
              children: (
                <div>
                  <Space wrap style={{ marginBottom: 16 }}>
                    <Select
                      allowClear
                      placeholder={$t("按项目筛选")}
                      style={{ width: 200 }}
                      value={projectId}
                      onChange={(v) => setProjectId(v)}
                      options={projects.map((p) => ({ value: p.id, label: p.name }))}
                    />
                    <Select
                      showSearch
                      optionFilterProp="label"
                      placeholder={$t("较早的扫描")}
                      style={{ minWidth: 260 }}
                      value={fromTask}
                      onChange={setFromTask}
                      options={tasks.map((t) => ({ value: t.id, label: taskLabel(t) }))}
                    />
                    <SwapOutlined style={{ color: "var(--na-text-3)" }} />
                    <Select
                      showSearch
                      optionFilterProp="label"
                      placeholder={$t("较新的扫描")}
                      style={{ minWidth: 260 }}
                      value={toTask}
                      onChange={setToTask}
                      options={tasks.map((t) => ({ value: t.id, label: taskLabel(t) }))}
                    />
                    <Button type="primary" loading={loading} onClick={() => void runCompare()}>
                      {$t("对比")}
                    </Button>
                  </Space>

                  {!diff && !loading && (
                    <Empty
                      image={Empty.PRESENTED_IMAGE_SIMPLE}
                      description={
                        tasks.length < 2
                          ? $t("至少完成两次扫描后即可对比。同项目的最近两次扫描会自动填入。")
                          : $t("选择两次扫描后点击对比")
                      }
                    />
                  )}

                  {diff && (
                    <>
                      <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>
                        {$t("对比")} #{diff.from_task.id} {diff.from_task.name} ({diff.from_task.asset_count})
                        {" → "}
                        #{diff.to_task.id} {diff.to_task.name} ({diff.to_task.asset_count})
                      </Text>
                      <Row gutter={[12, 12]} style={{ marginBottom: 16 }}>
                        <Col xs={12} md={6}>
                          <Card size="small">
                            <Statistic title={$t("新增")} value={diff.summary.added} styles={{ content: { color: "#15803d" } }} />
                          </Card>
                        </Col>
                        <Col xs={12} md={6}>
                          <Card size="small">
                            <Statistic title={$t("消失")} value={diff.summary.removed} styles={{ content: { color: "#b91c1c" } }} />
                          </Card>
                        </Col>
                        <Col xs={12} md={6}>
                          <Card size="small">
                            <Statistic title={$t("端口/服务变化")} value={diff.summary.changed} styles={{ content: { color: "#b45309" } }} />
                          </Card>
                        </Col>
                        <Col xs={12} md={6}>
                          <Card size="small">
                            <Statistic title={$t("未变化")} value={diff.summary.unchanged} />
                          </Card>
                        </Col>
                      </Row>
                      <Tabs
                        items={[
                          {
                            key: "added",
                            label: `${$t("新增")} (${diff.added.length})`,
                            children: (
                              <Table
                                rowKey="key"
                                size="small"
                                columns={snapCols}
                                dataSource={diff.added}
                                pagination={{ pageSize: 20, showSizeChanger: true, hideOnSinglePage: true }}
                                locale={{ emptyText: $t("没有新增资产") }}
                              />
                            ),
                          },
                          {
                            key: "removed",
                            label: `${$t("消失")} (${diff.removed.length})`,
                            children: (
                              <Table
                                rowKey="key"
                                size="small"
                                columns={snapCols}
                                dataSource={diff.removed}
                                pagination={{ pageSize: 20, showSizeChanger: true, hideOnSinglePage: true }}
                                locale={{ emptyText: $t("没有消失的资产") }}
                              />
                            ),
                          },
                          {
                            key: "changed",
                            label: `${$t("变化")} (${diff.changed.length})`,
                            children: (
                              <Table
                                rowKey="key"
                                size="small"
                                dataSource={diff.changed}
                                columns={changedCols}
                                pagination={{ pageSize: 20, showSizeChanger: true, hideOnSinglePage: true }}
                                locale={{ emptyText: $t("没有端口或服务变化") }}
                              />
                            ),
                          },
                        ]}
                      />
                    </>
                  )}
                </div>
              ),
            },
            {
              key: "history",
              label: $t("复扫变更历史"),
              children: (
                <>
                  <Text type="secondary" style={{ display: "block", marginBottom: 12 }}>
                    {$t("定时复扫与上一次结果对比产生的变化:新增端口、资产下线、资产恢复、标题变化")}
                  </Text>
                  <ChangeHistoryTable />
                </>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
}
