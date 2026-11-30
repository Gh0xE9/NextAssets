import { useCallback, useState, type ReactNode } from "react";
import { Button, Checkbox, Divider, Popover, Space, Tag, Tooltip, Typography } from "antd";
import { SettingOutlined } from "@ant-design/icons";
import { Link } from "react-router-dom";
import type { AssetResultTotals } from "../api/types";
import { $t } from "../i18n";

const { Text } = Typography;

/* ---------- column picker ---------- */

export interface PickableColumn {
  key: string;
  title: ReactNode;
  /** Always shown and not listed in the picker (selection, IP, actions). */
  locked?: boolean;
}

const STORAGE_PREFIX = "nextassets.columns:";

function readStored(key: string): string[] | null {
  try {
    const raw = window.localStorage.getItem(STORAGE_PREFIX + key);
    if (!raw) return null;
    const v = JSON.parse(raw);
    return Array.isArray(v) ? v.map(String) : null;
  } catch {
    return null;
  }
}

/** Visible-column state persisted in localStorage under `nextassets.columns:<key>`. */
export function useColumnPicker(storageKey: string, defaults: string[]) {
  const [visible, setVisibleState] = useState<string[]>(() => readStored(storageKey) ?? defaults);
  const setVisible = useCallback(
    (keys: string[]) => {
      setVisibleState(keys);
      try {
        window.localStorage.setItem(STORAGE_PREFIX + storageKey, JSON.stringify(keys));
      } catch {
        /* storage unavailable */
      }
    },
    [storageKey],
  );
  const reset = useCallback(() => {
    setVisibleState(defaults);
    try {
      window.localStorage.removeItem(STORAGE_PREFIX + storageKey);
    } catch {
      /* storage unavailable */
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [storageKey, defaults.join(",")]);
  const isVisible = useCallback((key: string) => visible.includes(key), [visible]);
  return { visible, setVisible, reset, isVisible };
}

/** Filters antd columns by the picker state; locked columns always stay. */
export function pickColumns<T extends { key?: unknown }>(columns: T[], pickable: PickableColumn[], visible: string[]): T[] {
  const locked = new Set(pickable.filter((c) => c.locked).map((c) => c.key));
  const known = new Set(pickable.map((c) => c.key));
  return columns.filter((c) => {
    const k = String(c.key ?? "");
    return locked.has(k) || !known.has(k) || visible.includes(k);
  });
}

export function ColumnPickerButton({
  columns,
  visible,
  onChange,
  onReset,
}: {
  columns: PickableColumn[];
  visible: string[];
  onChange: (keys: string[]) => void;
  onReset: () => void;
}) {
  const options = columns.filter((c) => !c.locked);
  const content = (
    <div className="column-picker">
      <Checkbox.Group
        value={visible}
        onChange={(v) => onChange((v as string[]).filter(Boolean))}
        className="column-picker-list"
      >
        {options.map((c) => (
          <Checkbox key={c.key} value={c.key}>
            {c.title}
          </Checkbox>
        ))}
      </Checkbox.Group>
      <Divider style={{ margin: "8px 0" }} />
      <Space size={8} style={{ width: "100%", justifyContent: "space-between" }}>
        <Button size="small" type="link" style={{ paddingInline: 0 }} onClick={() => onChange(options.map((c) => c.key))}>
          {$t("全部显示")}
        </Button>
        <Button size="small" onClick={onReset}>
          {$t("恢复默认")}
        </Button>
      </Space>
    </div>
  );
  return (
    <Popover trigger="click" placement="bottomRight" title={$t("显示列")} content={content}>
      <Tooltip title={$t("列设置")}>
        <Button icon={<SettingOutlined />} aria-label={$t("列设置")} />
      </Tooltip>
    </Popover>
  );
}

/* ---------- result count badges ---------- */

export type ResultKind = "sensitive" | "api" | "urls" | "js" | "vulns";

/** Asset detail tab opened by each count. */
const RESULT_TAB: Record<ResultKind, string> = {
  sensitive: "sensitive",
  api: "api",
  urls: "spider",
  js: "js",
  vulns: "vulns",
};

export const RESULT_LABEL: Record<ResultKind, () => string> = {
  sensitive: () => $t("敏感信息"),
  api: () => $t("API 接口"),
  urls: () => "URL",
  js: () => $t("JS 文件"),
  vulns: () => $t("漏洞"),
};

const RESULT_COLOR: Record<ResultKind, string> = {
  sensitive: "red",
  api: "blue",
  urls: "cyan",
  js: "purple",
  vulns: "red",
};

export function ResultCountBadge({ assetId, kind, value }: { assetId?: number | string; kind: ResultKind; value?: number }) {
  const n = value ?? 0;
  if (!n) return <span className="result-count result-count-zero">0</span>;
  const tag = (
    <Tag color={RESULT_COLOR[kind]} className="result-count">
      {n > 999 ? "999+" : n}
    </Tag>
  );
  if (assetId == null) return tag;
  return (
    <Link to={`/assets/${assetId}?tab=${RESULT_TAB[kind]}`} onClick={(e) => e.stopPropagation()}>
      {tag}
    </Link>
  );
}

export interface CountedAsset {
  id?: number | string;
  counts?: Partial<AssetResultTotals> | null;
}

/** Column definitions for the scan result counts, shared by every asset table. */
export function resultCountColumns<T extends CountedAsset>(): Array<{
  title: ReactNode;
  key: string;
  width: number;
  align: "center";
  className: string;
  sorter: (a: T, b: T) => number;
  render: (_: unknown, r: T) => ReactNode;
}> {
  const kinds: ResultKind[] = ["sensitive", "api", "urls", "js", "vulns"];
  return kinds.map((kind) => ({
    title: RESULT_LABEL[kind](),
    key: `count_${kind}`,
    width: kind === "urls" ? 72 : 96,
    align: "center" as const,
    className: "cell-nowrap",
    sorter: (a: T, b: T) => (a.counts?.[kind] ?? 0) - (b.counts?.[kind] ?? 0),
    render: (_: unknown, r: T) => {
      const c = r.counts ?? {};
      const value = c[kind] ?? 0;
      if (kind === "urls" && value && !c.spider && c.dirscan) {
        return (
          <Link to={`/assets/${r.id}?tab=directory`} onClick={(e) => e.stopPropagation()}>
            <Tag color={RESULT_COLOR.urls} className="result-count">{value > 999 ? "999+" : value}</Tag>
          </Link>
        );
      }
      return <ResultCountBadge assetId={r.id} kind={kind} value={value} />;
    },
  }));
}

/** Sum of result counts over a list of assets (used for project scope). */
export function sumResultCounts(rows: CountedAsset[]): AssetResultTotals {
  return rows.reduce<AssetResultTotals>(
    (acc, r) => ({
      sensitive: acc.sensitive + (r.counts?.sensitive ?? 0),
      api: acc.api + (r.counts?.api ?? 0),
      js: acc.js + (r.counts?.js ?? 0),
      urls: acc.urls + (r.counts?.urls ?? 0),
    }),
    { sensitive: 0, api: 0, js: 0, urls: 0 },
  );
}

/** Source tasks inline: first task tag plus a "+N" tag with the rest in a tooltip. */
export function InlineSourceTasks({ tasks }: { tasks?: Array<{ task_id: number | string; name?: string }> | null }) {
  const list = Array.isArray(tasks) ? tasks : [];
  if (!list.length) return <Text type="secondary">-</Text>;
  const first = list[0];
  const rest = list.slice(1);
  const label = (t: { task_id: number | string; name?: string }) => t.name || `#${t.task_id}`;
  return (
    <span className="inline-tags">
      <Tooltip title={label(first)}>
        <Tag color="geekblue" className="inline-tag">
          {label(first)}
        </Tag>
      </Tooltip>
      {rest.length > 0 && (
        <Tooltip title={rest.map(label).join(", ")}>
          <Tag className="inline-tag-more">+{rest.length}</Tag>
        </Tooltip>
      )}
    </span>
  );
}
