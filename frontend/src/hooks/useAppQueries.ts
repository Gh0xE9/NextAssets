import { useQuery } from "@tanstack/react-query";
import { api } from "../api";
import type {
  AssetSummary,
  DashboardOverview,
  ProjectSummary,
  ProjectTaskGraph,
} from "../api/types";

export type { AssetSummary };

export function useDashboardOverviewQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["dashboard-overview"],
    queryFn: async () => (await api.get<DashboardOverview>("/api/dashboard/overview")).data,
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useNodesQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["dist-nodes"],
    queryFn: async () => (await api.get("/api/v1/nodes")).data ?? [],
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useProjectsQuery() {
  return useQuery({
    queryKey: ["projects"],
    queryFn: async () => (await api.get<ProjectSummary[]>("/api/projects")).data ?? [],
  });
}

export function useProjectTaskGraphQuery(projectId?: number, refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["project-task-graph", projectId],
    enabled: !!projectId,
    queryFn: async () => (await api.get<ProjectTaskGraph>(`/api/projects/${projectId}/task-graph`)).data,
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}
