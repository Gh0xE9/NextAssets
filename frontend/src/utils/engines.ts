export const ENGINE_NEXTASSETS = "nextassets";
export const ENGINE_FSCAN = "fscan";
export const ENGINE_NUCLEI = "nuclei";

export type ScanEngineId = typeof ENGINE_NEXTASSETS | typeof ENGINE_FSCAN | typeof ENGINE_NUCLEI;

const KNOWN: ScanEngineId[] = [ENGINE_NEXTASSETS, ENGINE_FSCAN, ENGINE_NUCLEI];

export function parseEngines(engine?: string | null, engines?: string[] | null): ScanEngineId[] {
  const raw = engines && engines.length > 0
    ? engines
    : String(engine ?? "")
        .split(/[,+|;\s]+/)
        .map((s) => s.trim())
        .filter(Boolean);
  const out: ScanEngineId[] = [];
  const seen = new Set<string>();
  for (const item of raw) {
    const name = item.toLowerCase().trim() as ScanEngineId;
    if (!KNOWN.includes(name) || seen.has(name)) continue;
    seen.add(name);
    out.push(name);
  }
  return out;
}

export function joinEngines(engines: string[]): string {
  return parseEngines("", engines).join(",");
}

export function hasEngine(engines: string[], name: ScanEngineId): boolean {
  return parseEngines("", engines).includes(name);
}

export function normalizeEngines(engine?: string | null, engines?: string[] | null): ScanEngineId[] {
  const list = parseEngines(engine, engines);
  return list.length ? list : [ENGINE_NEXTASSETS];
}
