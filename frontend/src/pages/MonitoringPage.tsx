import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import {
  Alert, Button, Card, Empty, Space, Table, Tabs, Tag, Typography, message,
} from "antd";
import { AlertOutlined, ReloadOutlined, SafetyCertificateOutlined, WarningOutlined } from "@ant-design/icons";
import PageHeader from "../components/PageHeader";
import StatChips from "../components/StatChips";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";
import { usePerm } from "../hooks/usePerm";
import { reportError } from "../api";
import { getWatchStatus, listWatchFindings, runWatchNow, type WatchFinding } from "../api/product";

const { Text } = Typography;

function sevColor(s: string) {
  switch (s) {
    case "critical": return "red";
    case "high": return "volcano";
    case "medium": return "gold";
    default: return "default";
  }
}

function sevLabel(s: string) {
  switch (s) {
    case "critical": return $t("紧急");
    case "high": return $t("高");
    case "medium": return $t("中");
    case "low": return $t("低");
    default: return s;
  }
}

export default function MonitoringPage() {
  const perm = usePerm();
  const [status, setStatus] = useState<Awaited<ReturnType<typeof getWatchStatus>>["data"] | null>(null);
  const [certs, setCerts] = useState<WatchFinding[]>([]);
  const [ports, setPorts] = useState<WatchFinding[]>([]);
  const [loading, setLoading] = useState(true);
  const [running, setRunning] = useState(false);
  const [tab, setTab] = useState("certs");

  const load = async () => {
    setLoading(true);
    try {
      const [st, c, p] = await Promise.all([
        getWatchStatus(),
        listWatchFindings("cert"),
        listWatchFindings("port"),
      ]);
      setStatus(st.data);
      const certList = c.data.items || [];
      const portList = p.data.items || [];
      setCerts(certList);
      setPorts(portList);
      setTab((cur) => {
        if ((cur === "certs" || cur === "cert") && certList.length === 0 && portList.length > 0) return "ports";
        return cur;
      });
    } catch (err) {
      reportError(err, $t("加载失败"));
    } finally {
      setLoading(false);
    }
  };

  useEffect(() => { void load(); }, []);

  const runNow = async () => {
    setRunning(true);
    try {
      await runWatchNow();
      message.success($t("已根据当前资产清单重新评估"));
      await load();
    } catch (err) {
      reportError(err, $t("评估失败"));
    } finally {
      setRunning(false);
    }
  };

  const host = (r: WatchFinding) => r.domain || r.ip || "—";

  const certCols = [
    {
      title: $t("资产"),
      render: (_: unknown, r: WatchFinding) => (
        <Link to={`/assets/${r.asset_id}`}>{host(r)}{r.port ? `:${r.port}` : ""}</Link>
      ),
    },
    { title: $t("主题"), dataIndex: "fingerprint", ellipsis: true, render: (v: string) => v || "—" },
    {
      title: $t("剩余天数"),
      dataIndex: "days_left",
      width: 110,
      render: (n: number) => (
        <Text type={n < 0 ? "danger" : n <= 7 ? "warning" : undefined}>
          {n < 0 ? $t("已过期 {0} 天", -n) : n}
        </Text>
      ),
    },
    {
      title: $t("窗口"),
      dataIndex: "window_days",
      width: 90,
      render: (n: number) => (n === 0 ? $t("已过期") : `${n}${$t("天")}`),
    },
    {
      title: $t("级别"),
      dataIndex: "severity",
      width: 90,
      render: (s: string) => <Tag color={sevColor(s)}>{sevLabel(s)}</Tag>,
    },
    { title: $t("说明"), dataIndex: "detail", ellipsis: true },
  ];

  const portCols = [
    {
      title: $t("资产"),
      render: (_: unknown, r: WatchFinding) => <Link to={`/assets/${r.asset_id}`}>{host(r)}</Link>,
    },
    { title: $t("端口"), dataIndex: "port", width: 80 },
    { title: $t("服务"), dataIndex: "fingerprint", width: 140, render: (v: string) => v || "—" },
    {
      title: $t("级别"),
      dataIndex: "severity",
      width: 90,
      render: (s: string) => <Tag color={sevColor(s)}>{sevLabel(s)}</Tag>,
    },
    { title: $t("说明"), dataIndex: "detail", ellipsis: true },
    { title: $t("更新时间"), dataIndex: "updated_at", width: 200, render: (v: string) => formatDateTime(v, false) },
  ];

  return (
    <div className="page-fill">
      <PageHeader
        icon={<AlertOutlined />}
        title={$t("暴露监测")}
        subtitle={$t("持续检查已知资产的证书到期时间和受监视的开放端口，并通过已配置的通知渠道告警。默认不会对公网发起新的探测。")}
        extra={
          <Space wrap>
            {perm.canWrite && (
              <Button type="primary" icon={<ReloadOutlined />} loading={running} onClick={() => void runNow()}>
                {$t("立即评估")}
              </Button>
            )}
            {perm.canManageSettings && (
              <Link to="/settings?tab=watch">
                <Button>{$t("监测设置")}</Button>
              </Link>
            )}
          </Space>
        }
      />

      <StatChips
        items={[
          { key: "open", title: $t("未关闭发现"), value: status?.open ?? "—", color: (status?.open ?? 0) > 0 ? "#dc2626" : undefined, icon: <AlertOutlined /> },
          { key: "certs", title: $t("证书即将过期"), value: status?.certs ?? "—", color: (status?.certs ?? 0) > 0 ? "#d97706" : undefined, icon: <SafetyCertificateOutlined /> },
          { key: "ports", title: $t("高危端口"), value: status?.critical_ports_open ?? "—", color: (status?.critical_ports_open ?? 0) > 0 ? "#dc2626" : undefined, icon: <WarningOutlined /> },
        ]}
      />

      {status && (
        <Alert
          type={status.enabled ? "info" : "warning"}
          showIcon
          title={
            status.enabled
              ? $t("监测已启用，约每 {0} 分钟根据资产清单评估一次。告警冷却 {1} 小时，避免重复打扰。", status.interval_min, status.alert_cooldown_hours)
              : $t("监测当前已关闭，可在系统设置中启用。")
          }
        />
      )}

      <Card className="page-fill-card">
        <Tabs
          activeKey={tab}
          onChange={setTab}
          items={[
            {
              key: "certs",
              label: (
                <>
                  <SafetyCertificateOutlined /> {$t("证书到期")}{certs.length ? ` (${certs.length})` : ""}
                </>
              ),
              children: (
                <Table
                  rowKey="id"
                  loading={loading}
                  columns={certCols}
                  dataSource={certs}
                  scroll={{ x: 800 }}
                  pagination={false}
                  locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("没有即将过期或已过期的证书")} /> }}
                />
              ),
            },
            {
              key: "ports",
              label: (
                <>
                  <WarningOutlined /> {$t("高危端口")}{ports.length ? ` (${ports.length})` : ""}
                </>
              ),
              children: (
                <>
                  {status?.critical_ports?.length ? (
                    <Text type="secondary" style={{ display: "block", marginBottom: 8 }}>
                      {$t("监视端口")}: {status.critical_ports.join(", ")}
                    </Text>
                  ) : null}
                  <Table
                    rowKey="id"
                    loading={loading}
                    columns={portCols}
                    dataSource={ports}
                    scroll={{ x: 800 }}
                    pagination={false}
                    locale={{ emptyText: <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description={$t("没有发现受监视的开放端口")} /> }}
                  />
                </>
              ),
            },
          ]}
        />
      </Card>
    </div>
  );
}
