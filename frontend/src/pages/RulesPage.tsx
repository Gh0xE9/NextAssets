import { useCallback, useEffect, useState } from "react";
import { useSearchParams } from "react-router-dom";
import {
  Alert,
  Button,
  Card,
  Drawer,
  Empty,
  Form,
  Input,
  Modal,
  Popconfirm,
  Select,
  Space,
  Switch,
  Table,
  Tabs,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import {
  ExperimentOutlined,
  FileProtectOutlined,
  ImportOutlined,
  PlusOutlined,
  SearchOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import PageHeader from "../components/PageHeader";
import { reportError } from "../api/client";
import {
  createFingerprint,
  deleteFingerprint,
  deleteNucleiTemplate,
  getNucleiStatus,
  importFingerprints,
  importNucleiTemplates,
  listFingerprints,
  listNucleiTemplates,
  setFingerprintEnabled,
  setNucleiEnabled,
  testFingerprints,
  updateFingerprint,
  type FingerprintRule,
  type NucleiTemplate,
} from "../api/rules";
import { usePerm } from "../hooks/usePerm";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";

const { Text, Paragraph } = Typography;

const SEVERITY_COLORS: Record<string, string> = {
  critical: "magenta",
  high: "red",
  medium: "orange",
  low: "gold",
  info: "default",
};

function severityLabel(s?: string) {
  if (!s) return "—";
  const map: Record<string, string> = {
    critical: $t("危急"),
    high: $t("高"),
    medium: $t("中"),
    low: $t("低"),
    info: "Info",
  };
  return map[s] ?? s;
}

function ruleMatchSummary(r: FingerprintRule): string {
  const parts: string[] = [];
  if (r.header) parts.push(`${r.header} ~ ${r.header_re}`);
  if (r.body_re) parts.push(`body ~ ${r.body_re}`);
  if (r.title_re) parts.push(`title ~ ${r.title_re}`);
  if (r.icon_hash) parts.push(`icon ${r.icon_hash}`);
  return parts.join(" AND ") || "—";
}

function FingerprintTab() {
  const perm = usePerm();
  const [rows, setRows] = useState<FingerprintRule[]>([]);
  const [loading, setLoading] = useState(false);
  const [q, setQ] = useState("");
  const [appliedQ, setAppliedQ] = useState("");
  const [editOpen, setEditOpen] = useState(false);
  const [editing, setEditing] = useState<FingerprintRule | null>(null);
  const [saving, setSaving] = useState(false);
  const [form] = Form.useForm();
  const [importOpen, setImportOpen] = useState(false);
  const [importText, setImportText] = useState("");
  const [importing, setImporting] = useState(false);
  const [testOpen, setTestOpen] = useState(false);
  const [testHeaders, setTestHeaders] = useState("");
  const [testBody, setTestBody] = useState("");
  const [testTitle, setTestTitle] = useState("");
  const [testHits, setTestHits] = useState<{ id: number; name: string; category?: string; version?: string }[] | null>(null);
  const [testing, setTesting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const res = await listFingerprints({ q: appliedQ || undefined });
      setRows(res.data.items || []);
    } catch (e) {
      reportError(e);
    } finally {
      setLoading(false);
    }
  }, [appliedQ]);

  useEffect(() => {
    void load();
  }, [load]);

  useEffect(() => {
    if (!editOpen) return;
    if (editing) {
      form.setFieldsValue(editing);
    } else {
      form.resetFields();
    }
  }, [editOpen, editing, form]);

  const openCreate = () => {
    setEditing(null);
    setEditOpen(true);
  };

  const openEdit = (r: FingerprintRule) => {
    setEditing(r);
    setEditOpen(true);
  };

  const submitEdit = async () => {
    let values: Record<string, any>;
    try {
      values = await form.validateFields();
    } catch {
      return;
    }
    setSaving(true);
    try {
      const body = {
        name: values.name,
        category: values.category || "",
        header: values.header || "",
        header_re: values.header_re || "",
        body_re: values.body_re || "",
        title_re: values.title_re || "",
        icon_hash: values.icon_hash || "",
        version_re: values.version_re || "",
        comment: values.comment || "",
      };
      if (editing) {
        await updateFingerprint(editing.id, body);
      } else {
        await createFingerprint(body);
      }
      message.success($t("已保存"));
      setEditOpen(false);
      void load();
    } catch (e) {
      reportError(e, $t("保存失败"));
    } finally {
      setSaving(false);
    }
  };

  const doImport = async () => {
    if (!importText.trim()) {
      message.warning($t("请粘贴规则内容"));
      return;
    }
    setImporting(true);
    try {
      const res = await importFingerprints(importText);
      const errs = res.data.errors || [];
      message.success($t("导入 {0} 条规则", res.data.created));
      if (errs.length) {
        Modal.warning({
          title: $t("{0} 条规则未导入", errs.length),
          content: (
            <div style={{ maxHeight: 240, overflow: "auto", fontSize: 12, whiteSpace: "pre-wrap" }}>
              {errs.join("\n")}
            </div>
          ),
          width: 560,
        });
      }
      setImportOpen(false);
      setImportText("");
      void load();
    } catch (e) {
      reportError(e);
    } finally {
      setImporting(false);
    }
  };

  const doTest = async () => {
    const headers: Record<string, string> = {};
    for (const line of testHeaders.split("\n")) {
      const i = line.indexOf(":");
      if (i > 0) headers[line.slice(0, i).trim()] = line.slice(i + 1).trim();
    }
    setTesting(true);
    try {
      const res = await testFingerprints({ headers, body: testBody, title: testTitle });
      setTestHits(res.data.matches || []);
    } catch (e) {
      reportError(e);
    } finally {
      setTesting(false);
    }
  };

  const columns: ColumnsType<FingerprintRule> = [
    { title: $t("名称"), dataIndex: "name", width: 180, ellipsis: true },
    {
      title: $t("分类"),
      dataIndex: "category",
      width: 110,
      render: (v: string) => (v ? <Tag>{v}</Tag> : "—"),
    },
    {
      title: $t("匹配条件"),
      key: "match",
      ellipsis: true,
      render: (_: unknown, r: FingerprintRule) => (
        <Text code style={{ fontSize: 12 }}>
          {ruleMatchSummary(r)}
        </Text>
      ),
    },
    {
      title: $t("版本提取"),
      dataIndex: "version_re",
      width: 160,
      ellipsis: true,
      render: (v: string) => (v ? <Text code style={{ fontSize: 12 }}>{v}</Text> : "—"),
    },
    {
      title: $t("启用"),
      dataIndex: "enabled",
      width: 80,
      render: (v: boolean, r: FingerprintRule) => (
        <Switch
          size="small"
          checked={v}
          disabled={!perm.canWrite}
          onChange={(checked) =>
            void setFingerprintEnabled(r.id, checked)
              .then(load)
              .catch(reportError)
          }
        />
      ),
    },
    {
      title: $t("备注"),
      dataIndex: "comment",
      ellipsis: true,
      width: 160,
      render: (v: string) => v || "—",
    },
    {
      title: $t("更新时间"),
      dataIndex: "updated_at",
      width: 160,
      render: (v: string) => formatDateTime(v),
    },
    {
      title: "",
      key: "actions",
      width: 110,
      render: (_: unknown, r: FingerprintRule) =>
        perm.canWrite ? (
          <Space size={4}>
            <Button size="small" type="text" onClick={() => openEdit(r)}>
              {$t("编辑")}
            </Button>
            <Popconfirm title={$t("删除规则 {0}?", r.name)} onConfirm={() => void deleteFingerprint(r.id).then(load).catch(reportError)}>
              <Button size="small" type="text" danger>
                {$t("删除")}
              </Button>
            </Popconfirm>
          </Space>
        ) : null,
    },
  ];

  return (
    <>
      <Card size="small" className="page-static">
        <Paragraph type="secondary" style={{ marginTop: 0 }}>
          {$t("自定义 Web 指纹规则，随每次扫描任务下发到节点，与 NextAssets 内置规则并存；全部条件同时命中才算识别。正则采用 Go regexp 语法（兼容 RE2）。")}
        </Paragraph>
        <Space wrap>
          <Input
            allowClear
            style={{ width: 260 }}
            prefix={<SearchOutlined style={{ color: "var(--na-text-3)" }} />}
            placeholder={$t("搜索名称 / 分类 / 备注")}
            value={q}
            onChange={(e) => {
              const v = e.target.value;
              setQ(v);
              if (!v.trim() && appliedQ) setAppliedQ("");
            }}
            onPressEnter={() => setAppliedQ(q.trim())}
          />
          {perm.canWrite && (
            <>
              <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
                {$t("新建规则")}
              </Button>
              <Button icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>
                {$t("批量导入")}
              </Button>
            </>
          )}
          <Button icon={<ThunderboltOutlined />} onClick={() => { setTestHits(null); setTestOpen(true); }}>
            {$t("测试规则")}
          </Button>
        </Space>
      </Card>

      <Card size="small" className="page-fill-card" style={{ marginTop: 12 }}>
        <Table
          size="small"
          rowKey="id"
          loading={loading}
          dataSource={rows}
          columns={columns}
          pagination={rows.length > 20 ? { pageSize: 20, size: "small", showTotal: (n) => $t("共 {0} 条", n) } : false}
          scroll={{ x: 1100 }}
          locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("还没有自定义规则")} /> }}
        />
      </Card>

      <Drawer
        title={editing ? $t("编辑规则: {0}", editing.name) : $t("新建指纹规则")}
        size="default"
        styles={{ wrapper: { width: 560 } }}
        open={editOpen}
        onClose={() => setEditOpen(false)}
        destroyOnHidden
        extra={
          <Button type="primary" loading={saving} onClick={() => void submitEdit()}>
            {$t("保存")}
          </Button>
        }
      >
        <Form form={form} layout="vertical" requiredMark={false}>
          <Form.Item name="name" label={$t("规则名称（产品名）")} rules={[{ required: true, message: $t("请输入规则名称") }]}>
            <Input placeholder="Nginx" />
          </Form.Item>
          <Form.Item name="category" label={$t("分类")}>
            <Input placeholder={$t("中间件 / CDN / 开发框架…")} />
          </Form.Item>
          <Form.Item
            name="header"
            label={$t("响应头名称")}
            extra={$t("填写后必须同时提供响应头正则；多条件之间是 AND 关系")}
          >
            <Input placeholder="Server" />
          </Form.Item>
          <Form.Item name="header_re" label={$t("响应头正则")}>
            <Input placeholder="(?i)nginx" />
          </Form.Item>
          <Form.Item name="body_re" label={$t("响应体正则")}>
            <Input placeholder="(?i)wp-content" />
          </Form.Item>
          <Form.Item name="title_re" label={$t("标题正则")}>
            <Input placeholder="(?i)grafana" />
          </Form.Item>
          <Form.Item name="icon_hash" label={$t("favicon MD5")} extra={$t("逗号分隔多个值，与响应页 favicon 哈希精确匹配")}>
            <Input placeholder="08bc07f26c4d1e19a19d60c8e6f92a4d" />
          </Form.Item>
          <Form.Item name="version_re" label={$t("版本提取正则")} extra={$t("第一个捕获组作为版本号，如 nginx/([\\d.]+)")}>
            <Input />
          </Form.Item>
          <Form.Item name="comment" label={$t("备注")}>
            <Input />
          </Form.Item>
        </Form>
      </Drawer>

      <Modal
        title={$t("批量导入指纹规则")}
        open={importOpen}
        onCancel={() => setImportOpen(false)}
        onOk={() => void doImport()}
        okText={$t("导入")}
        confirmLoading={importing}
        destroyOnHidden
        width={680}
      >
        <Paragraph type="secondary" style={{ fontSize: 13 }}>
          {$t("支持 YAML 列表或 JSON 数组。字段：name、category、header、header_re、body_re、title_re、icon_hash、version_re、comment。")}
        </Paragraph>
        <Input.TextArea
          rows={12}
          value={importText}
          onChange={(e) => setImportText(e.target.value)}
          placeholder={`- name: MyProduct\n  category: 中间件\n  header: Server\n  header_re: "(?i)myproduct"\n  version_re: "myproduct/([\\\\d.]+)"`}
          style={{ fontFamily: "var(--font-mono, monospace)" }}
        />
      </Modal>

      <Modal
        title={$t("测试指纹规则")}
        open={testOpen}
        onCancel={() => setTestOpen(false)}
        onOk={() => void doTest()}
        okText={$t("运行")}
        confirmLoading={testing}
        destroyOnHidden
        width={680}
      >
        <Paragraph type="secondary" style={{ fontSize: 13 }}>
          {$t("粘贴一段 HTTP 响应，离线运行当前已启用的规则（不发起任何请求）。")}
        </Paragraph>
        <div style={{ display: "grid", gap: 10 }}>
          <Input
            placeholder={$t("页面标题")}
            value={testTitle}
            onChange={(e) => setTestTitle(e.target.value)}
          />
          <Input.TextArea
            rows={5}
            placeholder={"Server: nginx/1.25\nX-Powered-By: PHP/8.2"}
            value={testHeaders}
            onChange={(e) => setTestHeaders(e.target.value)}
            style={{ fontFamily: "var(--font-mono, monospace)" }}
          />
          <Input.TextArea
            rows={8}
            placeholder={$t("响应体内容…")}
            value={testBody}
            onChange={(e) => setTestBody(e.target.value)}
            style={{ fontFamily: "var(--font-mono, monospace)" }}
          />
        </div>
        {testHits !== null && (
          <Alert
            style={{ marginTop: 12 }}
            type={testHits.length ? "success" : "info"}
            showIcon
            title={
              testHits.length
                ? $t("命中 {0} 条规则", testHits.length)
                : $t("没有规则命中这段响应")
            }
            description={
              testHits.length ? (
                <Space orientation="vertical" size={2}>
                  {testHits.map((h) => (
                    <Text key={h.id} code style={{ fontSize: 12 }}>
                      {h.name}
                      {h.version ? ` ${h.version}` : ""}
                      {h.category ? ` (${h.category})` : ""}
                    </Text>
                  ))}
                </Space>
              ) : undefined
            }
          />
        )}
      </Modal>
    </>
  );
}

function NucleiTab() {
  const perm = usePerm();
  const [rows, setRows] = useState<NucleiTemplate[]>([]);
  const [total, setTotal] = useState(0);
  const [status, setStatus] = useState<{ total: number; enabled: number } | null>(null);
  const [loading, setLoading] = useState(false);
  const [q, setQ] = useState("");
  const [appliedQ, setAppliedQ] = useState("");
  const [severity, setSeverity] = useState<string | undefined>();
  const [importOpen, setImportOpen] = useState(false);
  const [importText, setImportText] = useState("");
  const [importing, setImporting] = useState(false);

  const load = useCallback(async () => {
    setLoading(true);
    try {
      const [tpl, st] = await Promise.all([
        listNucleiTemplates({ q: appliedQ || undefined, severity: severity || undefined }),
        getNucleiStatus(),
      ]);
      setRows(tpl.data.items || []);
      setTotal(tpl.data.total || 0);
      setStatus(st.data);
    } catch (e) {
      reportError(e);
    } finally {
      setLoading(false);
    }
  }, [appliedQ, severity]);

  useEffect(() => {
    void load();
  }, [load]);

  const doImport = async () => {
    if (!importText.trim()) {
      message.warning($t("请粘贴模板内容"));
      return;
    }
    setImporting(true);
    try {
      const res = await importNucleiTemplates(importText);
      const warns = res.data.warnings || [];
      message.success($t("导入 {0} 个模板", res.data.created));
      if (warns.length) {
        Modal.warning({
          title: $t("{0} 条未导入", warns.length),
          content: (
            <div style={{ maxHeight: 240, overflow: "auto", fontSize: 12, whiteSpace: "pre-wrap" }}>
              {warns.join("\n")}
            </div>
          ),
          width: 560,
        });
      }
      setImportOpen(false);
      setImportText("");
      void load();
    } catch (e) {
      reportError(e);
    } finally {
      setImporting(false);
    }
  };

  const columns: ColumnsType<NucleiTemplate> = [
    { title: "Template ID", dataIndex: "template_id", width: 220, ellipsis: true },
    { title: $t("名称"), dataIndex: "name", ellipsis: true, render: (v: string) => v || "—" },
    {
      title: $t("风险"),
      dataIndex: "severity",
      width: 90,
      render: (v: string) => (v ? <Tag color={SEVERITY_COLORS[v]}>{severityLabel(v)}</Tag> : "—"),
    },
    { title: "Tags", dataIndex: "tags", width: 180, ellipsis: true, render: (v: string) => v || "—" },
    { title: $t("作者"), dataIndex: "author", width: 120, ellipsis: true, render: (v: string) => v || "—" },
    { title: $t("大小"), dataIndex: "size", width: 90, render: (v: number) => (v ? `${(v / 1024).toFixed(1)} KB` : "—") },
    {
      title: $t("启用"),
      dataIndex: "enabled",
      width: 80,
      render: (v: boolean, r: NucleiTemplate) => (
        <Switch
          size="small"
          checked={v}
          disabled={!perm.canWrite}
          onChange={(checked) =>
            void setNucleiEnabled(r.id, checked)
              .then(load)
              .catch(reportError)
          }
        />
      ),
    },
    {
      title: "",
      key: "actions",
      width: 70,
      render: (_: unknown, r: NucleiTemplate) =>
        perm.canWrite ? (
          <Popconfirm title={$t("删除模板 {0}?", r.template_id)} onConfirm={() => void deleteNucleiTemplate(r.id).then(load).catch(reportError)}>
            <Button size="small" type="text" danger>
              {$t("删除")}
            </Button>
          </Popconfirm>
        ) : null,
    },
  ];

  return (
    <>
      <Card size="small" className="page-static">
        <Paragraph type="secondary" style={{ marginTop: 0 }}>
          {$t("维护 Nuclei YAML 模板库。勾选引擎为 Nuclei 的任务会把这里启用的模板打包下发到节点执行，命中进入漏洞中心。支持一次粘贴多个模板（用 --- 分隔）。")}
        </Paragraph>
        <Space wrap>
          <Input
            allowClear
            style={{ width: 260 }}
            prefix={<SearchOutlined style={{ color: "var(--na-text-3)" }} />}
            placeholder={$t("搜索 ID / 名称 / Tags")}
            value={q}
            onChange={(e) => {
              const v = e.target.value;
              setQ(v);
              if (!v.trim() && appliedQ) setAppliedQ("");
            }}
            onPressEnter={() => setAppliedQ(q.trim())}
          />
          <Select
            allowClear
            style={{ width: 140 }}
            placeholder={$t("风险等级")}
            value={severity}
            onChange={(v) => setSeverity(v)}
            options={["critical", "high", "medium", "low", "info"].map((s) => ({ value: s, label: severityLabel(s) }))}
          />
          {perm.canWrite && (
            <Button type="primary" icon={<ImportOutlined />} onClick={() => setImportOpen(true)}>
              {$t("导入模板")}
            </Button>
          )}
        </Space>
        {status && (
          <Paragraph type="secondary" style={{ marginTop: 10, marginBottom: 0, fontSize: 12 }}>
            {$t("共 {0} 个模板，已启用 {1} 个；单个任务最多携带 768 KB 模板内容。", status.total, status.enabled)}
          </Paragraph>
        )}
      </Card>

      <Card size="small" className="page-fill-card" style={{ marginTop: 12 }}>
        <Table
          size="small"
          rowKey="id"
          loading={loading}
          dataSource={rows}
          columns={columns}
          pagination={total > 20 ? { pageSize: 20, size: "small", showTotal: (n) => $t("共 {0} 条", n) } : false}
          scroll={{ x: 1000 }}
          locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("模板库为空；导入 Nuclei YAML 后即可在任务中勾选 Nuclei 引擎")} /> }}
        />
      </Card>

      <Modal
        title={$t("导入 Nuclei 模板")}
        open={importOpen}
        onCancel={() => setImportOpen(false)}
        onOk={() => void doImport()}
        okText={$t("导入")}
        confirmLoading={importing}
        destroyOnHidden
        width={760}
      >
        <Paragraph type="secondary" style={{ fontSize: 13 }}>
          {$t("粘贴 Nuclei YAML 模板。多个模板用 --- 分隔；按 template_id + 内容去重。")}
        </Paragraph>
        <Input.TextArea
          rows={14}
          value={importText}
          onChange={(e) => setImportText(e.target.value)}
          placeholder={`id: my-tech-detect\ninfo:\n  name: My Tech Detection\n  author: you\n  severity: info\n  tags: tech\nhttp:\n  - method: GET\n    path:\n      - "{{BaseURL}}/"\n    matchers:\n      - type: word\n        words:\n          - "somesignature"`}
          style={{ fontFamily: "var(--font-mono, monospace)" }}
        />
      </Modal>
    </>
  );
}

export default function RulesPage() {
  const [searchParams, setSearchParams] = useSearchParams();
  const tab = searchParams.get("tab") === "nuclei" ? "nuclei" : "fingerprint";

  return (
    <div className="page-fill">
      <PageHeader
        icon={<FileProtectOutlined />}
        title={$t("检测规则")}
        subtitle={$t("自定义指纹库与 Nuclei 模板库；启用内容随任务下发到扫描节点。")}
      />
      <Tabs
        activeKey={tab}
        onChange={(k) => setSearchParams({ tab: k }, { replace: true })}
        items={[
          {
            key: "fingerprint",
            label: (
              <span>
                <ExperimentOutlined /> {$t("指纹库")}
              </span>
            ),
            children: <FingerprintTab />,
          },
          {
            key: "nuclei",
            label: (
              <span>
                <ThunderboltOutlined /> {$t("Nuclei 模板")}
              </span>
            ),
            children: <NucleiTab />,
          },
        ]}
      />
    </div>
  );
}
