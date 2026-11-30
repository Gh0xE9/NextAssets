import { api } from "./client";

export interface AutoscalePolicy {
  enabled: boolean;
  account_id: number;
  region: string;
  host_rule: string;
  min_nodes: number;
  max_nodes: number;
  max_instances: number;
  scale_up_cooldown_min: number;
  scale_down_enabled: boolean;
  idle_timeout_min: number;
  schedule_start: string;
  schedule_end: string;
  last_action?: string;
  last_action_at?: string | null;
  last_scale_up_at?: string | null;
  last_error?: string;
  last_error_at?: string | null;
  fail_count?: number;
  next_attempt_at?: string | null;
}

export type AutoscalePolicyInput = Pick<
  AutoscalePolicy,
  | "enabled"
  | "account_id"
  | "region"
  | "host_rule"
  | "min_nodes"
  | "max_nodes"
  | "max_instances"
  | "scale_up_cooldown_min"
  | "scale_down_enabled"
  | "idle_timeout_min"
  | "schedule_start"
  | "schedule_end"
>;

export interface AutoscaleNodeAction {
  node_id: number;
  name: string;
  instance_id: string;
  status: string;
  managed: boolean;
  busy: boolean;
  cloud_state: string;
  reason: string;
}

export interface AutoscalePlan {
  online: number;
  booting: number;
  managed_live: number;
  desired: number;
  queued_tasks: number;
  in_window: boolean;
  scale_up: number;
  scale_up_reason?: string;
  lost: AutoscaleNodeAction[];
  terminate: AutoscaleNodeAction[];
  notes: string[];
}

export interface AutoscaleManagedNode {
  node_id: number;
  name: string;
  status: string;
  instance_id: string;
  region: string;
  state: string;
  created_at: string;
  last_busy_at?: string | null;
}

export interface AutoscaleStatus {
  policy: AutoscalePolicy;
  plan: AutoscalePlan;
  managed: AutoscaleManagedNode[];
  test_mode?: boolean;
  list_error?: string;
}

export interface AutoscaleDryRun {
  policy: AutoscalePolicy;
  plan: AutoscalePlan;
  dry_run: boolean;
  list_error?: string;
}

export interface AutoscaleEvent {
  id: number;
  created_at: string;
  action: "scale_up" | "scale_down" | "replace" | "lost" | "error" | "policy" | string;
  count: number;
  reason: string;
  instance_ids: string;
  node_ids: string;
  error: string;
}

export const getAutoscaleStatus = () => api.get<AutoscaleStatus>("/api/v1/autoscale/status");
export const saveAutoscalePolicy = (data: AutoscalePolicyInput) =>
  api.put<{ message: string; policy: AutoscalePolicy }>("/api/v1/autoscale/policy", data);
export const listAutoscaleEvents = () => api.get<{ items: AutoscaleEvent[]; total: number }>("/api/v1/autoscale/events");
export const dryRunAutoscale = () => api.post<AutoscaleDryRun>("/api/v1/autoscale/dry-run");
