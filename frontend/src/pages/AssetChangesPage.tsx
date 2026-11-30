import { Card, Typography } from "antd";
import { ChangeHistoryTable } from "../components/ProjectMonitor";

import { $t } from "../i18n";
/** 全部项目的资产变化记录 */
export default function AssetChangesPage() {
  return (
    <div>
      <div style={{ marginBottom: 16 }}>
        <Typography.Title level={4} style={{ margin: 0 }}>{$t("资产变更")}</Typography.Title>
        <Typography.Text type="secondary">{$t("定时复扫与上一次结果对比产生的变化:新增端口、资产下线、资产恢复、标题变化")}</Typography.Text>
      </div>
      <Card>
        <ChangeHistoryTable />
      </Card>
    </div>
  );
}
