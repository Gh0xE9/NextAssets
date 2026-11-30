export function splitPortList(raw?: string | null): string[] {
  if (!raw) return [];
  return raw
    .split(/[,\n]+/)
    .map((s) => s.trim())
    .filter(Boolean);
}

export function summarizePortList(raw?: string | null): { preview: string; count: number; full: string } {
  const full = (raw ?? "").trim();
  const list = splitPortList(full);
  if (!full || full === "-") {
    return { preview: "-", count: 0, full: "" };
  }
  if (list.length <= 10 && full.length <= 72) {
    return { preview: full, count: list.length, full };
  }
  return {
    preview: `${list.slice(0, 8).join(", ")}…`,
    count: list.length,
    full,
  };
}
