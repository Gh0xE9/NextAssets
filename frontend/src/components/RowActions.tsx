import type { ReactNode } from "react";
import { Button, Dropdown } from "antd";
import { MoreOutlined } from "@ant-design/icons";
import { $t } from "../i18n";

export interface RowAction {
  key: string;
  label: ReactNode;
  icon?: ReactNode;
  danger?: boolean;
  disabled?: boolean;
  onClick: () => void;
}

/**
 * Table row actions: shows up to `inline` actions as link buttons and folds the
 * rest into a "More" dropdown so action columns keep a fixed, narrow width.
 */
export default function RowActions({ actions, inline = 2 }: { actions: RowAction[]; inline?: number }) {
  const visible = actions.filter(Boolean);
  const fold = visible.length > inline;
  const shown = fold ? visible.slice(0, inline - 1) : visible;
  const rest = fold ? visible.slice(inline - 1) : [];
  return (
    <span className="table-actions">
      {shown.map((a) => (
        <Button key={a.key} type="link" size="small" danger={a.danger} disabled={a.disabled} icon={a.icon} onClick={a.onClick}>
          {a.label}
        </Button>
      ))}
      {rest.length > 0 && (
        <Dropdown
          trigger={["click"]}
          menu={{
            items: rest.map((a) => ({ key: a.key, label: a.label, icon: a.icon, danger: a.danger, disabled: a.disabled })),
            onClick: ({ key, domEvent }) => {
              domEvent.stopPropagation();
              rest.find((a) => a.key === key)?.onClick();
            },
          }}
        >
          <Button type="link" size="small" onClick={(e) => e.stopPropagation()}>
            {$t("更多")}
            <MoreOutlined />
          </Button>
        </Dropdown>
      )}
    </span>
  );
}
