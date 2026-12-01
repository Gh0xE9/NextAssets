import enDict from "./en.json";
import enAgent from "./en.agent.json";
import serverPairsBase from "./server.json";
import serverPairsAgent from "./server.agent.json";

const serverPairs = [...(serverPairsBase as [string, string][]), ...(serverPairsAgent as [string, string][])];

export type Lang = "zh" | "en";
const STORAGE_KEY = "nextassets.lang";

function detect(): Lang {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === "zh" || saved === "en") return saved;
  } catch {
    
  }
  return "en";
}

export const lang: Lang = detect();
if (typeof document !== "undefined") document.documentElement.lang = lang === "zh" ? "zh-CN" : "en";

export function setLang(l: Lang) {
  if (l === lang) return;
  try {
    localStorage.setItem(STORAGE_KEY, l);
  } catch {
    
  }
  window.location.reload();
}

const EN = { ...(enAgent as Record<string, string>), ...(enDict as Record<string, string>) };

function fill(s: string, args: unknown[]) {
  return args.length ? s.replace(/\{(\d+)\}/g, (m, i) => (Number(i) < args.length ? String(args[Number(i)] ?? "") : m)) : s;
}

export function $t(key: string, ...args: unknown[]): string {
  const s = lang === "en" ? EN[key] ?? key : key;
  return fill(s, args);
}

type Pattern = { re: RegExp; order: number[]; out: string[]; fixed: boolean };

function parseFormat(f: string) {
  const parts: string[] = [];
  const idx: number[] = [];
  let next = 0;
  let last = 0;
  const re = /%(?:\[(\d+)\])?[-+# 0]*\d*(?:\.\d+)?([dsvqwcTxf%])/g;
  let m: RegExpExecArray | null;
  while ((m = re.exec(f))) {
    if (m[2] === "%") continue;
    parts.push(f.slice(last, m.index));
    const n = m[1] ? Number(m[1]) - 1 : next;
    next = n + 1;
    idx.push(n);
    last = m.index + m[0].length;
  }
  parts.push(f.slice(last));
  return { parts, idx };
}

const esc = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

function compile(from: string, to: string): Pattern {
  const a = parseFormat(from);
  const b = parseFormat(to);
  if (!a.idx.length) return { re: new RegExp("^" + esc(from.trim()) + "$"), order: [], out: [to], fixed: true };
  const re = new RegExp("^" + a.parts.map(esc).join("([\\s\\S]+?)") + "$");
  
  const order = b.idx.map((arg) => a.idx.indexOf(arg));
  return { re, order, out: b.parts, fixed: false };
}

const exactTo: Record<Lang, Map<string, string>> = { zh: new Map(), en: new Map() };
const patternsTo: Record<Lang, Pattern[]> = { zh: [], en: [] };
for (const [zh, en] of serverPairs as [string, string][]) {
  const pz = parseFormat(zh);
  if (!pz.idx.length) {
    exactTo.en.set(zh.trim(), en.trim());
    exactTo.zh.set(en.trim(), zh.trim());
  } else {
    patternsTo.en.push(compile(zh, en));
    patternsTo.zh.push(compile(en, zh));
  }
}

for (const l of ["zh", "en"] as Lang[]) patternsTo[l].sort((x, y) => y.re.source.length - x.re.source.length);

function translateLine(s: string): string {
  const t = s.trim();
  if (!t) return s;
  const hit = exactTo[lang].get(t);
  if (hit !== undefined) return s.replace(t, hit);
  for (const p of patternsTo[lang]) {
    const m = p.re.exec(t);
    if (!m) continue;
    let o = p.out[0];
    p.order.forEach((g, j) => {
      o += (g >= 0 ? m[g + 1] : "") + p.out[j + 1];
    });
    return s.replace(t, o);
  }
  return s;
}

export function $td(s: unknown): string {
  if (s === null || s === undefined) return "";
  const str = String(s);
  if (!str || str.length > 2000) return str;
  if (str.includes("\n")) return str.split("\n").map(translateLine).join("\n");
  const direct = translateLine(str);
  if (direct !== str) return direct;
  
  const i = str.search(/[:：]\s/);
  if (i > 0) {
    const head = translateLine(str.slice(0, i + 1) + " ");
    const tail = translateLine(str.slice(i + 2));
    if (head !== str.slice(0, i + 1) + " " || tail !== str.slice(i + 2)) return head.trimEnd() + " " + tail;
  }
  return str;
}

if (typeof document !== "undefined" && lang === "en") document.title = $t(document.title);
