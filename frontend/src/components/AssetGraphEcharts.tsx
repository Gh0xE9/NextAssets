import { useEffect, useMemo, useRef } from "react";
import { useNavigate } from "react-router-dom";
import { Empty, Spin } from "antd";
import ReactECharts from "echarts-for-react";
import { useProjectTaskGraphQuery } from "../hooks/useAppQueries";
import { useThemeMode } from "../theme/ThemeProvider";
import { $t } from "../i18n";

const TASK_COLOR = "#3b82f6";
const HOST_COLOR = "#10b981";

function truncate(text: string, max: number) {
  return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

function escapeHtml(text: string) {
  return text.replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c] as string)
  );
}

export default function AssetGraphEcharts({
  projectId,
  height = "clamp(420px, 60vh, 680px)",
}: {
  projectId: number | null;
  height?: number | string;
}) {
  const navigate = useNavigate();
  const { isDark } = useThemeMode();
  const wrapRef = useRef<HTMLDivElement | null>(null);
  const chartRef = useRef<ReactECharts | null>(null);
  const graphQuery = useProjectTaskGraphQuery(projectId ?? undefined);
  const nodes = useMemo(() => graphQuery.data?.nodes ?? [], [graphQuery.data]);
  const edges = useMemo(() => graphQuery.data?.edges ?? [], [graphQuery.data]);

  useEffect(() => {
    const el = wrapRef.current;
    if (!el || typeof ResizeObserver === "undefined") return;
    const ro = new ResizeObserver(() => {
      try {
        chartRef.current?.getEchartsInstance()?.resize();
      } catch {
        // ignore unmounted chart instance
      }
    });
    ro.observe(el);
    return () => ro.disconnect();
  }, [nodes.length]);

  const option = useMemo(() => {
    const labelColor = isDark ? "#cbd5e1" : "#475569";
    const borderStroke = isDark ? "#0f172a" : "#ffffff";
    const edgeColor = isDark ? "#475569" : "#cbd5e1";
    return {
      backgroundColor: "transparent",
      tooltip: {
        trigger: "item",
        backgroundColor: isDark ? "#1e293b" : "#ffffff",
        borderColor: isDark ? "#334155" : "#e2e8f0",
        textStyle: { color: isDark ? "#f1f5f9" : "#0f172a" },
        formatter: (params: { dataType?: string; data?: { nodeType?: string; nodeLabel?: string; name?: string } }) => {
          if (params.dataType === "node" && params.data) {
            const typeText = params.data.nodeType === "task" ? $t("任务") : $t("主机");
            const label = params.data.nodeLabel || params.data.name || "";
            return $t("<div style=\"max-width:320px;white-space:normal\">类型: <b>{0}</b><br/>名称: {1}</div>", typeText, escapeHtml(label));
          }
          return $t("关联");
        },
      },
      series: [
        {
          type: "graph",
          layout: "force",
          roam: true,
          draggable: true,
          data: nodes.map((n) => ({
            id: n.id,
            name: n.id,
            nodeType: n.type,
            nodeLabel: n.label,
            asset_id: n.asset_id,
            task_id: n.task_id,
            symbol: "circle",
            symbolSize: n.type === "task" ? 34 : 20,
            itemStyle: {
              color: n.type === "task" ? TASK_COLOR : HOST_COLOR,
              borderColor: borderStroke,
              borderWidth: 1.5,
            },
            label: {
              show: true,
              position: "bottom",
              distance: 6,
              fontSize: 11,
              color: labelColor,
              textBorderColor: borderStroke,
              textBorderWidth: 2,
              formatter: () => truncate(n.label || n.id, 18),
            },
          })),
          links: edges.map((e) => ({
            source: e.source,
            target: e.target,
            lineStyle: {
              color: edgeColor,
              width: 1.2,
              curveness: 0.15,
              opacity: 0.75,
            },
          })),
          force: {
            repulsion: 320,
            gravity: 0.15,
            edgeLength: [70, 150],
            layoutAnimation: true,
          },
          emphasis: {
            focus: "adjacency",
            label: { show: true },
          },
        },
      ],
    };
  }, [nodes, edges, isDark]);

  const onEvents = useMemo(
    () => ({
      click: (params: { dataType?: string; data?: { nodeType?: string; asset_id?: number } }) => {
        if (params.dataType === "node" && params.data?.nodeType === "host" && params.data?.asset_id) {
          navigate(`/assets/${params.data.asset_id}`);
        }
      },
    }),
    [navigate]
  );

  if (!projectId) {
    return <Empty description={$t("请先选择当前项目")} style={{ padding: 80 }} />;
  }
  if (graphQuery.isLoading) {
    return (
      <div style={{ textAlign: "center", padding: 100 }}>
        <Spin size="large" />
        <div style={{ marginTop: 12, color: "var(--na-text-3)" }}>{$t("加载关联数据...")}</div>
      </div>
    );
  }
  if (!nodes.length) {
    return <Empty description={$t("暂无关联数据")} style={{ padding: 80 }} />;
  }

  return (
    <div ref={wrapRef} style={{ width: "100%", height }}>
      <ReactECharts
        ref={chartRef}
        option={option}
        onEvents={onEvents}
        notMerge
        style={{ width: "100%", height: "100%" }}
      />
    </div>
  );
}
