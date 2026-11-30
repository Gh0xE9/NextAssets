import { Card, Typography } from "antd";
import { ChangeHistoryTable } from "../components/ProjectMonitor";

import { $t } from "../i18n";

export default function AssetChangesPage() {
  return (
    <div className="page-fill">
      <div className="page-toolbar" style={{ alignItems: "flex-start", flexDirection: "column", gap: 4 }}>
        <Typography.Title level={4} style={{ margin: 0 }}>{$t("资产变更")}</Typography.Title>
        <Typography.Text type="secondary">{$t("定时复扫与上一次结果对比产生的变化:新增端口、资产下线、资产恢复、标题变化")}</Typography.Text>
      </div>
      <Card className="page-fill-card">
        <ChangeHistoryTable />
      </Card>
    </div>
  );
}
