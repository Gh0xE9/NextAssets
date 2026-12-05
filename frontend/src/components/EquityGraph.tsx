import { useEffect, useMemo, useRef } from "react";
import { Empty } from "antd";
import ReactECharts from "echarts-for-react";

import type { EquityResult } from "../api/intel";
import { useThemeMode } from "../theme/ThemeProvider";
import { $t } from "../i18n";

const ROOT_COLOR = "#3b82f6";
const LEVEL_COLORS = ["#3b82f6", "#10b981", "#f59e0b", "#8b5cf6", "#ec4899"];

function escapeHtml(text: string) {
  return text.replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c] as string)
  );
}

function shortName(name: string, max = 14) {
  return name.length > max ? `${name.slice(0, max - 1)}…` : name;
}

export default function EquityGraph({
  result,
  height = "clamp(420px, 60vh, 720px)",
  onSelect,
}: {
  result: EquityResult;
  height?: number | string;
  onSelect?: (company: string) => void;
}) {
  const { isDark } = useThemeMode();
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const chartRef = useRef<ReactECharts | null>(null);

  useEffect(() => {
    const el = wrapRef.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => {
      try {
        chartRef.current?.getEchartsInstance()?.resize();
      } catch {
        // ignore
      }
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [result.node_count]);

  const option = useMemo(() => {
    const nodes = result.nodes ?? [];
    const edges = result.edges ?? [];
    const labelColor = isDark ? "#e2e8f0" : "#334155";
    const edgeLabelColor = isDark ? "#cbd5e1" : "#475569";
    const edgeColor = isDark ? "#475569" : "#94a3b8";
    return {
      backgroundColor: "transparent",
      tooltip: {
        trigger: "item",
        confine: true,
        backgroundColor: isDark ? "#1e293b" : "#ffffff",
        borderColor: isDark ? "#334155" : "#e2e8f0",
        textStyle: { color: isDark ? "#f1f5f9" : "#0f172a" },
        formatter: (params: { dataType?: string; data?: Record<string, unknown> }) => {
          const d = params.data as
            | { raw?: { name: string; percent?: string; actual?: string; capital?: string; status?: string; level: number } }
            | undefined;
          if (params.dataType === "edge" && d) {
            const p = (d as { percent?: string }).percent;
            return $t("持股比例") + `: <b>${escapeHtml(p || "—")}</b>`;
          }
          const n = d?.raw;
          if (!n) return "";
          const rows: string[] = [`<b>${escapeHtml(n.name)}</b>`];
          if (n.level === 0) rows.push($t("查询企业"));
          else rows.push($t("层级") + `: ${n.level}`);
          if (n.percent) rows.push($t("直接持股") + `: ${escapeHtml(n.percent)}`);
          if (n.actual) rows.push($t("穿透持股") + `: ${escapeHtml(n.actual)}`);
          if (n.capital) rows.push($t("注册资本") + `: ${escapeHtml(n.capital)}`);
          if (n.status) rows.push($t("状态") + `: ${escapeHtml(n.status)}`);
          return `<div style="max-width:320px;white-space:normal;line-height:1.6">${rows.join("<br/>")}</div>`;
        },
      },
      legend: {
        bottom: 0,
        data: [$t("查询企业"), $t("一级"), $t("二级"), $t("三级及以外")],
        textStyle: { fontSize: 12, color: labelColor },
      },
      series: [
        {
          type: "graph",
          layout: "force",
          roam: true,
          draggable: true,
          edgeSymbol: ["none", "arrow"],
          edgeSymbolSize: 8,
          categories: [
            { name: $t("查询企业"), itemStyle: { color: ROOT_COLOR } },
            { name: $t("一级"), itemStyle: { color: LEVEL_COLORS[1] } },
            { name: $t("二级"), itemStyle: { color: LEVEL_COLORS[2] } },
            { name: $t("三级及以外"), itemStyle: { color: LEVEL_COLORS[3] } },
          ],
          label: {
            show: true,
            position: "bottom",
            fontSize: 12,
            color: labelColor,
            formatter: (p: { name: string }) => shortName(p.name),
          },
          emphasis: { focus: "adjacency", lineStyle: { width: 3 } },
          force: { repulsion: 420, edgeLength: [90, 170], gravity: 0.08, layoutAnimation: true },
          data: nodes.map((n) => ({
            id: n.id || n.name,
            name: n.name,
            category: n.level === 0 ? 0 : n.level === 1 ? 1 : n.level === 2 ? 2 : 3,
            symbolSize: n.level === 0 ? 58 : Math.max(26, 44 - n.level * 6),
            raw: n,
          })),
          links: edges.map((e) => ({
            source: e.from,
            target: e.to,
            percent: e.percent,
            label: { show: Boolean(e.percent), formatter: e.percent || "", fontSize: 11, color: edgeLabelColor },
            lineStyle: { curveness: 0.12, color: edgeColor, width: 1.5 },
          })),
        },
      ],
    };
  }, [result, isDark]);

  const onEvents = useMemo(
    () => ({
      click: (params: { dataType?: string; name?: string; data?: { raw?: { level: number } } }) => {
        if (params.dataType !== "node" || !params.name || !onSelect) return;
        if (params.data?.raw?.level === 0) return;
        onSelect(params.name);
      },
    }),
    [onSelect]
  );

  if (!result.nodes?.length || result.node_count <= 1) {
    return (
      <Empty
        image={Empty.PRESENTED_IMAGE_SIMPLE}
        description={$t("未找到股权穿透关系，该企业可能没有对外投资或股东信息披露")}
      />
    );
  }

  return (
    <div ref={wrapRef} style={{ height, width: "100%" }}>
      <ReactECharts
        ref={chartRef}
        option={option}
        notMerge
        lazyUpdate
        style={{ height: "100%", width: "100%" }}
        onEvents={onEvents}
      />
    </div>
  );
}
