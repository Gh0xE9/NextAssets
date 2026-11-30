export function clipLabel(name: string, max = 14): string {
  const text = (name ?? "").trim();
  if (text.length <= max) return text;
  const slice = text.slice(0, max);
  const breaks = [" ", "-", "_", ".", "/", "·"];
  let cut = -1;
  for (const ch of breaks) {
    cut = Math.max(cut, slice.lastIndexOf(ch));
  }
  const base = cut >= Math.floor(max * 0.45) ? slice.slice(0, cut) : slice;
  return `${base}…`;
}
