import { useCallback, useEffect, useState } from "react";
import {
  Alert,
  Checkbox,
  Form,
  Input,
  Modal,
  Select,
  Space,
  Typography,
  message,
} from "antd";
import { ImportOutlined } from "@ant-design/icons";
import { reportError } from "../api/client";
import { importScanResults } from "../api/rules";
import { listProjectsV1, type DistProject } from "../api/dist";
import { ENGINE_FSCAN, ENGINE_NEXTASSETS } from "../utils/engines";
import { $t, $td } from "../i18n";

const { Text, Paragraph } = Typography;

const FORMAT_OPTIONS = [
  { value: "auto", label: $t("自动识别") },
  { value: "lines", label: $t("纯文本 (IP / 域名 / host:port)") },
  { value: "fscan", label: $t("fscan / 文本混合输出") },
  { value: "nuclei", label: "Nuclei JSONL" },
  { value: "nmap", label: "Nmap XML" },
];

// ImportResultsModal pastes third-party scan results into the asset center and
// optionally dispatches a follow-up scan over the parsed targets.
export default function ImportResultsModal({
  open,
  onClose,
  onImported,
  fixedProjectId,
}: {
  open: boolean;
  onClose: () => void;
  onImported?: () => void;
  fixedProjectId?: number | string | null;
}) {
  const [form] = Form.useForm();
  const [projects, setProjects] = useState<DistProject[]>([]);
  const [submitting, setSubmitting] = useState(false);
  const [result, setResult] = useState<{
    task_id: number;
    created: number;
    duplicate: number;
    format: string;
    scan_task_id?: number;
    scan_status?: string;
    scan_error?: string;
  } | null>(null);

  useEffect(() => {
    if (!open) {
      setResult(null);
      form.resetFields();
      return;
    }
    if (fixedProjectId != null) return;
    listProjectsV1()
      .then((res) => setProjects(res.data.list ?? []))
      .catch(() => undefined);
  }, [open, fixedProjectId, form]);

  const submit = useCallback(async () => {
    try {
      const values = await form.validateFields();
      setSubmitting(true);
      const engines = values.scan ? (values.engines?.length ? values.engines : [ENGINE_NEXTASSETS]) : undefined;
      const res = await importScanResults({
        text: values.text,
        format: values.format || "auto",
        project_id: fixedProjectId != null ? Number(fixedProjectId) : values.project_id ?? null,
        scan: !!values.scan,
        ports: values.ports || undefined,
        engines,
      });
      setResult(res.data);
      onImported?.();
      message.success($t("导入完成：新增 {0} 条资产", res.data.created));
    } catch (e) {
      if (e && typeof e === "object" && "errorFields" in (e as object)) return;
      reportError(e, $t("导入失败"));
    } finally {
      setSubmitting(false);
    }
  }, [form, fixedProjectId, onImported]);

  const handleOk = () => {
    if (result) {
      setResult(null);
      form.resetFields();
      return;
    }
    void submit();
  };

  return (
    <Modal
      title={
        <Space>
          <ImportOutlined />
          {$t("导入扫描结果")}
        </Space>
      }
      open={open}
      onCancel={onClose}
      onOk={handleOk}
      okText={result ? $t("继续导入") : $t("导入")}
      confirmLoading={submitting}
      width={720}
      destroyOnHidden
    >
      {result ? (
        <Space orientation="vertical" size={8} style={{ width: "100%" }}>
          <Alert
            type="success"
            showIcon
            title={$t("已入库 {0} 条资产（重复跳过 {1} 条，识别格式 {2}）", result.created, result.duplicate, result.format)}
            description={
              <Text style={{ fontSize: 12 }}>
                {$t("归档任务 ID {0}，可在任务中心查看这些资产的来源。", result.task_id)}
                {result.scan_task_id != null ? " " + $t("复扫任务 ID {0}，状态 {1}。", result.scan_task_id, result.scan_status) : ""}
              </Text>
            }
          />
          {result.scan_error && <Alert type="warning" showIcon title={$t("复扫下发失败：{0}", $td(result.scan_error))} />}
          <Paragraph type="secondary" style={{ marginBottom: 0, fontSize: 12 }}>
            {$t("再次点击「继续导入」可以导入下一批结果。")}
          </Paragraph>
        </Space>
      ) : (
        <>
          <Paragraph type="secondary" style={{ marginTop: 0, fontSize: 13 }}>
            {$t("粘贴第三方扫描结果，解析后写入资产中心；可同时勾选对解析出的目标发起一次复扫。每行一个目标（IP、域名、host:port 或 URL），也支持 fscan 文本、Nuclei JSONL 和 Nmap XML。")}
          </Paragraph>
          <Form form={form} layout="vertical" initialValues={{ format: "auto", engines: [ENGINE_NEXTASSETS] }}>
            <Form.Item name="text" label={$t("结果内容")} rules={[{ required: true, message: $t("请粘贴结果内容") }]}>
              <Input.TextArea
                rows={10}
                placeholder={"1.2.3.4\n1.2.3.4:8080\nhttps://example.com\n10.0.0.0/24"}
                style={{ fontFamily: "var(--font-mono, monospace)" }}
              />
            </Form.Item>
            <Space wrap size={12} align="start">
              <Form.Item name="format" label={$t("格式")} style={{ minWidth: 220 }}>
                <Select options={FORMAT_OPTIONS} style={{ width: 220 }} />
              </Form.Item>
              {fixedProjectId == null && (
                <Form.Item name="project_id" label={$t("所属项目")} style={{ minWidth: 220 }}>
                  <Select
                    allowClear
                    style={{ width: 220 }}
                    placeholder={$t("不选则仅管理员可见")}
                    options={projects.map((p) => ({ value: p.id, label: p.name }))}
                  />
                </Form.Item>
              )}
            </Space>
            <Form.Item name="scan" valuePropName="checked" style={{ marginBottom: 8 }}>
              <Checkbox>{$t("导入后对解析出的目标发起复扫")}</Checkbox>
            </Form.Item>
            <Form.Item noStyle shouldUpdate={(a, b) => a.scan !== b.scan}>
              {() =>
                form.getFieldValue("scan") ? (
                  <Space wrap size={12} align="start">
                    <Form.Item name="engines" label={$t("复扫引擎")} style={{ minWidth: 240 }}>
                      <Select
                        mode="multiple"
                        style={{ width: 240 }}
                        options={[
                          { value: ENGINE_NEXTASSETS, label: $t("NextAssets 引擎") },
                          { value: ENGINE_FSCAN, label: $t("fscan 引擎") },
                        ]}
                      />
                    </Form.Item>
                    <Form.Item name="ports" label={$t("端口")} style={{ minWidth: 200 }}>
                      <Input style={{ width: 200 }} placeholder={$t("留空使用默认端口")} />
                    </Form.Item>
                  </Space>
                ) : null
              }
            </Form.Item>
          </Form>
        </>
      )}
    </Modal>
  );
}
