import { useState } from "react";
import { Button, Dropdown, message } from "antd";
import { DownloadOutlined, FileExcelOutlined, FilePdfOutlined } from "@ant-design/icons";
import { api } from "../api/client";

import { $t, lang } from "../i18n";
function fileNameFrom(disposition: string | undefined, fallback: string) {
  const m = disposition?.match(/filename\*=UTF-8''([^;]+)/i);
  if (m) {
    try {
      return decodeURIComponent(m[1]);
    } catch {
      /* 使用默认文件名 */
    }
  }
  return fallback;
}

/** 导出报告(项目或任务),Excel / PDF */
export default function ReportExportButton({ scope, id, size }: { scope: "project" | "task"; id: number | string; size?: "small" | "middle" }) {
  const [busy, setBusy] = useState<string | null>(null);
  const base = scope === "project" ? `/api/v1/projects/${id}/report` : `/api/v1/scan-tasks/${id}/report`;

  const download = async (format: "xlsx" | "pdf") => {
    setBusy(format);
    const hide = message.loading($t("正在生成报告…"), 0);
    try {
      const res = await api.get<Blob>(base, { params: { format, lang }, responseType: "blob", timeout: 180000, headers: { "X-Silent": "1" } });
      const name = fileNameFrom(res.headers["content-disposition"] as string | undefined, `NextAssets_report.${format}`);
      const url = URL.createObjectURL(res.data);
      const a = document.createElement("a");
      a.href = url;
      a.download = name;
      document.body.appendChild(a);
      a.click();
      a.remove();
      setTimeout(() => URL.revokeObjectURL(url), 10000);
      message.success($t("已导出 {0}", name));
    } catch (err) {
      let msg = $t("导出失败");
      const data = (err as { response?: { data?: Blob } }).response?.data;
      if (data instanceof Blob) {
        try {
          msg = JSON.parse(await data.text()).error || msg;
        } catch {
          /* 非 JSON 错误 */
        }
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
      menu={{
        items: [
          { key: "xlsx", icon: <FileExcelOutlined style={{ color: "#16a34a" }} />, label: $t("导出 Excel(.xlsx)") },
          { key: "pdf", icon: <FilePdfOutlined style={{ color: "#dc2626" }} />, label: $t("导出 PDF") },
        ],
        onClick: ({ key }) => void download(key as "xlsx" | "pdf"),
      }}
    >
      <Button icon={<DownloadOutlined />} loading={busy !== null} size={size}>
        {$t("导出报告")}
      </Button>
    </Dropdown>
  );
}
