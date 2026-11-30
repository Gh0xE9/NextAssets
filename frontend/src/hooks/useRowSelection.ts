import { useCallback, useRef, useState } from "react";

export type RowKey = string | number;

/** Table row selection that keeps keys across pages and supports Shift+click ranges.
 *  getKey must return the same value (and type) as the Table rowKey. */
export function useRowSelection<T>(rows: T[], getKey: (record: T) => RowKey) {
  const [selected, setSelected] = useState<RowKey[]>([]);
  const lastKey = useRef<RowKey | null>(null);

  const clear = useCallback(() => {
    setSelected([]);
    lastKey.current = null;
  }, []);

  const onSelect = useCallback(
    (record: T, checked: boolean, _selectedRows: T[], ev?: Event | { nativeEvent?: Event }) => {
      const key = getKey(record);
      const keys = rows.map(getKey);
      const native = ((ev as { nativeEvent?: { shiftKey?: boolean } } | undefined)?.nativeEvent ?? ev) as
        | { shiftKey?: boolean }
        | undefined;
      const shift = !!native?.shiftKey;
      if (shift && lastKey.current != null) {
        const a = keys.indexOf(lastKey.current);
        const b = keys.indexOf(key);
        if (a >= 0 && b >= 0) {
          const [lo, hi] = a < b ? [a, b] : [b, a];
          const range = keys.slice(lo, hi + 1);
          setSelected((prev) => {
            const next = new Set(prev);
            range.forEach((k) => (checked ? next.add(k) : next.delete(k)));
            return Array.from(next);
          });
          return;
        }
      }
      lastKey.current = key;
      setSelected((prev) => {
        const next = new Set(prev);
        if (checked) next.add(key);
        else next.delete(key);
        return Array.from(next);
      });
    },
    [rows, getKey],
  );

  const onSelectAll = useCallback(
    (checked: boolean) => {
      const pageKeys = rows.map(getKey);
      setSelected((prev) => {
        if (checked) return Array.from(new Set([...prev, ...pageKeys]));
        const drop = new Set(pageKeys);
        return prev.filter((k) => !drop.has(k));
      });
    },
    [rows, getKey],
  );

  return {
    selected,
    setSelected,
    clear,
    rowSelection: {
      selectedRowKeys: selected,
      onSelect,
      onSelectAll,
      preserveSelectedRowKeys: true,
    },
  };
}

export function downloadCSV(filename: string, headers: string[], rows: Array<Array<string | number | undefined | null>>) {
  const esc = (s: string) => `"${String(s).replace(/"/g, '""')}"`;
  const body = [headers, ...rows.map((r) => r.map((c) => (c == null ? "" : String(c))))]
    .map((r) => r.map(esc).join(","))
    .join("\n");
  const blob = new Blob(["\ufeff" + body], { type: "text/csv;charset=utf-8" });
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = filename;
  a.click();
  URL.revokeObjectURL(url);
}
