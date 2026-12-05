import { $t } from "../i18n";

export type TargetKind = "ip" | "cidr" | "domain" | "url";

export interface ParsedTarget {
  raw: string;
  kind: TargetKind;
  value: string; 
  hosts?: number; 
  invalid?: string; 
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
  if (bits === 32) return 1;
  if (bits === 31) return 2;
  return 2 ** hostBits - 2;
}

const IPV6_RE = /^[0-9a-f:]+$/i;
const HOST_PORT_RE = /^([a-z0-9.-]+):(\d{1,5})$/i;

export function parseTargets(text: string): ParsedTarget[] {
  const tokens = (text ?? "")
    .split(/[\n,;\s]+/)
    .map((s) => s.trim())
    .filter(Boolean);

  const seen = new Set<string>();
  const out: ParsedTarget[] = [];

  for (const raw of tokens) {
    
    if (/^https?:\/\//i.test(raw)) {
      let host = "";
      try {
        host = new URL(raw).hostname;
      } catch {
        out.push({ raw, kind: "url", value: raw, invalid: $t("URL 无法解析") });
        continue;
      }
      if (!host) {
        out.push({ raw, kind: "url", value: raw, invalid: $t("URL 无法解析") });
        continue;
      }
      const key = `url:${raw}`;
      if (seen.has(key)) continue;
      seen.add(key);
      out.push({ raw, kind: "url", value: raw });
      continue;
    }

    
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

    
    if (isIPv4(raw) || (raw.includes(":") && !raw.includes("://") && (IPV6_RE.test(raw) || (() => {
      const m = HOST_PORT_RE.exec(raw);
      if (!m) return false;
      const port = Number(m[2]);
      return port >= 1 && port <= 65535 && (isIPv4(m[1]) || DOMAIN_RE.test(m[1]));
    })()))) {
      if (seen.has(raw)) continue;
      seen.add(raw);
      out.push({ raw, kind: "ip", value: raw });
      continue;
    }

    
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

export function summarizeTargets(parsed: ParsedTarget[]): {
  urls: number;
  ips: number;
  cidrs: number;
  cidrHosts: number;
  domains: number;
  invalid: number;
  totalHosts: number;
} {
  let urls = 0;
  let ips = 0;
  let cidrs = 0;
  let cidrHosts = 0;
  let domains = 0;
  let invalid = 0;
  for (const t of parsed) {
    if (t.invalid) {
      invalid += 1;
      continue;
    }
    if (t.kind === "url") urls += 1;
    else if (t.kind === "ip") ips += 1;
    else if (t.kind === "cidr") {
      cidrs += 1;
      cidrHosts += t.hosts ?? 0;
    } else if (t.kind === "domain") domains += 1;
  }
  return { urls, ips, cidrs, cidrHosts, domains, invalid, totalHosts: urls + ips + cidrHosts + domains };
}

export function validTargetValues(parsed: ParsedTarget[]): string[] {
  return parsed.filter((t) => !t.invalid).map((t) => t.value);
}
