import React from "react";
import { Card, Skeleton } from "antd";

export interface StatChipItem {
  key: string;
  title: string;
  value?: number | string;
  icon?: React.ReactNode;
  color?: string;
  suffix?: React.ReactNode;
  loading?: boolean;
  onClick?: () => void;
}

export default function StatChips({
  items,
  loading = false,
}: {
  items: StatChipItem[];
  loading?: boolean;
}) {
  if (!Array.isArray(items) || items.length === 0) return null;
  return (
    <div className="stat-chips">
      {items.map((item) => (
        <div
          key={item.key}
          className={`na-stat-chip-wrap${item.onClick ? " is-clickable" : ""}`}
          onClick={item.onClick}
        >
          <Card size="small" variant="outlined" className="na-stat-chip-card">
            {item.loading || loading ? (
              <Skeleton active title={{ width: "50%" }} paragraph={{ rows: 1, width: "70%" }} />
            ) : (
              <div className="na-stat-chip-inner">
                <div className="na-stat-chip-head">
                  <span className="na-stat-chip-label">{item.title}</span>
                  {item.icon && <span className="na-stat-chip-icon">{item.icon}</span>}
                </div>
                <div className="na-stat-chip-val-row">
                  <span
                    className="na-stat-chip-value"
                    style={item.color ? { color: item.color } : undefined}
                  >
                    {item.value ?? 0}
                  </span>
                  {item.suffix && <span className="na-stat-chip-suffix">{item.suffix}</span>}
                </div>
              </div>
            )}
          </Card>
        </div>
      ))}
    </div>
  );
}
