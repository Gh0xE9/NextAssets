import { useMemo } from "react";
import { useNavigate } from "react-router-dom";
import { Empty, Spin } from "antd";
import ReactECharts from "echarts-for-react";
import { useProjectTaskGraphQuery } from "../hooks/useAppQueries";

import { $t } from "../i18n";
const TASK_COLOR = "#1677ff";
const HOST_COLOR = "#52c41a";
const EDGE_COLOR = "#bfbfbf";

function truncate(text: string, max: number) {
  return text.length > max ? `${text.slice(0, max - 1)}…` : text;
}

function escapeHtml(text: string) {
  return text.replace(/[&<>"']/g, (c) =>
    ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c] as string)
  );
}

/**
 * 站点关联图谱:任务(蓝)→主机(绿) 的 force 布局关系图。
 * 数据来源 GET /api/projects/:id/task-graph(兼容层),点击主机节点跳转资产详情。
 */
export default function AssetGraphEcharts({
  projectId,
  height = "clamp(420px, 60vh, 680px)",
}: {
  projectId: number | null;
  height?: number | string;
}) {
  const navigate = useNavigate();
  const graphQuery = useProjectTaskGraphQuery(projectId ?? undefined);
  const nodes = useMemo(() => graphQuery.data?.nodes ?? [], [graphQuery.data]);
  const edges = useMemo(() => graphQuery.data?.edges ?? [], [graphQuery.data]);

  const option = useMemo(() => {
    return {
      tooltip: {
        trigger: "item",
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
              borderColor: "#fff",
              borderWidth: 1.5,
            },
            label: {
              show: true,
              position: "bottom",
              distance: 6,
              fontSize: 11,
              color: "#4b5563",
              textBorderColor: "#fff",
              textBorderWidth: 2,
              formatter: () => truncate(n.label || n.id, 18),
            },
          })),
          links: edges.map((e) => ({
            source: e.source,
            target: e.target,
            lineStyle: {
              color: EDGE_COLOR,
              width: 1,
              curveness: 0.15,
              opacity: 0.7,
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
  }, [nodes, edges]);

  const onEvents = {
    click: (params: { dataType?: string; data?: { nodeType?: string; asset_id?: number } }) => {
      if (params.dataType === "node" && params.data?.nodeType === "host" && params.data?.asset_id) {
        navigate(`/assets/${params.data.asset_id}`);
      }
    },
  };

  if (!projectId) {
    return <Empty description={$t("请先在右上角选择当前项目")} style={{ padding: 80 }} />;
  }
  if (graphQuery.isLoading) {
    return (
      <div style={{ textAlign: "center", padding: 100 }}>
        <Spin size="large" />
        <div style={{ marginTop: 12, color: "#8c8c8c" }}>{$t("加载关联数据...")}</div>
      </div>
    );
  }
  if (!nodes.length) {
    return <Empty description={$t("暂无关联数据")} style={{ padding: 80 }} />;
  }

  return (
    <ReactECharts
      option={option}
      onEvents={onEvents}
      notMerge
      style={{ width: "100%", height }}
    />
  );
}
