import type { ReactNode } from "react";
import { Button, Space, Typography } from "antd";
import { $t } from "../i18n";

const { Text } = Typography;

/** Compact bar shown while table rows are checked: count, clear, and batch actions. */
export default function SelectionBar({
  count,
  onClear,
  children,
}: {
  count: number;
  onClear: () => void;
  children?: ReactNode;
}) {
  if (count <= 0) return null;
  return (
    <div className="selection-bar">
      <Space size={8} wrap>
        <Text strong>{$t("已选 {0} 项", count)}</Text>
        <Button type="link" size="small" onClick={onClear} style={{ paddingInline: 0 }}>
          {$t("清除选择")}
        </Button>
      </Space>
      <Space size={8} wrap className="selection-bar-actions">
        {children}
      </Space>
    </div>
  );
}
