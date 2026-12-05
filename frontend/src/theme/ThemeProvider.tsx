import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { ConfigProvider, theme as antdTheme } from "antd";
import zhCN from "antd/locale/zh_CN";
import enUS from "antd/locale/en_US";
import { lang } from "../i18n";

export type ThemeMode = "light" | "dark";

const STORAGE_KEY = "nextassets.theme";

function detectInitialTheme(): ThemeMode {
  try {
    const saved = localStorage.getItem(STORAGE_KEY);
    if (saved === "light" || saved === "dark") return saved;
  } catch {
    // ignore storage errors
  }
  return "light";
}

interface ThemeContextValue {
  mode: ThemeMode;
  isDark: boolean;
  toggleTheme: () => void;
  setMode: (mode: ThemeMode) => void;
}

const ThemeContext = createContext<ThemeContextValue>({
  mode: "light",
  isDark: false,
  toggleTheme: () => undefined,
  setMode: () => undefined,
});

export function useThemeMode() {
  return useContext(ThemeContext);
}

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [mode, setModeState] = useState<ThemeMode>(detectInitialTheme);
  const isDark = mode === "dark";

  const setMode = useCallback((next: ThemeMode) => {
    setModeState(next);
    try {
      localStorage.setItem(STORAGE_KEY, next);
    } catch {
      // ignore
    }
  }, []);

  const toggleTheme = useCallback(() => {
    setMode(isDark ? "light" : "dark");
  }, [isDark, setMode]);

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", mode);
    const meta = document.querySelector('meta[name="theme-color"]');
    if (meta) meta.setAttribute("content", isDark ? "#0b1120" : "#ffffff");
  }, [mode, isDark]);

  const value = useMemo(
    () => ({ mode, isDark, toggleTheme, setMode }),
    [mode, isDark, toggleTheme, setMode]
  );

  const antdConfig = useMemo(
    () => ({
      algorithm: isDark ? antdTheme.darkAlgorithm : antdTheme.defaultAlgorithm,
      token: isDark
        ? {
            colorPrimary: "#3b82f6",
            colorInfo: "#3b82f6",
            colorSuccess: "#22c55e",
            colorWarning: "#f59e0b",
            colorError: "#ef4444",
            colorTextBase: "#e2e8f0",
            colorBgBase: "#0b1120",
            colorBgContainer: "#111827",
            colorBgElevated: "#162033",
            colorBgLayout: "#0b1120",
            colorBorder: "#1f2937",
            colorBorderSecondary: "#1e293b",
            borderRadius: 8,
            borderRadiusLG: 12,
            borderRadiusSM: 6,
            controlHeight: 34,
            fontFamily:
              'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Noto Sans SC", sans-serif',
            fontSize: 13.5,
          }
        : {
            colorPrimary: "#2563eb",
            colorInfo: "#2563eb",
            colorSuccess: "#16a34a",
            colorWarning: "#d97706",
            colorError: "#dc2626",
            colorTextBase: "#0f172a",
            colorBgBase: "#ffffff",
            colorBgContainer: "#ffffff",
            colorBgElevated: "#ffffff",
            colorBgLayout: "#f6f8fb",
            colorBorder: "#e2e8f0",
            colorBorderSecondary: "#eef2f6",
            borderRadius: 8,
            borderRadiusLG: 12,
            borderRadiusSM: 6,
            controlHeight: 34,
            fontFamily:
              'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Noto Sans SC", sans-serif',
            fontSize: 13.5,
          },
      components: {
        Layout: {
          headerBg: isDark ? "rgba(15, 23, 42, 0.82)" : "rgba(255, 255, 255, 0.85)",
          headerHeight: 56,
          bodyBg: isDark ? "#0b1120" : "#f6f8fb",
          siderBg: isDark ? "#0f172a" : "#ffffff",
        },
        Menu: {
          itemBorderRadius: 8,
          itemHeight: 38,
          itemMarginInline: 8,
          itemSelectedBg: isDark ? "rgba(59, 130, 246, 0.16)" : "#eff6ff",
          itemSelectedColor: isDark ? "#60a5fa" : "#2563eb",
          itemHoverBg: isDark ? "rgba(148, 163, 184, 0.08)" : "#f1f5f9",
          subMenuItemBg: "transparent",
          groupTitleFontSize: 11,
        },
        Card: {
          borderRadiusLG: 12,
          headerHeight: 48,
          paddingLG: 18,
        },
        Button: {
          borderRadius: 8,
          controlHeight: 34,
          controlHeightSM: 28,
          paddingInline: 14,
          fontWeight: 500,
        },
        Table: {
          headerBg: isDark ? "#0f172a" : "#f8fafc",
          headerSplitColor: isDark ? "#1e293b" : "#eef2f6",
          borderColor: isDark ? "#1e293b" : "#eef2f6",
          cellPaddingBlock: 10,
          cellPaddingInline: 14,
          cellPaddingBlockSM: 8,
          cellPaddingInlineSM: 10,
          rowHoverBg: isDark ? "rgba(59, 130, 246, 0.06)" : "#f8fafc",
          headerBorderRadius: 8,
        },
        Tabs: {
          horizontalItemPadding: "10px 14px",
          titleFontSize: 13.5,
        },
        Modal: {
          borderRadiusLG: 14,
        },
        Drawer: {
          colorBgElevated: isDark ? "#111827" : "#ffffff",
        },
        Tag: {
          borderRadiusSM: 6,
        },
        Input: {
          borderRadius: 8,
          controlHeight: 34,
        },
        Select: {
          borderRadius: 8,
          controlHeight: 34,
        },
        Statistic: {
          contentFontSize: 24,
        },
        Alert: {
          borderRadiusLG: 10,
        },
      },
    }),
    [isDark]
  );

  return (
    <ThemeContext.Provider value={value}>
      <ConfigProvider locale={lang === "zh" ? zhCN : enUS} theme={antdConfig}>
        {children}
      </ConfigProvider>
    </ThemeContext.Provider>
  );
}
