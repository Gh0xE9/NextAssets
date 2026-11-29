import React from "react";
import { Card, Statistic } from "antd";

export interface StatChipItem {
  key: string;
  title: string;
  value?: number | string;
  icon?: React.ReactNode;
  color?: string;
  suffix?: React.ReactNode;
  loading?: boolean;
}

/**
 * 统计指标卡片行：与现有暗色描边风格保持一致的通用组件。
 */
export default function StatChips({
  items,
  loading = false,
}: {
  items: StatChipItem[];
  loading?: boolean;
}) {
  if (!Array.isArray(items) || items.length === 0) return null;
  return (
    <div
      style={{
        display: "flex",
        flexWrap: "wrap",
        gap: 16,
        marginBottom: 16,
        width: "100%",
      }}
    >
      {items.map((item) => (
        <div
          key={item.key}
          style={{
            flex: "1 1 160px",
            minWidth: 150,
          }}
        >
          <Card size="small" variant="outlined" style={{ height: "100%" }} loading={item.loading || loading}>
            <Statistic
              title={item.title}
              value={item.value ?? 0}
              prefix={item.icon}
              suffix={item.suffix}
              valueStyle={{ color: item.color, fontSize: 22, fontWeight: 600 }}
            />
          </Card>
        </div>
      ))}
    </div>
  );
}
