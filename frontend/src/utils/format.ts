import { lang } from "../i18n";

export function dateLocale(): string {
  return lang === "zh" ? "zh-CN" : "en-US";
}

const TZ_STORAGE_KEY = "nextassets.tz";

/** IANA zone from settings, or undefined to use the browser's local zone. */
export function displayTimeZone(): string | undefined {
  try {
    const v = localStorage.getItem(TZ_STORAGE_KEY)?.trim();
    if (v && v !== "auto") return v;
  } catch {
    /* ignore */
  }
  return undefined;
}

/** Parse an API timestamp. Naive values (no Z / offset) are treated as UTC. */
export function parseTimestamp(value?: string | number | Date | null): Date | null {
  if (value == null || value === "") return null;
  if (value instanceof Date) return Number.isNaN(value.getTime()) ? null : value;
  if (typeof value === "number") {
    const d = new Date(value);
    return Number.isNaN(d.getTime()) ? null : d;
  }
  const s = String(value).trim();
  if (!s) return null;
  if (/^\d+$/.test(s)) {
    const n = Number(s);
    const d = new Date(n < 1e12 ? n * 1000 : n);
    return Number.isNaN(d.getTime()) ? null : d;
  }
  const naive = /^\d{4}-\d{2}-\d{2}[ T]\d{2}:\d{2}(:\d{2}(\.\d+)?)?$/.test(s);
  const hasZone = /[zZ]|[+-]\d{2}:?\d{2}$/.test(s);
  const iso = naive && !hasZone ? s.replace(" ", "T") + "Z" : s;
  const d = new Date(iso);
  return Number.isNaN(d.getTime()) ? null : d;
}

function pad(n: number): string {
  return String(n).padStart(2, "0");
}

function zoneOffsetLabel(d: Date, timeZone?: string): string {
  try {
    const parts = new Intl.DateTimeFormat("en-US", {
      timeZone,
      timeZoneName: "shortOffset",
      hour: "2-digit",
    }).formatToParts(d);
    const raw = parts.find((p) => p.type === "timeZoneName")?.value ?? "";
    const m = raw.replace(/GMT/i, "UTC").match(/UTC([+-]\d{1,2}(?::\d{2})?)?/);
    if (m) {
      const off = m[1] || "+0";
      const norm = off.includes(":") ? off : /[+-]\d$/.test(off) ? off[0] + "0" + off.slice(1) + ":00" : off.length <= 3 ? off + ":00" : off;
      return "UTC" + (norm.startsWith("+") || norm.startsWith("-") ? norm : "+" + norm);
    }
    if (raw) return raw.replace(/GMT/i, "UTC");
  } catch {
    /* ignore */
  }
  const min = timeZone ? 0 : -d.getTimezoneOffset();
  const sign = min >= 0 ? "+" : "-";
  const abs = Math.abs(min);
  return `UTC${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)}`;
}

/** Format a stored UTC timestamp in the browser's local (or selected) timezone. */
export function formatDateTime(value?: string | number | Date | null, withSeconds = true): string {
  const d = parseTimestamp(value);
  if (!d) return "-";
  const tz = displayTimeZone();
  try {
    const opts: Intl.DateTimeFormatOptions = {
      timeZone: tz,
      year: "numeric",
      month: "2-digit",
      day: "2-digit",
      hour: "2-digit",
      minute: "2-digit",
      hour12: false,
    };
    if (withSeconds) opts.second = "2-digit";
    const parts = new Intl.DateTimeFormat("en-CA", opts).formatToParts(d);
    const get = (type: string) => parts.find((p) => p.type === type)?.value ?? "";
    const date = `${get("year")}-${get("month")}-${get("day")}`;
    const time = withSeconds ? `${get("hour")}:${get("minute")}:${get("second")}` : `${get("hour")}:${get("minute")}`;
    return `${date} ${time} ${zoneOffsetLabel(d, tz)}`;
  } catch {
    return d.toISOString();
  }
}
