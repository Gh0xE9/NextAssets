
import { $t } from "../i18n";
// 资产目标智能解析：把用户粘贴的混合文本拆分为可下发的扫描目标。
// 支持:IPv4、CIDR 网段(自动展开统计主机数)、域名、URL(规范化提取 host)。

export type TargetKind = "ip" | "cidr" | "domain" | "url";

export interface ParsedTarget {
  raw: string;
  kind: TargetKind;
  value: string; // 规范化后的目标(下发给扫描器)
  hosts?: number; // CIDR 展开后的主机数
  invalid?: string; // 无法识别时的提示
}

const IPV4_RE = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/;
const DOMAIN_RE = /^(?:[a-z0-9](?:[a-z0-9-]*[a-z0-9])?\.)+[a-z]{2,}$/i;

function isIPv4(s: string): boolean {
  const m = s.match(IPV4_RE);
  if (!m) return false;
  return m.slice(1).every((p) => Number(p) <= 255);
}

function cidrHosts(cidr: string): number | undefined {
  const [ip, bitsRaw] = cidr.split("/");
  const bits = Number(bitsRaw);
  if (!isIPv4(ip) || !Number.isInteger(bits) || bits < 8 || bits > 32) return undefined;
  const hostBits = 32 - bits;
  if (hostBits >= 31) return Math.max(1, 2 ** hostBits - 2);
  return 2 ** hostBits - 2;
}

/** 拆分并识别一段粘贴文本中的所有扫描目标 */
export function parseTargets(text: string): ParsedTarget[] {
  const tokens = (text ?? "")
    .split(/[\n,;\s]+/)
    .map((s) => s.trim())
    .filter(Boolean);

  const seen = new Set<string>();
  const out: ParsedTarget[] = [];

  for (const raw of tokens) {
    // URL:提取 host(域名或 IP),保留下发为纯 host,协议/路径交给 HTTP 探测
    if (/^https?:\/\//i.test(raw)) {
      let host = "";
      try {
        host = new URL(raw).hostname;
      } catch {
        out.push({ raw, kind: "url", value: raw, invalid: $t("URL 无法解析") });
        continue;
      }
      const key = `host:${host}`;
      if (seen.has(key)) continue;
      seen.add(key);
      const kind: TargetKind = isIPv4(host) || host.includes("/") ? "ip" : "domain";
      out.push({ raw, kind, value: host });
      continue;
    }

    // CIDR
    if (raw.includes("/")) {
      const hosts = cidrHosts(raw);
      if (hosts !== undefined) {
        if (seen.has(raw)) continue;
        seen.add(raw);
        out.push({ raw, kind: "cidr", value: raw, hosts });
      } else {
        out.push({ raw, kind: "cidr", value: raw, invalid: $t("CIDR 格式无效(支持 8-32 位掩码)") });
      }
      continue;
    }

    // IPv4
    if (isIPv4(raw)) {
      if (seen.has(raw)) continue;
      seen.add(raw);
      out.push({ raw, kind: "ip", value: raw });
      continue;
    }

    // 域名
    if (DOMAIN_RE.test(raw)) {
      if (seen.has(raw.toLowerCase())) continue;
      seen.add(raw.toLowerCase());
      out.push({ raw, kind: "domain", value: raw.toLowerCase() });
      continue;
    }

    out.push({ raw, kind: "ip", value: raw, invalid: $t("无法识别的目标格式") });
  }

  return out;
}

/** 解析结果摘要(用于输入框下方的实时预览) */
export function summarizeTargets(parsed: ParsedTarget[]): {
  ips: number;
  cidrs: number;
  cidrHosts: number;
  domains: number;
  invalid: number;
  totalHosts: number;
} {
  let ips = 0;
  let cidrs = 0;
  let cidrHosts = 0;
  let domains = 0;
  let invalid = 0;
  for (const t of parsed) {
    if (t.invalid) invalid += 1;
    if (t.kind === "ip") ips += 1;
    else if (t.kind === "cidr") {
      cidrs += 1;
      cidrHosts += t.hosts ?? 0;
    } else if (t.kind === "domain") domains += 1;
  }
  return { ips, cidrs, cidrHosts, domains, invalid, totalHosts: ips + cidrHosts + domains };
}

/** 提交时下发的目标列表(仅取有效目标) */
export function validTargetValues(parsed: ParsedTarget[]): string[] {
  return parsed.filter((t) => !t.invalid).map((t) => t.value);
}
