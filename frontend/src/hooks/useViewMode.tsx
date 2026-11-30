import { useCallback, useState } from "react";
import { Segmented } from "antd";
import { AppstoreOutlined, BarsOutlined } from "@ant-design/icons";

import { $t } from "../i18n";
export type ViewMode = "card" | "list";

const STORAGE_PREFIX = "view:";

function readStoredMode(key: string, fallback: ViewMode): ViewMode {
  try {
    const raw = window.localStorage.getItem(STORAGE_PREFIX + key);
    return raw === "card" || raw === "list" ? raw : fallback;
  } catch {
    return fallback;
  }
}

export function useViewMode(key: string, fallback: ViewMode = "card") {
  const [mode, setMode] = useState<ViewMode>(() => readStoredMode(key, fallback));

  const changeMode = useCallback(
    (value: ViewMode) => {
      setMode(value);
      try {
        window.localStorage.setItem(STORAGE_PREFIX + key, value);
      } catch {
        
      }
    },
    [key]
  );

  return [mode, changeMode] as const;
}

export function ViewModeSegmented({
  value,
  onChange,
}: {
  value: ViewMode;
  onChange: (value: ViewMode) => void;
}) {
  return (
    <Segmented
      value={value}
      onChange={(v) => onChange(v as ViewMode)}
      options={[
        { value: "card" as ViewMode, icon: <AppstoreOutlined />, label: $t("块状") },
        { value: "list" as ViewMode, icon: <BarsOutlined />, label: $t("列表") },
      ]}
    />
  );
}
