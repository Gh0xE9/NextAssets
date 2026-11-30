import { lang } from "../i18n";

export function dateLocale(): string {
  return lang === "zh" ? "zh-CN" : "en-US";
}

export function formatDateTime(value?: string | number | Date | null, withSeconds = true): string {
  if (value == null || value === "") return "-";
  const d = value instanceof Date ? value : new Date(value);
  if (Number.isNaN(d.getTime())) return "-";
  const opts: Intl.DateTimeFormatOptions = {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  };
  if (withSeconds) opts.second = "2-digit";
  return d.toLocaleString(dateLocale(), opts);
}
