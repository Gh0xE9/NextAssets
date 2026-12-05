import { Button, Dropdown, Modal, Popconfirm, Space, Tooltip, message } from "antd";
import type { MenuProps } from "antd";
import { CaretRightOutlined, DeleteOutlined, MoreOutlined, PauseOutlined, RedoOutlined, StopOutlined } from "@ant-design/icons";
import { useState } from "react";
import { cancelScanTask, deleteScanTask, pauseScanTask, resumeScanTask, retryScanTask, DistScanTask } from "../api/dist";
import { reportError } from "../api/client";
import { usePerm } from "../hooks/usePerm";

import { $t } from "../i18n";

export const TASK_STATUS_MAP: Record<string, { color: string; label: string }> = {
  pending: { color: "orange", label: $t("待执行") },
  dispatched: { color: "blue", label: $t("已下发") },
  running: { color: "blue", label: $t("运行中") },
  paused: { color: "gold", label: $t("已暂停") },
  interrupted: { color: "volcano", label: $t("已中断") },
  retry_wait: { color: "purple", label: $t("等待重试") },
  completed: { color: "green", label: $t("已完成") },
  failed: { color: "red", label: $t("失败") },
  cancelled: { color: "default", label: $t("已取消") },
};

export const ACTIVE_TASK_STATUS = ["pending", "dispatched", "running", "interrupted", "retry_wait"];

export const PAUSABLE = ["pending", "dispatched", "running", "interrupted", "retry_wait"];
export const RESUMABLE = ["paused", "interrupted", "retry_wait"];
export const CANCELLABLE = ["pending", "dispatched", "running", "paused", "interrupted", "retry_wait"];


export function taskIsActive(status?: string) {
  return CANCELLABLE.includes(status ?? "");
}

export function confirmDeleteTasks(opts: {
  count: number;
  hasActive?: boolean;
  onOk: () => Promise<void> | void;
}) {
  const runningNote = opts.hasActive ? `${$t("任务仍在执行，将先取消再删除。")} ` : "";
  Modal.confirm({
    title: opts.count <= 1 ? $t("确认删除该任务？") : $t("确认删除选中的 {0} 个任务？", opts.count),
    content: runningNote + $t("删除后任务记录和扫描日志将被清除，已发现的资产仍保留在资产中心。"),
    okText: $t("删除"),
    okButtonProps: { danger: true },
    cancelText: $t("返回"),
    onOk: opts.onOk,
  });
}

export function TaskControlButtons({ task, onChanged, size = "small" }: { task: DistScanTask; onChanged?: () => void; size?: "small" | "middle" }) {
  const [busy, setBusy] = useState<string | null>(null);
  const perm = usePerm();
  if (!perm.canWrite) return null;
  const status = task.status ?? "";
  const run = async (key: string, fn: () => Promise<unknown>, ok: string) => {
    try {
      setBusy(key);
      await fn();
      message.success(ok);
      onChanged?.();
    } catch (err) {
      reportError(err);
    } finally {
      setBusy(null);
    }
  };
  return (
    <Space size={6} wrap>
      {PAUSABLE.includes(status) && (
        <Tooltip title={$t("停止执行并保存断点,已完成的目标不会重复扫描")}>
          <Button size={size} icon={<PauseOutlined />} loading={busy === "pause"} onClick={() => run("pause", () => pauseScanTask(task.id), $t("任务已暂停"))}>
            {$t("暂停")}
          </Button>
        </Tooltip>
      )}
      {RESUMABLE.includes(status) && (
        <Tooltip title={$t("从断点继续,原节点不在线时自动换到其他在线节点")}>
          <Button size={size} type="primary" ghost icon={<CaretRightOutlined />} loading={busy === "resume"} onClick={() => run("resume", () => resumeScanTask(task.id), $t("任务已恢复"))}>
            {status === "retry_wait" ? $t("立即重试") : $t("恢复")}
          </Button>
        </Tooltip>
      )}
      {status === "failed" && (
        <Tooltip title={$t("从断点重新执行未完成的目标")}>
          <Button size={size} icon={<RedoOutlined />} loading={busy === "retry"} onClick={() => run("retry", () => retryScanTask(task.id), $t("已重新下发"))}>
            {$t("重试")}
          </Button>
        </Tooltip>
      )}
      {CANCELLABLE.includes(status) && (
        <Popconfirm title={$t("确认取消该任务？取消后不能恢复")} onConfirm={() => run("cancel", () => cancelScanTask(task.id), $t("取消请求已提交"))} okText={$t("取消任务")} cancelText={$t("返回")}>
          <Button size={size} danger icon={<StopOutlined />} loading={busy === "cancel"}>
            {$t("取消")}
          </Button>
        </Popconfirm>
      )}
    </Space>
  );
}

/**
 * Compact row actions for task tables: a "Details" link plus a "More" menu with
 * the controls that apply to the task's current status. Keeps the action column
 * narrow and the same width on every row.
 */
export function TaskRowActions({ task, onChanged, onDetail }: { task: DistScanTask; onChanged?: () => void; onDetail: () => void }) {
  const [busy, setBusy] = useState(false);
  const perm = usePerm();
  const status = task.status ?? "";
  const run = async (fn: () => Promise<unknown>, ok: string) => {
    try {
      setBusy(true);
      await fn();
      message.success(ok);
      onChanged?.();
    } catch (err) {
      reportError(err);
    } finally {
      setBusy(false);
    }
  };
  const items: MenuProps["items"] = [];
  if (PAUSABLE.includes(status)) items.push({ key: "pause", icon: <PauseOutlined />, label: $t("暂停") });
  if (RESUMABLE.includes(status)) items.push({ key: "resume", icon: <CaretRightOutlined />, label: status === "retry_wait" ? $t("立即重试") : $t("恢复") });
  if (status === "failed") items.push({ key: "retry", icon: <RedoOutlined />, label: $t("重试") });
  if (CANCELLABLE.includes(status)) items.push({ key: "cancel", icon: <StopOutlined />, label: $t("取消"), danger: true });
  const onMenu: MenuProps["onClick"] = ({ key, domEvent }) => {
    domEvent.stopPropagation();
    if (key === "pause") void run(() => pauseScanTask(task.id), $t("任务已暂停"));
    if (key === "resume") void run(() => resumeScanTask(task.id), $t("任务已恢复"));
    if (key === "retry") void run(() => retryScanTask(task.id), $t("已重新下发"));
    if (key === "cancel")
      Modal.confirm({
        title: $t("确认取消该任务？取消后不能恢复"),
        okText: $t("取消任务"),
        okButtonProps: { danger: true },
        cancelText: $t("返回"),
        onOk: () => run(() => cancelScanTask(task.id), $t("取消请求已提交")),
      });
  };
  return (
    <span className="table-actions">
      <Button type="link" size="small" onClick={onDetail}>
        {$t("详情")}
      </Button>
      {perm.canWrite && (
        <Button
          type="link"
          size="small"
          danger
          icon={<DeleteOutlined />}
          loading={busy}
          onClick={(e) => {
            e.stopPropagation();
            confirmDeleteTasks({
              count: 1,
              hasActive: taskIsActive(status),
              onOk: () => run(() => deleteScanTask(task.id), $t("任务已删除")),
            });
          }}
        >
          {$t("删除")}
        </Button>
      )}
      {perm.canWrite && items.length > 0 && (
        <Dropdown trigger={["click"]} menu={{ items, onClick: onMenu }}>
          <Button type="link" size="small" loading={busy} onClick={(e) => e.stopPropagation()}>
            {$t("更多")}
            <MoreOutlined />
          </Button>
        </Dropdown>
      )}
    </span>
  );
}
