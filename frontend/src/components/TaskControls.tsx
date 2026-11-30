import { Button, Popconfirm, Space, Tooltip, message } from "antd";
import { CaretRightOutlined, PauseOutlined, RedoOutlined, StopOutlined } from "@ant-design/icons";
import { useState } from "react";
import { cancelScanTask, pauseScanTask, resumeScanTask, retryScanTask, DistScanTask } from "../api/dist";
import { reportError } from "../api/client";

/** 任务状态(含暂停 / 中断 / 等待重试) */
export const TASK_STATUS_MAP: Record<string, { color: string; label: string }> = {
  pending: { color: "orange", label: "待执行" },
  dispatched: { color: "blue", label: "已下发" },
  running: { color: "blue", label: "运行中" },
  paused: { color: "gold", label: "已暂停" },
  interrupted: { color: "volcano", label: "已中断" },
  retry_wait: { color: "purple", label: "等待重试" },
  completed: { color: "green", label: "已完成" },
  failed: { color: "red", label: "失败" },
  cancelled: { color: "default", label: "已取消" },
};

/** 需要轮询刷新的状态 */
export const ACTIVE_TASK_STATUS = ["pending", "dispatched", "running", "interrupted", "retry_wait"];

const PAUSABLE = ["pending", "dispatched", "running", "interrupted", "retry_wait"];
const RESUMABLE = ["paused", "interrupted", "retry_wait"];
const CANCELLABLE = ["pending", "dispatched", "running", "paused", "interrupted", "retry_wait"];

/** 暂停 / 恢复 / 重试 / 取消 */
export function TaskControlButtons({ task, onChanged, size = "small" }: { task: DistScanTask; onChanged?: () => void; size?: "small" | "middle" }) {
  const [busy, setBusy] = useState<string | null>(null);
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
        <Tooltip title="停止执行并保存断点,已完成的目标不会重复扫描">
          <Button size={size} icon={<PauseOutlined />} loading={busy === "pause"} onClick={() => run("pause", () => pauseScanTask(task.id), "任务已暂停")}>
            暂停
          </Button>
        </Tooltip>
      )}
      {RESUMABLE.includes(status) && (
        <Tooltip title="从断点继续,原节点不在线时自动换到其他在线节点">
          <Button size={size} type="primary" ghost icon={<CaretRightOutlined />} loading={busy === "resume"} onClick={() => run("resume", () => resumeScanTask(task.id), "任务已恢复")}>
            {status === "retry_wait" ? "立即重试" : "恢复"}
          </Button>
        </Tooltip>
      )}
      {status === "failed" && (
        <Tooltip title="从断点重新执行未完成的目标">
          <Button size={size} icon={<RedoOutlined />} loading={busy === "retry"} onClick={() => run("retry", () => retryScanTask(task.id), "已重新下发")}>
            重试
          </Button>
        </Tooltip>
      )}
      {CANCELLABLE.includes(status) && (
        <Popconfirm title="确认取消该任务？取消后不能恢复" onConfirm={() => run("cancel", () => cancelScanTask(task.id), "取消请求已提交")} okText="取消任务" cancelText="返回">
          <Button size={size} danger icon={<StopOutlined />} loading={busy === "cancel"}>
            取消
          </Button>
        </Popconfirm>
      )}
    </Space>
  );
}
