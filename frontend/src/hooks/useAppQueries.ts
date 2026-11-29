import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api } from "../api";
import type {
  ApiBalance,
  AssetGroup,
  AssetSummary,
  DashboardOverview,
  LatestLogEntry,
  NextRuns,
  ProjectDetailResponse,
  ProjectSummary,
  ProjectTask,
  ProjectTaskGraph,
  ScanAgent,
  SchedulerStatus,
  TaskListItem,
} from "../api/types";

type SchedulerDetailedStatus = {
  scheduler_running: boolean;
  tasks: Array<{
    task_id: number;
    project_id?: number | null;
    task_name: string;
    enabled: boolean;
    is_scheduled: boolean;
    next_run_time: string | null;
    interval_minutes: number;
    last_run_at: string | null;
    run_count?: number;
  }>;
  error?: string;
};

export type { AssetSummary };

export function useApiBalancesQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["api-balances"],
    queryFn: async () => (await api.get<ApiBalance[]>("/api/api-balances")).data ?? [],
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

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

export function useAgentsQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["agents"],
    queryFn: async () => (await api.get<ScanAgent[]>("/api/agents")).data ?? [],
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useDeleteAgentMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (id: number) => {
      await api.delete(`/api/agents/${id}`);
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["agents"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard-overview"] });
    },
  });
}

export function useUpdateAgentMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (params: { id: number; payload: Partial<ScanAgent> }) => {
      const { id, payload } = params;
      return (await api.put<ScanAgent>(`/api/agents/${id}`, payload)).data;
    },
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["agents"] });
      void queryClient.invalidateQueries({ queryKey: ["dashboard-overview"] });
    },
  });
}

export function useProjectsQuery() {
  return useQuery({
    queryKey: ["projects"],
    queryFn: async () => (await api.get<ProjectSummary[]>("/api/projects")).data ?? [],
  });
}

export function useProjectDetailQuery(projectId?: number, refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["project-detail", projectId],
    enabled: !!projectId,
    queryFn: async () => (await api.get<ProjectDetailResponse>(`/api/projects/${projectId}`)).data,
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useProjectTasksQuery(projectId?: number, refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["project-tasks", projectId],
    enabled: !!projectId,
    queryFn: async () => (await api.get<ProjectTask[]>(`/api/projects/${projectId}/tasks`)).data ?? [],
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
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

export function useTasksQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["tasks"],
    queryFn: async () => (await api.get<TaskListItem[]>("/api/tasks")).data ?? [],
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useSchedulerStatusQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["scheduler-status"],
    queryFn: async () => (await api.get<SchedulerStatus>("/api/tasks/scheduler-status")).data,
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useSchedulerDetailedStatusQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["scheduler-status-detailed"],
    queryFn: async () => (await api.get<SchedulerDetailedStatus>("/api/tasks/scheduler-status?detailed=true")).data,
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useAssetGroupsQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["asset-groups"],
    queryFn: async () => (await api.get<AssetGroup[]>("/api/asset-groups")).data ?? [],
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useLatestTaskLogsQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["latest-task-logs"],
    queryFn: async () => (await api.get<Record<number, LatestLogEntry>>("/api/tasks/logs/latest")).data ?? {},
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}

export function useNextRunsQuery(refetchIntervalMs = 0) {
  return useQuery({
    queryKey: ["next-runs"],
    queryFn: async () => (await api.get<NextRuns>("/api/tasks/next-runs")).data,
    refetchInterval: refetchIntervalMs > 0 ? refetchIntervalMs : false,
  });
}
