import { api, reportError } from "../api/client";
import { useEffect, useMemo, useState } from "react";
import {
  Button,
  Card,
  Col,
  Divider,
  Descriptions,
  Input,
  InputNumber,
  Modal,
  Row,
  Checkbox,
  Select,
  Slider,
  Alert,
  Space,
  Statistic,
  Steps,
  Switch,
  Tag,
  Typography,
  message,
} from "antd";
import { ClusterOutlined, PlusOutlined, FileProtectOutlined, ThunderboltOutlined } from "@ant-design/icons";
import type { AxiosError } from "axios";
import { parseTargets, summarizeTargets, validTargetValues } from "../utils/parseTargets";
import { listFscanOpts, listPassiveJobs, resolvePassiveTargets, type FscanField, type PassiveJob } from "../api/passive";
import { listTemplates, type ScanTemplate } from "../api/product";
import {
  type DistProject,
  type DistScanTask,
  type ScanNode,
  createProjectV1,
  createScanTask,
  listNodes,
  listProjectsV1,
} from "../api/dist";

import { $t, lang } from "../i18n";
import { EngineTags } from "./EngineTags";
import {
  ENGINE_FSCAN,
  ENGINE_NEXTASSETS,
  ENGINE_NUCLEI,
  hasEngine,
  joinEngines,
  normalizeEngines,
  type ScanEngineId,
} from "../utils/engines";
import { getNucleiStatus } from "../api/rules";
const { TextArea } = Input;
const { Text, Paragraph } = Typography;

export const TASK_CREATED_EVENT = "nextassets:scan-task-created";

export function emitTaskCreated() {
  window.dispatchEvent(new CustomEvent(TASK_CREATED_EVENT));
}

function getErrMsg(err: unknown): string {
  const e = err as AxiosError<{ error?: string; message?: string }>;
  return (
    e?.response?.data?.error ??
    e?.response?.data?.message ??
    (e as Error)?.message ??
    $t("操作失败")
  );
}

const TOP1000_PORTS =
  Array.from({ length: 1024 }, (_, i) => String(i + 1)).join(",") +
  ",1433,1521,1723,2049,2082,2083,2086,2087,2121,2181,2375,2376,2379,2425,2601,3000,3128,3260,3306,3389,3690,4443,4444,4567,4700,5000,5060,5222,5269,5432,5555,5601,5800,5900,5984,6000,6379,6443,6566,6666,6667,6881,7001,7002,7077,8000,8008,8009,8080,8081,8088,8089,8181,8443,8444,8649,8888,9000,9001,9090,9100,9200,9300,9418,9600,9999,10000,10050,10051,11211,15672,27017,27018,28017,50000,50070,55443,61616,18080,18081";

const PORT_PRESETS = [
  { value: "80,443,8080,8443", label: $t("常用Web 80,443,8080,8443") },
  { value: "top1000", label: $t("1-1024 + 常见端口") },
  { value: "1-65535", label: $t("全端口 1-65535") },
  { value: "3306,5432,6379,9200,27017", label: $t("数据库 3306,5432,6379,9200,27017") },
  { value: "22,80,135,139,443,445,3389", label: $t("内网常见 22,80,135,139,443,445,3389") },
];

const PORT_LABEL_TO_VALUE: Record<string, string> = Object.fromEntries(
  PORT_PRESETS.map((p) => [p.label, p.value === "top1000" ? "Top1000" : p.value]),
);
PORT_LABEL_TO_VALUE.Top1000 = "Top1000";
PORT_LABEL_TO_VALUE["1-1024 + 常见端口"] = "Top1000";


const TIMEOUT_OPTIONS = [
  { value: 0, label: $t("不限时（直至完成/手动取消）") },
  { value: 600, label: $t("600 秒（10 分钟）") },
  { value: 1800, label: $t("1800 秒（30 分钟）") },
  { value: 3600, label: $t("3600 秒（1 小时）") },
  { value: 7200, label: $t("7200 秒（2 小时）") },
  { value: "custom", label: $t("自定义") },
];

const FSCAN_MODES = [
  { value: "all", label: $t("all 全部") },
  { value: "webscan", label: $t("webscan Web 扫描") },
  { value: "hostscan", label: $t("hostscan 主机扫描") },
  { value: "osscan", label: $t("osscan 系统扫描") },
  { value: "brute", label: $t("brute 爆破") },
  { value: "poc", label: $t("poc POC 检测") },
];


const FSCAN_GROUP_ORDER = ["scan", "web", "auth", "advanced", "other"];
const FSCAN_GROUP_LABELS: Record<string, string> = {
  scan: $t("扫描参数"),
  web: $t("Web 检测"),
  auth: $t("认证与弱口令"),
  advanced: $t("高级选项"),
  other: $t("其他"),
};

function fscanFieldLabel(f: FscanField): string {
  if (lang === "en" && f.label_en) return f.label_en;
  return f.label || f.key;
}

function fscanGroupLabel(group: string): string {
  return FSCAN_GROUP_LABELS[group] || group;
}

export interface TaskCreateModalProps {
  open: boolean;
  onClose: () => void;
  fixedProjectId?: number | string | null;
  /** Prefill target textarea (from Passive Mapping "scan selected/all"). */
  initialTargets?: string;
}

function TaskCreateModal({ open, onClose, fixedProjectId, initialTargets }: TaskCreateModalProps) {
  const [nodes, setNodes] = useState<ScanNode[]>([]);
  const [projects, setProjects] = useState<DistProject[]>([]);

  const [step, setStep] = useState(0);
  const [submitting, setSubmitting] = useState(false);

  
  const [taskName, setTaskName] = useState("");
  const [taskNameTouched, setTaskNameTouched] = useState(false);

  
  const [targetsText, setTargetsText] = useState("");
  
  const [sliceMode, setSliceMode] = useState(false);
  const [engines, setEngines] = useState<ScanEngineId[]>([ENGINE_NEXTASSETS]);
  const useNextAssets = hasEngine(engines, ENGINE_NEXTASSETS);
  const useFscan = hasEngine(engines, ENGINE_FSCAN);
  const useNuclei = hasEngine(engines, ENGINE_NUCLEI);
  const [subdomainBrute, setSubdomainBrute] = useState(false);
  const [nucleiEnabled, setNucleiEnabled] = useState<number | null>(null);
  const [portMode, setPortMode] = useState<string>($t("常用Web 80,443,8080,8443"));
  const [customPorts, setCustomPorts] = useState<string[]>([]);
  const [portInput, setPortInput] = useState("");
  const [threads, setThreads] = useState(100);
  const [timeoutMode, setTimeoutMode] = useState<number | "custom">(0);
  const [customTimeout, setCustomTimeout] = useState<number>(3600);
  const [tags, setTags] = useState<string[]>([]);
  
  const [brute, setBrute] = useState(false);
  const [poc, setPoc] = useState(false);
  const [screenshot, setScreenshot] = useState(false);
  const [dirScan, setDirScan] = useState(false);
  const [crawl, setCrawl] = useState(false);
  
  const [fscanMode, setFscanMode] = useState("all");
  useEffect(() => {
    if (!useNuclei) return;
    let alive = true;
    getNucleiStatus()
      .then((res) => {
        if (alive) setNucleiEnabled(res.data.enabled);
      })
      .catch(() => undefined);
    return () => {
      alive = false;
    };
  }, [useNuclei]);
  const [fscanNobr, setFscanNobr] = useState(false);
  const [fscanNopoc, setFscanNopoc] = useState(false);
  const [fscanNp, setFscanNp] = useState(false);
  const [fscanWt, setFscanWt] = useState<number | null>(5);
  const [fscanProxy, setFscanProxy] = useState("");
  const [fscanPocname, setFscanPocname] = useState("");
  const [fscanFields, setFscanFields] = useState<FscanField[]>([]);
  const [fscanValues, setFscanValues] = useState<Record<string, string>>({
    "-nobr": "true",
    "-nopoc": "true",
    "-wt": "5",
    "-m": "all",
  });
  const [passiveJobs, setPassiveJobs] = useState<PassiveJob[]>([]);
  const [importJobId, setImportJobId] = useState<number | null>(null);
  const [importing, setImporting] = useState(false);
  const [templates, setTemplates] = useState<ScanTemplate[]>([]);
  const [templateId, setTemplateId] = useState<number | undefined>();


  const [projectId, setProjectId] = useState<number | null>(null);
  const [newProjectOpen, setNewProjectOpen] = useState(false);
  const [newProjectName, setNewProjectName] = useState("");
  const [newProjectDesc, setNewProjectDesc] = useState("");
  const [newProjectSaving, setNewProjectSaving] = useState(false);
  const [nodeIds, setNodeIds] = useState<number[]>([]);

  const applyTemplate = (id: number | undefined) => {
    setTemplateId(id);
    const t = templates.find((x) => x.id === id);
    if (!t) return;
    setEngines(normalizeEngines(t.engine, t.engines));
    if (t.ports) {
      const preset = PORT_PRESETS.find((p) => p.value === t.ports);
      if (preset) {
        setPortMode(preset.label);
        setCustomPorts([]);
      } else {
        setPortMode("__custom__");
        setCustomPorts(t.ports.split(",").map((x) => x.trim()).filter(Boolean));
      }
    }
    if (t.threads) setThreads(t.threads);
    if (t.timeout_sec != null) {
      const opt = TIMEOUT_OPTIONS.find((o) => o.value === t.timeout_sec);
      if (opt) setTimeoutMode(t.timeout_sec);
      else { setTimeoutMode("custom"); setCustomTimeout(t.timeout_sec); }
    }
    setScreenshot(!!t.screenshot);
    setDirScan(!!t.dir_scan);
    setCrawl(!!t.crawl);
    setBrute(!!t.brute);
    const opts = typeof t.fscan_opts === "string" ? (() => { try { return JSON.parse(t.fscan_opts || "{}"); } catch { return {}; } })() : (t.fscan_opts || {});
    const enablePoc = !!t.poc || opts.enable_poc === "true" || opts["-nopoc"] === "false";
    setPoc(enablePoc);
    setFscanValues((prev) => ({
      ...prev,
      ...opts,
      "-nobr": t.brute ? "" : "true",
      "-nopoc": enablePoc ? "" : "true",
    }));
  };


  useEffect(() => {
    if (!open) return;
    (async () => {
      try {
        const res = await listNodes();
        setNodes(Array.isArray(res.data) ? res.data : []);
      } catch (err) {
        console.error($t("加载节点失败"), err);
      }
      try {
        const res = await listProjectsV1();
        setProjects(Array.isArray(res.data?.list) ? res.data.list : []);
        try {
          const tr = await listTemplates();
          setTemplates(tr.data.items || []);
        } catch { /* ignore */ }
      } catch (err) {
        console.error($t("加载项目失败"), err);
      }
      try {
        const res = await listFscanOpts();
        setFscanFields(Array.isArray(res.data?.fields) ? res.data.fields : []);
      } catch (err) {
        console.error($t("加载 fscan 参数失败"), err);
      }
      try {
        const res = await listPassiveJobs(50, 0);
        setPassiveJobs(Array.isArray(res.data?.items) ? res.data.items : []);
      } catch {
        setPassiveJobs([]);
      }
    })();
  }, [open]);

  const parsedTargets = useMemo(() => parseTargets(targetsText), [targetsText]);
  const targetSummary = useMemo(() => summarizeTargets(parsedTargets), [parsedTargets]);

  const resolvedPorts = useMemo(() => {
    if (portMode === "__custom__") return customPorts.join(",");
    if (portMode === "Top1000" || portMode === "top1000" || portMode === $t("1-1024 + 常见端口") || portMode === "1-1024 + 常见端口") {
      return TOP1000_PORTS;
    }
    const mapped = PORT_LABEL_TO_VALUE[portMode];
    if (mapped === "Top1000" || mapped === "top1000") return TOP1000_PORTS;
    return mapped ?? portMode;
  }, [portMode, customPorts]);

  const effectiveTimeout = timeoutMode === "custom" ? customTimeout : (timeoutMode as number);

  const defaultName = useMemo(() => {
    const first = validTargetValues(parsedTargets)[0] ?? "";
    const now = new Date();
    const pad = (n: number) => String(n).padStart(2, "0");
    const ts = `${now.getFullYear()}${pad(now.getMonth() + 1)}${pad(now.getDate())}-${pad(now.getHours())}${pad(now.getMinutes())}${pad(now.getSeconds())}`;
    return first ? `${first}-${ts}` : "";
  }, [parsedTargets]);

  useEffect(() => {
    if (!open) return;
    setStep(0);
    setTaskName("");
    setTaskNameTouched(false);
    setTargetsText(initialTargets?.trim() || "");
    setEngines([ENGINE_NEXTASSETS]);
    setPortMode($t("常用Web 80,443,8080,8443"));
    setCustomPorts([]);
    setPortInput("");
    setThreads(100);
    setTimeoutMode(0);
    setCustomTimeout(600);
    setTemplateId(undefined);
    setTags([]);
    setBrute(false);
    setPoc(false);
    setScreenshot(false);
    setDirScan(false);
    setCrawl(false);
    setSubdomainBrute(false);
    setFscanMode("all");
    setFscanNobr(false);
    setFscanNopoc(false);
    setFscanValues({ "-nobr": "true", "-nopoc": "true", "-wt": "5", "-m": "all" });
    setImportJobId(null);
    setFscanNp(false);
    setFscanWt(5);
    setFscanProxy("");
    setFscanPocname("");
    setProjectId(fixedProjectId != null ? Number(fixedProjectId) : null);
    setNewProjectOpen(false);
    setNewProjectName("");
    setNewProjectDesc("");
    setNodeIds([]);
    setSliceMode(false);
    
    let cancelled = false;
    api
      .get<Record<string, string>>("/api/v1/settings", { headers: { "X-Silent": "1" } })
      .then((res) => {
        if (cancelled) return;
        const d = res.data ?? {};
        const th = Number(d["scan.default_threads"]);
        if (th >= 1 && th <= 1000) setThreads(th);
        const to = Number(d["scan.default_timeout"]);
        if (Number.isFinite(to) && to >= 0) {
          if (TIMEOUT_OPTIONS.some((o) => o.value === to)) setTimeoutMode(to);
          else {
            setTimeoutMode("custom");
            setCustomTimeout(to);
          }
        }
        setScreenshot(d["scan.default_screenshot"] === "true");
        const ports = (d["scan.default_ports"] ?? "").replace(/\s+/g, "");
        if (ports) {
          const preset = PORT_PRESETS.find((p) => p.value === ports);
          if (preset) setPortMode(preset.label);
          else {
            setPortMode("__custom__");
            setCustomPorts(ports.split(",").filter(Boolean));
          }
        }
      })
      .catch(() => undefined);
    return () => {
      cancelled = true;
    };
  }, [open, fixedProjectId, initialTargets]);

  const addPortChip = () => {
    const raw = portInput.trim();
    if (!/^\d+(-\d+)?$/.test(raw)) {
      message.warning($t("端口格式：单个端口如 443，或范围如 1000-2000"));
      return;
    }
    if (customPorts.includes(raw)) {
      setPortInput("");
      return;
    }
    setCustomPorts([...customPorts, raw]);
    setPortInput("");
  };

  const removePortChip = (p: string) => {
    setCustomPorts(customPorts.filter((x) => x !== p));
  };

  const createInlineProject = async () => {
    if (!newProjectName.trim()) {
      message.warning($t("请输入项目名称"));
      return;
    }
    try {
      setNewProjectSaving(true);
      const res = await createProjectV1({
        name: newProjectName.trim(),
        description: newProjectDesc.trim(),
      });
      message.success($t("项目已创建"));
      const created = res.data;
      const fres = await listProjectsV1();
      setProjects(Array.isArray(fres.data?.list) ? fres.data.list : []);
      if (created?.id != null) setProjectId(Number(created.id));
      setNewProjectOpen(false);
      setNewProjectName("");
      setNewProjectDesc("");
    } catch (err) {
      reportError(err);
    } finally {
      setNewProjectSaving(false);
    }
  };

  const goNext = () => {
    if (step === 0) {
      if (validTargetValues(parsedTargets).length === 0) {
        message.warning($t("请输入至少一个有效的扫描目标（IP / 网段 / 域名 / URL）"));
        return;
      }
      setStep(1);
      return;
    }
    if (step === 1) {
      if (engines.length === 0) {
        message.warning($t("请至少选择一个扫描引擎"));
        return;
      }
      if (portMode === "__custom__" && customPorts.length === 0) {
        message.warning($t("自定义端口模式至少添加一个端口"));
        return;
      }
      if (timeoutMode === "custom" && (!customTimeout || customTimeout < 1)) {
        message.warning($t("请输入有效的自定义超时时间（秒）"));
        return;
      }
      setStep(2);
      return;
    }
  };

  const handleSubmit = async () => {
    const targets = validTargetValues(parsedTargets);
    if (targets.length === 0) {
      message.warning($t("请输入至少一个有效的扫描目标（IP / 网段 / 域名 / URL）"));
      return;
    }
    const name = taskNameTouched ? taskName.trim() : (taskName.trim() || defaultName);
    if (!name) {
      message.warning($t("请输入任务名称"));
      return;
    }
    if (engines.length === 0) {
      message.warning($t("请至少选择一个扫描引擎"));
      return;
    }
    const fscanOpts: Record<string, string> =
      useFscan
        ? Object.fromEntries(
            Object.entries(fscanValues).filter(([k, v]) => {
              if (!v) return false;
              if (k === "-m" && v === "all") return false;
              return true;
            }).map(([k, v]) => {
              // switches often stored as "true"; agent accepts empty or true
              const field = fscanFields.find((f) => f.key === k);
              if (field?.type === "switch") return [k, v === "true" || v === "" ? "true" : v];
              return [k, v];
            })
          )
        : {};
    try {
      setSubmitting(true);
      const created = await createScanTask({
        name,
        targets,
        ports: resolvedPorts || undefined,
        threads,
        brute,
        poc,
        screenshot,
        dir_scan: useNextAssets ? dirScan : undefined,
        crawl: useNextAssets ? crawl : undefined,
        subdomain_brute: useNextAssets && subdomainBrute ? true : undefined,
        tags,
        timeout_sec: effectiveTimeout,
        slice: (sliceMode || nodeIds.length > 1) || undefined,
        node_id: (sliceMode || nodeIds.length > 1) ? null : (nodeIds[0] ?? null),
        node_ids: (sliceMode || nodeIds.length > 1) && nodeIds.length ? nodeIds : undefined,
        engine: joinEngines(engines),
        engines,
        project_id: fixedProjectId != null ? Number(fixedProjectId) : projectId,
        fscan_opts: useFscan ? fscanOpts : undefined,
      });
      message.success($t("扫描任务已下发"));
      emitTaskCreated();
      onClose();
      return created.data as DistScanTask;
    } catch (err) {
      reportError(err);
    } finally {
      setSubmitting(false);
    }
  };

  const onlineNodes = nodes.filter((n) => n.status === "online");

  return (
    <Modal
      title={$t("新建扫描")}
      open={open}
      centered={false}
      className="task-create-modal"
      width="min(920px, calc(100vw - 32px))"
      style={{ top: 16 }}
      styles={{
        body: { paddingTop: 12, paddingBottom: 8, overflow: "hidden" },
        footer: { marginTop: 0 },
      }}
      onCancel={onClose}
      footer={
        <Space wrap>
          <Button onClick={onClose}>{$t("取消")}</Button>
          {step > 0 && <Button onClick={() => setStep(step - 1)}>{$t("上一步")}</Button>}
          {step < 2 && (
            <Button type="primary" onClick={goNext}>
              {$t("下一步")}
            </Button>
          )}
          {step === 2 && (
            <Button
              type="primary"
              icon={<ThunderboltOutlined />}
              loading={submitting}
              onClick={handleSubmit}
            >
              {$t("确认下发")}
            </Button>
          )}
        </Space>
      }
    >
      <div className="task-create-shell">
      <Steps
        current={step}
        size="small"
        className="task-create-steps"
        items={[{ title: $t("目标") }, { title: $t("参数") }, { title: $t("确认") }]}
      />
      <div className="task-create-body">
      {step === 0 && (
        <>
          {templates.length > 0 && (
            <div style={{ marginBottom: 12 }}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("使用策略模板")}</Text>
              <Select
                allowClear
                showSearch
                optionFilterProp="label"
                style={{ minWidth: 320, width: "100%" }}
                placeholder={$t("一键套用端口、引擎和扫描选项")}
                value={templateId}
                onChange={(v) => applyTemplate(v)}
                options={templates.map((t) => ({
                  value: t.id,
                  label: t.builtin ? `${t.name} · ${$t("内置")}` : t.name,
                }))}
              />
            </div>
          )}
          {passiveJobs.length > 0 && (
            <div style={{ marginBottom: 12 }}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>
                {$t("从被动测绘导入")}
              </Text>
              <Space wrap>
                <Select
                  showSearch
                  optionFilterProp="label"
                  style={{ minWidth: 280 }}
                  placeholder={$t("选择已拉取的测绘任务")}
                  value={importJobId ?? undefined}
                  onChange={(v) => setImportJobId(v)}
                  options={passiveJobs.map((j) => ({
                    value: j.id,
                    label: `#${j.id} ${j.name || j.platforms} (${j.actual}/${j.requested})`,
                  }))}
                  allowClear
                />
                <Button
                  loading={importing}
                  disabled={!importJobId}
                  onClick={async () => {
                    if (!importJobId) return;
                    setImporting(true);
                    try {
                      const res = await resolvePassiveTargets({ job_id: importJobId, all: true });
                      const lines = res.data.targets || [];
                      if (!lines.length) {
                        message.warning($t("该任务没有可导入的 URL / IP / 域名"));
                        return;
                      }
                      setTargetsText((prev) => {
                        const exist = new Set(prev.split(/\r?\n/).map((s) => s.trim()).filter(Boolean));
                        for (const line of lines) exist.add(line);
                        return Array.from(exist).join("\n");
                      });
                      message.success($t("已导入 {0} 条目标", lines.length));
                    } catch (err) {
                      reportError(err);
                    } finally {
                      setImporting(false);
                    }
                  }}
                >
                  {$t("导入全部资产")}
                </Button>
              </Space>
            </div>
          )}
          <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("扫描目标")}</Text>
          <TextArea
            rows={7}
            value={targetsText}
            onChange={(e) => setTargetsText(e.target.value)}
            placeholder={
              $t("支持混合粘贴，每行一个：\n192.168.1.0/24 （网段，按 CIDR 拆分）\n10.0.0.1 （单 IP）\nexample.com （域名）\nhttps://example.com/path （URL）")
            }
          />
          {targetsText.trim() !== "" && (
            <Card size="small" style={{ marginTop: 12 }} title={$t("目标解析预览")}>
              <Row gutter={[16, 12]}>
                <Col xs={12} sm={8} md={4}>
                  <Statistic title={$t("URL 个数")} value={targetSummary.urls ?? 0} styles={{ content: { fontSize: 20 } }} />
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <Statistic title={$t("IP 个数")} value={targetSummary.ips} styles={{ content: { fontSize: 20 } }} />
                </Col>
                <Col xs={12} sm={8} md={6}>
                  <Statistic
                    title={$t("网段个数")}
                    value={targetSummary.cidrs}
                    suffix={
                      targetSummary.cidrs > 0
                        ? $t("（展开约 {0} 台主机）", targetSummary.cidrHosts)
                        : ""
                    }
                    styles={{ content: { fontSize: 20 } }}
                  />
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <Statistic title={$t("域名个数")} value={targetSummary.domains} styles={{ content: { fontSize: 20 } }} />
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <Statistic
                    title={$t("合计资产数")}
                    value={targetSummary.totalHosts}
                    styles={{ content: { fontSize: 20, color: "var(--na-primary)" } }}
                  />
                </Col>
                <Col xs={12} sm={8} md={4}>
                  <Statistic
                    title={$t("无法识别")}
                    value={targetSummary.invalid}
                    styles={{
                      content: {
                        fontSize: 20,
                        color: targetSummary.invalid > 0 ? "#faad14" : undefined,
                      },
                    }}
                  />
                </Col>
              </Row>
              {targetSummary.invalid > 0 && (
                <Paragraph type="warning" style={{ marginTop: 8, marginBottom: 0 }}>
                  {$t("有")} {targetSummary.invalid} {$t("条无法识别的输入将被忽略。")}
                </Paragraph>
              )}
            </Card>
          )}
        </>
      )}

      {}
      {step === 1 && (
        <>
          <div style={{ marginBottom: 16 }}>
            <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("扫描引擎")}</Text>
            <Checkbox.Group
              value={engines}
              onChange={(vals) => setEngines(vals as ScanEngineId[])}
              style={{ display: "flex", flexWrap: "wrap", gap: 16 }}
            >
              <Checkbox value={ENGINE_NEXTASSETS}>
                <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                  <ClusterOutlined style={{ fontSize: 14 }} />
                  NextAssets
                </span>
              </Checkbox>
              <Checkbox value={ENGINE_FSCAN}>
                <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                  <ThunderboltOutlined style={{ fontSize: 14 }} />
                  fscan
                </span>
              </Checkbox>
              <Checkbox value={ENGINE_NUCLEI}>
                <span style={{ display: "inline-flex", alignItems: "center", gap: 6 }}>
                  <FileProtectOutlined style={{ fontSize: 14 }} />
                  Nuclei
                </span>
              </Checkbox>
            </Checkbox.Group>
            <Alert
              type="info"
              showIcon
              style={{ marginTop: 12 }}
              title={$t("引擎说明")}
              description={
                <div style={{ fontSize: 13, lineHeight: 1.7 }}>
                  {useNextAssets && (
                    <div>{$t("NextAssets 引擎负责端口、服务和 Web 探测、网站截图、GeoIP，以及敏感信息、API / JS 接口采集；可按需开启目录扫描和爬取。")}</div>
                  )}
                  {useFscan && (
                    <div>{$t("fscan 引擎负责指纹识别，以及可选的弱口令检测和内置 POC 检测；命中结果写入漏洞库，不会填充资产中心的「敏感信息」和「API 接口」列。")}</div>
                  )}
                  {useNextAssets && useFscan && (
                    <div>{$t("两个引擎在同一任务中对同一批目标依次执行，结果合并到同一批资产。")}</div>
                  )}
                  <div>{$t("POC 扫描是一等产品选项：开启后走 fscan 自带的检查集，命中写入漏洞中心。Lite 不含单独维护的 NextAssets POC 包，也不会在界面展示利用载荷。")}</div>
                  {useNuclei && (
                    <div>{$t("Nuclei 引擎对目标的 Web 服务执行「检测规则 → Nuclei 模板」中启用的模板，命中写入漏洞中心；节点镜像需包含 nuclei 二进制。")}{nucleiEnabled != null ? $t("当前已启用 {0} 个模板。", nucleiEnabled) : ""}</div>
                  )}
                </div>
              }
            />
          </div>

          <Divider plain>{$t("公共参数")}</Divider>
          <Row gutter={[16, 12]}>
            <Col xs={24} md={16}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("端口")}</Text>
              <Select
                style={{ width: "100%" }}
                value={portMode}
                onChange={(v) => setPortMode(v)}
                options={[
                  ...PORT_PRESETS.map((p) => ({ value: p.label, label: p.label })),
                  { value: "__custom__", label: $t("自定义") },
                ]}
              />
              {portMode === "__custom__" && (
                <div style={{ marginTop: 8 }}>
                  <Space.Compact style={{ width: "100%" }}>
                    <Input
                      value={portInput}
                      onChange={(e) => setPortInput(e.target.value)}
                      onPressEnter={addPortChip}
                      placeholder={$t("单个端口 \"443\" 或范围 \"1000-2000\"，回车添加")}
                    />
                    <Button onClick={addPortChip}>{$t("添加")}</Button>
                  </Space.Compact>
                  <div style={{ marginTop: 8 }}>
                    {customPorts.length === 0 ? (
                      <Text type="secondary">{$t("尚未添加端口")}</Text>
                    ) : (
                      <Space wrap size={4}>
                        {customPorts.map((p) => (
                          <Tag key={p} closable onClose={() => removePortChip(p)} color="blue">
                            {p}
                          </Tag>
                        ))}
                      </Space>
                    )}
                  </div>
                </div>
              )}
            </Col>
            <Col xs={24} md={8}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("并发线程：")}{threads}</Text>
              <Slider min={1} max={1000} value={threads} onChange={(v) => setThreads(v)} />
            </Col>
          </Row>
          <Row gutter={[16, 12]} style={{ marginTop: 12 }}>
            <Col xs={24} md={8}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("超时")}</Text>
              <Select
                style={{ width: "100%" }}
                value={timeoutMode}
                onChange={(v) => setTimeoutMode(v as number | "custom")}
                options={TIMEOUT_OPTIONS}
              />
              {timeoutMode === "custom" && (
                <InputNumber
                  style={{ width: "100%", marginTop: 8 }}
                  min={1}
                  max={86400}
                  value={customTimeout}
                  onChange={(v) => setCustomTimeout(v ?? 3600)}
                  suffix={$t("秒")}
                />
              )}
            </Col>
            <Col xs={24} md={16}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("标签")}</Text>
              <Select
                mode="tags"
                style={{ width: "100%" }}
                value={tags}
                onChange={(v) => setTags(v)}
                placeholder={$t("输入后回车添加标签，可多个")}
                open={false}
              />
            </Col>
          </Row>

          {useNextAssets && (
            <>
              <Divider plain>{$t("NextAssets 引擎")}</Divider>
              <Row gutter={[16, 12]}>
                <Col xs={24} sm={12} md={8}>
                  <Space>
                    <Text>{$t("网站截图")}</Text>
                    <Switch
                      checked={screenshot}
                      onChange={setScreenshot}
                      checkedChildren={$t("开")}
                      unCheckedChildren={$t("关")}
                    />
                  </Space>
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <Space>
                    <Text>{$t("目录探测")}</Text>
                    <Switch checked={dirScan} onChange={setDirScan} checkedChildren={$t("开")} unCheckedChildren={$t("关")} />
                  </Space>
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <Space>
                    <Text>{$t("同源爬虫")}</Text>
                    <Switch checked={crawl} onChange={setCrawl} checkedChildren={$t("开")} unCheckedChildren={$t("关")} />
                  </Space>
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <Space>
                    <Text>{$t("子域名爆破")}</Text>
                    <Switch checked={subdomainBrute} onChange={setSubdomainBrute} checkedChildren={$t("开")} unCheckedChildren={$t("关")} />
                  </Space>
                </Col>
                <Col span={24}>
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    {$t("Web 服务默认做 CORS 响应头检查与 Source Map 识别;目录探测使用内置常见路径字典并限速,爬虫只访问同源链接(2 层 / 30 页)。")}
                  </Text>
                </Col>
              </Row>
            </>
          )}

          {useFscan && (
            <>
              <Divider plain>{$t("fscan 引擎")}</Divider>
              <Row gutter={[16, 12]} style={{ marginBottom: 8 }}>
                <Col xs={24} sm={12} md={8}>
                  <Space>
                    <Text>{$t("弱口令检测")}</Text>
                    <Switch
                      checked={brute}
                      onChange={(v) => {
                        setBrute(v);
                        setFscanValues((prev) => {
                          const next = { ...prev };
                          if (v) delete next["-nobr"];
                          else next["-nobr"] = "true";
                          return next;
                        });
                      }}
                      checkedChildren={$t("开")}
                      unCheckedChildren={$t("关")}
                    />
                  </Space>
                </Col>
                <Col xs={24} sm={12} md={8}>
                  <Space>
                    <Text>{$t("POC 扫描")}</Text>
                    <Switch
                      checked={poc}
                      onChange={(v) => {
                        setPoc(v);
                        setFscanValues((prev) => {
                          const next = { ...prev };
                          if (v) {
                            delete next["-nopoc"];
                            next["enable_poc"] = "true";
                          } else {
                            delete next["enable_poc"];
                            next["-nopoc"] = "true";
                          }
                          return next;
                        });
                      }}
                      checkedChildren={$t("开")}
                      unCheckedChildren={$t("关")}
                    />
                  </Space>
                </Col>
                <Col span={24}>
                  <Text type="secondary" style={{ fontSize: 12 }}>
                    {$t("POC 扫描使用 fscan 自带的检查集；Lite 不含单独维护的 NextAssets POC 包。默认关闭。界面不会展示利用载荷。")}
                  </Text>
                </Col>
              </Row>
              {(() => {
                const groups: Record<string, FscanField[]> = {};
                for (const f of fscanFields) {
                  if (f.key === "-nopoc" || f.key === "-nobr") continue;
                  (groups[f.group || "other"] ||= []).push(f);
                }
                const order = [
                  ...FSCAN_GROUP_ORDER.filter((g) => groups[g]?.length),
                  ...Object.keys(groups).filter((g) => !FSCAN_GROUP_ORDER.includes(g)),
                ];
                const setVal = (key: string, value: string) =>
                  setFscanValues((prev) => ({ ...prev, [key]: value }));
                return order.map((group) => {
                  const fields = groups[group] || [];
                  const switches = fields.filter((f) => f.type === "switch");
                  const inputs = fields.filter((f) => f.type !== "switch");
                  return (
                    <section key={group} className="fscan-section">
                      <div className="fscan-section-title">{fscanGroupLabel(group)}</div>
                      {switches.length > 0 && (
                        <div className="fscan-switch-row">
                          {switches.map((f) => (
                            <label key={f.key} className="fscan-switch-item">
                              <span>{fscanFieldLabel(f)}</span>
                              <Switch
                                checked={fscanValues[f.key] === "true"}
                                onChange={(v) => setVal(f.key, v ? "true" : "")}
                              />
                            </label>
                          ))}
                        </div>
                      )}
                      {inputs.length > 0 && (
                        <Row gutter={[16, 12]}>
                          {inputs.map((f) => (
                            <Col key={f.key} xs={24} md={12}>
                              <span className="fscan-field-label">{fscanFieldLabel(f)}</span>
                              {f.type === "number" ? (
                                <InputNumber
                                  style={{ width: "100%" }}
                                  min={f.min}
                                  max={f.max}
                                  value={fscanValues[f.key] ? Number(fscanValues[f.key]) : undefined}
                                  onChange={(v) => setVal(f.key, v == null ? "" : String(v))}
                                  placeholder={f.placeholder}
                                />
                              ) : f.type === "select" ? (
                                <Select
                                  style={{ width: "100%" }}
                                  value={fscanValues[f.key] || f.default || undefined}
                                  onChange={(v) => setVal(f.key, v)}
                                  options={(f.options || []).map((o) => ({ value: o.value, label: o.label }))}
                                  allowClear
                                  placeholder={f.placeholder}
                                />
                              ) : f.type === "multi" ? (
                                <Select
                                  mode="multiple"
                                  style={{ width: "100%" }}
                                  value={(fscanValues[f.key] || "").split(",").filter(Boolean)}
                                  onChange={(v) => setVal(f.key, v.join(","))}
                                  options={(f.options || []).map((o) => ({ value: o.value, label: o.label }))}
                                  placeholder={f.placeholder}
                                />
                              ) : (
                                <Input
                                  value={fscanValues[f.key] || ""}
                                  onChange={(e) => setVal(f.key, e.target.value)}
                                  placeholder={f.placeholder}
                                />
                              )}
                            </Col>
                          ))}
                        </Row>
                      )}
                    </section>
                  );
                });
              })()}
            </>
          )}
        </>
      )}

      {}
      {step === 2 && (
        <>
          <Row gutter={[16, 12]}>
            <Col xs={24} md={12}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>
                {$t("任务名称")} <Text type="danger">*</Text>
              </Text>
              <Input
                value={taskNameTouched ? taskName : (taskName || defaultName)}
                onChange={(e) => {
                  setTaskName(e.target.value);
                  setTaskNameTouched(true);
                }}
                placeholder={defaultName || $t("例如：内网扫描 - 周期巡检")}
                maxLength={128}
              />
            </Col>
            <Col xs={24} md={12}>
              <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("目标节点")}</Text>
              <Space.Compact block style={{ marginBottom: 8 }}>
              <Button
                type={sliceMode || nodeIds.length > 1 ? "primary" : "default"}
                icon={<ClusterOutlined />}
                onClick={() => setSliceMode(!sliceMode)}
                title={$t("把目标列表轮询切分给所选在线节点(未选则使用全部在线节点)")}
              >
                {sliceMode || nodeIds.length > 1 ? $t("分片下发:开") : $t("分片下发:关")}
              </Button>
              <Select
                mode="multiple"
                allowClear
                maxTagCount="responsive"
                style={{ width: "100%" }}
                value={nodeIds}
                onChange={(v) => setNodeIds(v)}
                placeholder={$t("自动分配,可选择多个节点进行分片")}
                options={nodes.map((n) => ({
                  value: n.id,
                  disabled: n.status !== "online",
                  label: `${n.name}${n.region ? `(${n.region})` : ""}${n.status !== "online" ? $t(" · 离线") : ""}`,
                }))}
              />
              </Space.Compact>
            </Col>
          </Row>
          {onlineNodes.length === 0 && (
            <Alert
              type="warning"
              showIcon
              title={$t("当前没有在线的扫描节点,任务会保持「待执行」,节点上线后自动下发。")}
              style={{ marginBottom: 12 }}
            />
          )}
          {(sliceMode || nodeIds.length > 1) && (
            <Alert
              type="info"
              showIcon
              title={$t("分片下发已开启:目标列表将轮询切分给所有在线节点,每个节点一个子任务,多引擎并行扫描。")}
              style={{ marginBottom: 12 }}
            />
          )}

          {fixedProjectId == null && (
            <Row gutter={[16, 12]} style={{ marginTop: 12 }}>
              <Col xs={24} md={12}>
                <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>{$t("所属项目（可选）")}</Text>
                <Select
                  style={{ width: "100%" }}
                  value={projectId}
                  onChange={(v) => setProjectId(v ?? null)}
                  allowClear
                  placeholder={$t("不选择则不归属项目")}
                  options={projects.map((p) => ({ value: Number(p.id), label: p.name }))}
                />
                <Button
                  size="small"
                  type="link"
                  icon={<PlusOutlined />}
                  style={{ paddingLeft: 0, marginTop: 4 }}
                  onClick={() => setNewProjectOpen(true)}
                >
                  {$t("新建项目")}
                </Button>
                {newProjectOpen && (
                  <Card size="small" style={{ marginTop: 8 }}>
                    <Input
                      placeholder={$t("项目名称")}
                      value={newProjectName}
                      onChange={(e) => setNewProjectName(e.target.value)}
                      style={{ marginBottom: 8 }}
                    />
                    <Input
                      placeholder={$t("项目描述（可选）")}
                      value={newProjectDesc}
                      onChange={(e) => setNewProjectDesc(e.target.value)}
                      style={{ marginBottom: 8 }}
                    />
                    <Space>
                      <Button
                        size="small"
                        type="primary"
                        loading={newProjectSaving}
                        onClick={createInlineProject}
                      >
                        {$t("创建")}
                      </Button>
                      <Button size="small" onClick={() => setNewProjectOpen(false)}>
                        {$t("取消")}
                      </Button>
                    </Space>
                  </Card>
                )}
              </Col>
            </Row>
          )}

          <Divider />
          <Descriptions column={{ xs: 1, sm: 2, md: 3 }} size="small" bordered={false}>
            <Descriptions.Item label={$t("引擎")}><EngineTags engine={joinEngines(engines)} engines={engines} /></Descriptions.Item>
            <Descriptions.Item label={$t("并发线程")}>{threads}</Descriptions.Item>
            <Descriptions.Item label={$t("超时")}>{effectiveTimeout} {$t("秒")}</Descriptions.Item>
            {useNextAssets && (
              <Descriptions.Item label={$t("引擎选项")} span={{ xs: 1, sm: 2, md: 3 }}>
                <Space wrap size={4}>
                  <Tag color={screenshot ? "geekblue" : "default"}>{$t("网站截图")} {screenshot ? $t("开") : $t("关")}</Tag>
                  <Tag color={dirScan ? "geekblue" : "default"}>{$t("目录探测")} {dirScan ? $t("开") : $t("关")}</Tag>
                  <Tag color={crawl ? "geekblue" : "default"}>{$t("同源爬虫")} {crawl ? $t("开") : $t("关")}</Tag>
                  <Tag color={subdomainBrute ? "geekblue" : "default"}>{$t("子域名爆破")} {subdomainBrute ? $t("开") : $t("关")}</Tag>
                </Space>
              </Descriptions.Item>
            )}
            {useFscan && (
              <Descriptions.Item label={$t("fscan 参数")} span={{ xs: 1, sm: 2, md: 3 }}>
                <Space wrap size={4}>
                  {Object.entries(fscanValues)
                    .filter(([, v]) => v !== "" && v != null)
                    .map(([k, v]) => (
                      <Tag color="purple" key={k}>
                        {k}{v === "true" ? "" : ` ${v}`}
                      </Tag>
                    ))}
                </Space>
              </Descriptions.Item>
            )}
            <Descriptions.Item label={$t("端口")} span={{ xs: 1, sm: 2, md: 3 }}>
              <Paragraph style={{ marginBottom: 0 }} ellipsis={{ rows: 2 }} copyable={resolvedPorts.length < 200}>
                {resolvedPorts || "-"}
              </Paragraph>
            </Descriptions.Item>
            {tags.length > 0 && (
              <Descriptions.Item label={$t("标签")} span={{ xs: 1, sm: 2, md: 3 }}>
                <Space wrap size={4}>
                  {tags.map((t) => (
                    <Tag key={t}>{t}</Tag>
                  ))}
                </Space>
              </Descriptions.Item>
            )}
            <Descriptions.Item label={$t("目标统计")} span={{ xs: 1, sm: 2, md: 3 }}>
              <span>
              {$t("IP {0} 个", targetSummary.ips)}
              {targetSummary.cidrs > 0 && $t("，网段 {0} 个（约 {1} 台主机）", targetSummary.cidrs, targetSummary.cidrHosts)}
              {targetSummary.urls > 0 && `，URL ${targetSummary.urls}`}
              {$t("，域名 {0} 个，", targetSummary.domains)}
              <Text strong style={{ color: "var(--na-primary)" }}>
                {$t("合计约 {0} 个资产", targetSummary.totalHosts)}
              </Text>
              </span>
            </Descriptions.Item>
          </Descriptions>
        </>
      )}
      </div>
      </div>
    </Modal>
  );
}

export default TaskCreateModal;
