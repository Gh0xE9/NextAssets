import { useEffect, useMemo, useState } from "react";
import { Link } from "react-router-dom";
import {
  Button, Card, Checkbox, Col, Drawer, Empty, Form, Input, InputNumber, Modal, Popconfirm,
  Row, Segmented, Select, Space, Switch, Table, Tabs, Tag, Typography, message,
} from "antd";
import {
  ClockCircleOutlined, DeleteOutlined, PlayCircleOutlined, PlusOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { $t } from "../i18n";
import { EngineTags } from "../components/EngineTags";
import PageHeader from "../components/PageHeader";
import { ENGINE_FSCAN, ENGINE_NEXTASSETS, ENGINE_NUCLEI, joinEngines, normalizeEngines } from "../utils/engines";
import { formatDateTime } from "../utils/format";
import { usePerm } from "../hooks/usePerm";
import { api, reportError } from "../api";
import {
  createSchedule, createTemplate, deleteSchedule, deleteTemplate, enableSchedule,
  listScheduleRuns, listSchedules, listTemplates, runScheduleNow, updateSchedule,
  type ScanSchedule, type ScanTemplate, type ScheduleRun,
} from "../api/product";

const { Title, Text, Paragraph } = Typography;

type Project = { id: number; name: string };

function parseTargets(raw?: string): string[] {
  if (!raw) return [];
  try {
    const v = JSON.parse(raw);
    return Array.isArray(v) ? v.map(String) : [];
  } catch {
    return raw.split(/[\n,]/).map((s) => s.trim()).filter(Boolean);
  }
}

export default function SchedulesPage() {
  const perm = usePerm();
  const [tab, setTab] = useState("schedules");
  const [schedules, setSchedules] = useState<ScanSchedule[]>([]);
  const [templates, setTemplates] = useState<ScanTemplate[]>([]);
  const [projects, setProjects] = useState<Project[]>([]);
  const [loading, setLoading] = useState(true);
  const [saving, setSaving] = useState(false);
  const [editing, setEditing] = useState<ScanSchedule | null | "new">(null);
  const [runsFor, setRunsFor] = useState<ScanSchedule | null>(null);
  const [runs, setRuns] = useState<ScheduleRun[]>([]);
  const [runsLoading, setRunsLoading] = useState(false);
  const [form] = Form.useForm();
  const kind = Form.useWatch("kind", form) as string | undefined;

  const load = async () => {
    setLoading(true);
    try {
      const [s, t, p] = await Promise.all([
        listSchedules(),
        listTemplates(),
        api.get<{ list?: Project[] }>("/api/v1/projects").catch(() => ({ data: { list: [] } })),
      ]);
      setSchedules(s.data.items || []);
      setTemplates(t.data.items || []);
      setProjects(p.data.list || []);
    } catch (err) {
      reportError(err, $t("加载失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { void load(); }, []);

  useEffect(() => {
    if (!editing) return;
    if (editing === "new") {
      form.resetFields();
      form.setFieldsValue({
        name: "",
        enabled: true,
        kind: "interval",
        interval_min: 1440,
        cron_expr: "0 2 * * *",
        timezone: "Asia/Shanghai",
        targets: "",
        template_id: undefined,
        project_id: undefined,
        engines: [ENGINE_NEXTASSETS],
      });
    } else {
      form.setFieldsValue({
        ...editing,
        targets: parseTargets(editing.targets).join("\n"),
        engines: normalizeEngines(editing.engine),
      });
    }
  }, [editing, form]);

  const openEdit = (row: ScanSchedule | "new") => {
    setEditing(row);
  };

  const openRuns = async (r: ScanSchedule) => {
    setRunsFor(r);
    setRuns([]);
    setRunsLoading(true);
    try {
      const d = await listScheduleRuns(r.id);
      setRuns(d.data.items || []);
    } catch (err) {
      reportError(err, $t("加载失败"));
    } finally {
      setRunsLoading(false);
    }
  };

  const save = async () => {
    let v: Record<string, any>;
    try {
      v = await form.validateFields();
    } catch {
      return;
    }
    const targets = String(v.targets || "").split(/[\n,]/).map((s: string) => s.trim()).filter(Boolean);
    const body = {
      name: v.name,
      enabled: !!v.enabled,
      kind: v.kind,
      interval_min: v.interval_min || 0,
      cron_expr: v.cron_expr,
      timezone: v.timezone || "Asia/Shanghai",
      template_id: v.template_id,
      project_id: v.project_id,
      targets,
      engine: Array.isArray(v.engines) && v.engines.length ? joinEngines(v.engines) : (v.engine || ""),
      engines: Array.isArray(v.engines) && v.engines.length ? v.engines : undefined,
    };
    setSaving(true);
    try {
      if (editing && editing !== "new") await updateSchedule(editing.id, body);
      else await createSchedule(body);
      message.success($t("已保存"));
      setEditing(null);
      await load();
    } catch (err) {
      reportError(err, $t("保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const projectName = useMemo(() => {
    const m = new Map(projects.map((p) => [p.id, p.name]));
    return (id?: number | null) => (id ? m.get(id) || `#${id}` : $t("未归属项目"));
  }, [projects]);

  const columns = [
    {
      title: $t("名称"),
      dataIndex: "name",
      render: (n: string, r: ScanSchedule) => (
        <Space orientation="vertical" size={0}>
          <Text strong>{n}</Text>
          <Text type="secondary" style={{ fontSize: 12 }}>{projectName(r.project_id)}</Text>
        </Space>
      ),
    },
    {
      title: $t("周期"),
      width: 180,
      render: (_: unknown, r: ScanSchedule) =>
        r.kind === "cron" ? <Tag>{r.cron_expr}</Tag> : <Text>{$t("每 {0} 分钟", r.interval_min)}</Text>,
    },
    { title: $t("时区"), dataIndex: "timezone", width: 140, render: (v: string) => v || "Asia/Shanghai" },
    {
      title: $t("下次运行"),
      dataIndex: "next_run_at",
      width: 180,
      render: (v: string, r: ScanSchedule) => (r.enabled ? formatDateTime(v) : <Text type="secondary">{$t("已停用")}</Text>),
    },
    {
      title: $t("上次运行"),
      width: 200,
      render: (_: unknown, r: ScanSchedule) =>
        r.last_run_at ? (
          <Space size={6}>
            <Tag color={r.last_status === "success" ? "green" : "red"}>
              {r.last_status === "success" ? $t("成功") : $t("失败")}
            </Tag>
            <Text type="secondary">{formatDateTime(r.last_run_at, false)}</Text>
          </Space>
        ) : (
          <Text type="secondary">—</Text>
        ),
    },
    {
      title: $t("启用"),
      width: 80,
      render: (_: unknown, r: ScanSchedule) => (
        <Switch
          disabled={!perm.canWrite}
          checked={r.enabled}
          onChange={(v) => void enableSchedule(r.id, v).then(load).catch((e) => reportError(e, $t("更新失败")))}
        />
      ),
    },
    {
      title: $t("操作"),
      width: 240,
      render: (_: unknown, r: ScanSchedule) => (
        <Space size={4}>
          {perm.canWrite && (
            <Button
              size="small"
              type="link"
              icon={<PlayCircleOutlined />}
              onClick={async () => {
                try {
                  const { data } = await runScheduleNow(r.id);
                  message.success($t("已创建任务 #{0}", data.task?.id));
                  await load();
                } catch (err) {
                  reportError(err, $t("运行失败"));
                }
              }}
            >
              {$t("立即运行")}
            </Button>
          )}
          <Button size="small" type="link" onClick={() => void openRuns(r)}>
            {$t("历史")}
          </Button>
          {perm.canWrite && (
            <Button size="small" type="link" onClick={() => openEdit(r)}>
              {$t("编辑")}
            </Button>
          )}
          {perm.canWrite && (
            <Popconfirm
              title={$t("删除这个定时扫描?")}
              onConfirm={() =>
                deleteSchedule(r.id)
                  .then(() => {
                    message.success($t("已删除"));
                    void load();
                  })
                  .catch((e) => reportError(e, $t("删除失败")))
              }
            >
              <Button size="small" type="link" danger>
                {$t("删除")}
              </Button>
            </Popconfirm>
          )}
        </Space>
      ),
    },
  ];

  return (
    <div className="page-fill">
      <PageHeader
        icon={<ClockCircleOutlined />}
        title={$t("扫描策略")}
        subtitle={$t("保存可复用的扫描模板，并按你的时区定时创建任务。只扫描你指定的目标。")}
      />
      <Card className="page-fill-card">
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={[
            {
              key: "schedules",
              label: $t("定时扫描"),
              children: (
                <div>
                  <div className="page-toolbar" style={{ marginBottom: 12 }}>
                    <Text type="secondary">{$t("{0} 条定时任务", schedules.length)}</Text>
                    {perm.canWrite && (
                      <Button type="primary" icon={<PlusOutlined />} onClick={() => openEdit("new")}>
                        {$t("新建定时扫描")}
                      </Button>
                    )}
                  </div>
                  <Table
                    rowKey="id"
                    loading={loading}
                    columns={columns}
                    dataSource={schedules}
                    scroll={{ x: 1000 }}
                    pagination={false}
                    locale={{
                      emptyText: (
                        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("还没有定时扫描")}>
                          {perm.canWrite && (
                            <Button type="primary" icon={<PlusOutlined />} onClick={() => openEdit("new")}>
                              {$t("新建定时扫描")}
                            </Button>
                          )}
                        </Empty>
                      ),
                    }}
                  />
                </div>
              ),
            },
            {
              key: "templates",
              label: $t("策略模板"),
              children: <TemplatesPane templates={templates} canWrite={perm.canWrite} onChange={() => void load()} />,
            },
          ]}
        />
      </Card>

      <Drawer
        title={editing === "new" ? $t("新建定时扫描") : $t("编辑定时扫描")}
        open={!!editing}
        onClose={() => setEditing(null)}
        destroyOnHidden
        size="default"
        styles={{ wrapper: { width: 520 } }}
        extra={
          perm.canWrite && (
            <Button type="primary" loading={saving} onClick={() => void save()}>
              {$t("保存")}
            </Button>
          )
        }
      >
        <Form form={form} layout="vertical">
          <Form.Item name="name" label={$t("名称")} rules={[{ required: true, message: $t("请输入名称") }]}>
            <Input placeholder={$t("例如：每周复核办公网 Web 端口")} />
          </Form.Item>
          <Form.Item name="enabled" label={$t("启用")} valuePropName="checked">
            <Switch />
          </Form.Item>
          <Form.Item name="timezone" label={$t("时区")} initialValue="Asia/Shanghai">
            <Select
              options={[
                { value: "Asia/Shanghai", label: "Asia/Shanghai (UTC+8)" },
                { value: "UTC", label: "UTC" },
                { value: "America/New_York", label: "America/New_York" },
                { value: "Europe/London", label: "Europe/London" },
              ]}
            />
          </Form.Item>
          <Form.Item name="kind" label={$t("周期类型")} initialValue="interval">
            <Segmented
              options={[
                { label: $t("固定间隔"), value: "interval" },
                { label: $t("Cron 表达式"), value: "cron" },
              ]}
            />
          </Form.Item>
          {kind !== "cron" ? (
            <Form.Item
              name="interval_min"
              label={$t("间隔（分钟）")}
              rules={[{ required: true }]}
              extra={$t("最短 5 分钟。下次运行按所选时区计算。")}
            >
              <InputNumber min={5} max={30 * 24 * 60} style={{ width: "100%" }} />
            </Form.Item>
          ) : (
            <Form.Item
              name="cron_expr"
              label={$t("Cron 表达式")}
              rules={[{ required: true }]}
              extra={$t("五段式：分 时 日 月 星期，例如 0 2 * * * 表示每天 02:00")}
            >
              <Input placeholder="0 2 * * *" />
            </Form.Item>
          )}
          <Form.Item name="project_id" label={$t("项目")}>
            <Select allowClear options={projects.map((p) => ({ value: p.id, label: p.name }))} placeholder={$t("可选")} />
          </Form.Item>
          <Form.Item name="template_id" label={$t("策略模板")}>
            <Select
              allowClear
              options={templates.map((t) => ({ value: t.id, label: t.builtin ? `${t.name} (${$t("内置")})` : t.name }))}
              placeholder={$t("使用模板中的端口、引擎和选项")}
            />
          </Form.Item>
          <Form.Item
            name="engines"
            label={$t("引擎")}
            extra={$t("可同时选择 NextAssets 与 fscan。若使用模板，模板中的引擎会在运行时套用；此处填写可覆盖。")}
          >
            <Checkbox.Group
              options={[
                { value: ENGINE_NEXTASSETS, label: "NextAssets" },
                { value: ENGINE_FSCAN, label: "fscan" },
                { value: ENGINE_NUCLEI, label: "Nuclei" },
              ]}
            />
          </Form.Item>
          <Form.Item
            name="targets"
            label={$t("目标")}
            rules={[{ required: true, message: $t("请填写目标") }]}
            extra={$t("每行一个 IP、CIDR、域名或 URL。只扫描你拥有授权的目标。")}
          >
            <Input.TextArea rows={6} placeholder={"172.21.0.7\napp.example.com"} />
          </Form.Item>
        </Form>
      </Drawer>

      <Drawer
        title={runsFor ? $t("{0} 的运行历史", runsFor.name) : $t("运行历史")}
        open={!!runsFor}
        onClose={() => setRunsFor(null)}
        size="default"
        styles={{ wrapper: { width: 560 } }}
      >
        <Table
          rowKey="id"
          size="small"
          loading={runsLoading}
          dataSource={runs}
          pagination={false}
          locale={{ emptyText: $t("还没有运行记录") }}
          columns={[
            { title: $t("开始时间"), dataIndex: "started_at", render: (v: string) => formatDateTime(v) },
            {
              title: $t("状态"),
              dataIndex: "status",
              width: 90,
              render: (v: string) => (
                <Tag color={v === "success" ? "green" : "red"}>{v === "success" ? $t("成功") : $t("失败")}</Tag>
              ),
            },
            {
              title: $t("任务"),
              dataIndex: "task_id",
              width: 90,
              render: (id?: number) => (id ? <Link to={`/tasks/${id}`}>#{id}</Link> : "—"),
            },
            { title: $t("说明"), dataIndex: "error", ellipsis: true, render: (v: string) => v || "—" },
          ]}
        />
      </Drawer>
    </div>
  );
}

function TemplatesPane({ templates, canWrite, onChange }: { templates: ScanTemplate[]; canWrite: boolean; onChange: () => void }) {
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();
  const builtins = templates.filter((t) => t.builtin);
  const custom = templates.filter((t) => !t.builtin);

  const save = async () => {
    let v: Record<string, any>;
    try {
      v = await form.validateFields();
    } catch {
      return;
    }
    setSaving(true);
    try {
      const normalized = normalizeEngines(undefined, v.engines);
      await createTemplate({
        name: v.name,
        description: v.description,
        engine: joinEngines(normalized),
        engines: normalized,
        ports: v.ports,
        threads: v.threads,
        timeout_sec: v.timeout_sec,
        screenshot: !!v.screenshot,
        dir_scan: !!v.dir_scan,
        crawl: !!v.crawl,
        brute: !!v.brute,
        poc: !!v.poc,
        node_policy: "auto",
      });
      message.success($t("已保存模板"));
      setOpen(false);
      form.resetFields();
      onChange();
    } catch (err) {
      reportError(err, $t("保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const card = (t: ScanTemplate) => (
    <Card
      key={t.id}
      size="small"
      style={{ marginBottom: 12 }}
      title={
        <Space>
          {t.builtin ? <ThunderboltOutlined /> : <ClockCircleOutlined />}
          <span>{t.name}</span>
          {t.builtin && <Tag>{$t("内置")}</Tag>}
        </Space>
      }
      extra={
        !t.builtin && canWrite ? (
          <Popconfirm
            title={$t("删除这个模板?")}
            onConfirm={() =>
              deleteTemplate(t.id)
                .then(() => {
                  message.success($t("已删除"));
                  onChange();
                })
                .catch((e) => reportError(e, $t("删除失败")))
            }
          >
            <Button size="small" type="text" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        ) : null
      }
    >
      <Paragraph type="secondary" style={{ marginBottom: 8 }}>{t.description || $t("无说明")}</Paragraph>
      <Space wrap size={[8, 4]}>
        <EngineTags engine={t.engine} />
        {t.ports && <Tag>{$t("端口")}: {t.ports.length > 48 ? t.ports.slice(0, 48) + "…" : t.ports}</Tag>}
        {t.screenshot && <Tag>{$t("截图")}</Tag>}
        {t.dir_scan && <Tag>{$t("目录扫描")}</Tag>}
        {t.crawl && <Tag>{$t("爬取")}</Tag>}
        {t.brute && <Tag color="orange">{$t("弱口令检测")}</Tag>}
        {t.poc && <Tag color="red">{$t("POC 扫描")}</Tag>}
      </Space>
    </Card>
  );

  return (
    <div>
      <div className="page-toolbar" style={{ marginBottom: 12 }}>
        <Text type="secondary">{$t("在新建任务向导中可一键套用这些模板")}</Text>
        {canWrite && (
          <Button type="primary" icon={<PlusOutlined />} onClick={() => setOpen(true)}>
            {$t("保存为模板")}
          </Button>
        )}
      </div>
      <Title level={5}>{$t("内置预设")}</Title>
      {builtins.map(card)}
      <Title level={5} style={{ marginTop: 16 }}>{$t("我保存的模板")}</Title>
      {custom.length === 0 ? (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("还没有自定义模板")}>
          {canWrite && <Button onClick={() => setOpen(true)}>{$t("保存为模板")}</Button>}
        </Empty>
      ) : (
        custom.map(card)
      )}
      <Modal
        title={$t("保存为模板")}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => void save()}
        confirmLoading={saving}
        okText={$t("保存")}
        destroyOnHidden
      >
        <Form form={form} layout="vertical" initialValues={{ engines: [ENGINE_NEXTASSETS], threads: 200, timeout_sec: 3600 }}>
          <Form.Item name="name" label={$t("名称")} rules={[{ required: true, message: $t("请输入名称") }]}>
            <Input />
          </Form.Item>
          <Form.Item name="description" label={$t("说明")}>
            <Input.TextArea rows={2} />
          </Form.Item>
          <Form.Item
            name="engines"
            label={$t("引擎")}
            rules={[{ type: "array", min: 1, message: $t("请至少选择一个扫描引擎") }]}
          >
            <Checkbox.Group
              options={[
                { value: ENGINE_NEXTASSETS, label: "NextAssets" },
                { value: ENGINE_FSCAN, label: "fscan" },
                { value: ENGINE_NUCLEI, label: "Nuclei" },
              ]}
            />
          </Form.Item>
          <Form.Item name="ports" label={$t("端口")}>
            <Input placeholder="80,443,8080,8443" />
          </Form.Item>
          <Row gutter={[12, 0]}>
            <Col span={8}>
              <Form.Item name="screenshot" label={$t("截图")} valuePropName="checked">
                <Switch />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="dir_scan" label={$t("目录扫描")} valuePropName="checked">
                <Switch />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="crawl" label={$t("爬取")} valuePropName="checked">
                <Switch />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="brute" label={$t("弱口令检测")} valuePropName="checked">
                <Switch />
              </Form.Item>
            </Col>
            <Col span={8}>
              <Form.Item name="poc" label={$t("POC 扫描")} valuePropName="checked">
                <Switch />
              </Form.Item>
            </Col>
          </Row>
        </Form>
      </Modal>
    </div>
  );
}
