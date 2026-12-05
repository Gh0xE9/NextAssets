import { useState } from "react";
import { Button, Dropdown, message } from "antd";
import { DownloadOutlined, FileExcelOutlined, FilePdfOutlined, FileTextOutlined } from "@ant-design/icons";
import { api } from "../api/client";

import { $t, lang } from "../i18n";
function fileNameFrom(disposition: string | undefined, fallback: string) {
  const m = disposition?.match(/filename\*=UTF-8''([^;]+)/i);
  if (m) {
    try {
      return decodeURIComponent(m[1]);
    } catch {
      
    }
  }
  return fallback;
}

export default function ReportExportButton({ scope, id, size }: { scope: "project" | "task"; id: number | string; size?: "small" | "middle" }) {
  const [busy, setBusy] = useState<string | null>(null);
  const reportBase = scope === "project" ? `/api/v1/projects/${id}/report` : `/api/v1/scan-tasks/${id}/report`;
  const exportBase = scope === "project" ? `/api/v1/projects/${id}/export` : `/api/v1/scan-tasks/${id}/export`;

  const download = async (format: "xlsx" | "pdf" | "csv" | "json") => {
    setBusy(format);
    const hide = message.loading($t("正在生成报告…"), 0);
    try {
      const url = format === "xlsx" || format === "pdf" ? reportBase : exportBase;
      const res = await api.get<Blob>(url, { params: { format, lang }, responseType: "blob", timeout: 180000, headers: { "X-Silent": "1" } });
      const blob = res.data;
      const contentType = String(res.headers["content-type"] ?? blob?.type ?? "");
      if (!(blob instanceof Blob) || blob.size === 0) {
        throw new Error($t("导出失败：服务器没有返回文件"));
      }
      const isHtmlError = contentType.includes("text/html");
      const isUnexpectedJson = format !== "json" && contentType.includes("application/json");
      const isUnexpectedPlain = format !== "csv" && contentType.includes("text/plain");
      if (isHtmlError || isUnexpectedJson || isUnexpectedPlain) {
        let msg = $t("导出失败");
        try {
          const parsed = JSON.parse(await blob.text()) as { error?: string; message?: string };
          msg = parsed.error || parsed.message || msg;
        } catch {
          // keep fallback message
        }
        throw new Error(msg);
      }
      const name = fileNameFrom(res.headers["content-disposition"] as string | undefined, `NextAssets_report.${format}`);
      const objectUrl = URL.createObjectURL(blob);
      const a = document.createElement("a");
      a.href = objectUrl;
      a.download = name;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(objectUrl), 10000);
      message.success($t("已导出 {0}", name));
    } catch (err) {
      let msg = $t("导出失败");
      const data = (err as { response?: { data?: Blob | { error?: string; message?: string } }; message?: string }).response?.data;
      if (data instanceof Blob) {
        try {
          msg = JSON.parse(await data.text()).error || msg;
        } catch {
          
        }
      } else if (data && typeof data === "object") {
        msg = data.error || data.message || msg;
      } else if ((err as { message?: string }).message) {
        msg = (err as { message: string }).message;
      }
      message.error(msg);
    } finally {
      hide();
      setBusy(null);
    }
  };

  return (
    <Dropdown
      trigger={["click"]}
      getPopupContainer={() => document.body}
      menu={{
        items: [
          { key: "csv", icon: <FileTextOutlined />, label: $t("导出全部资产 CSV") },
          { key: "json", icon: <FileTextOutlined />, label: $t("导出全部资产 JSON") },
          { key: "xlsx", icon: <FileExcelOutlined style={{ color: "#16a34a" }} />, label: $t("导出 Excel(.xlsx)") },
          { key: "pdf", icon: <FilePdfOutlined style={{ color: "#dc2626" }} />, label: $t("导出 PDF") },
        ],
        onClick: ({ key }) => void download(key as "xlsx" | "pdf" | "csv" | "json"),
      }}
    >
      <Button icon={<DownloadOutlined />} loading={busy !== null} size={size}>
        {$t("导出报告")}
      </Button>
    </Dropdown>
  );
}
