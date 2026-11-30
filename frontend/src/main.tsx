import React from "react";
import ReactDOM from "react-dom/client";
import { BrowserRouter } from "react-router-dom";
import { QueryClientProvider } from "@tanstack/react-query";
import { ConfigProvider } from "antd";
import zhCN from "antd/locale/zh_CN";
import enUS from "antd/locale/en_US";
import dayjs from "dayjs";
import "dayjs/locale/zh-cn";
import { lang } from "./i18n";
import App from "./App";
import { AuthProvider } from "./auth/AuthProvider";
import "./styles.css";
import { queryClient } from "./lib/queryClient";

dayjs.locale(lang === "zh" ? "zh-cn" : "en");

ReactDOM.createRoot(document.getElementById("root") as HTMLElement).render(
  <React.StrictMode>
    <QueryClientProvider client={queryClient}>
      <ConfigProvider
        locale={lang === "zh" ? zhCN : enUS}
        theme={{
          token: {
            colorPrimary: "#1d4ed8",
            colorInfo: "#1d4ed8",
            colorSuccess: "#15803d",
            colorWarning: "#b45309",
            colorError: "#b91c1c",
            colorTextBase: "#0f172a",
            colorBgLayout: "#f4f6f9",
            colorBorder: "#e5e7eb",
            colorBorderSecondary: "#eef0f3",
            borderRadius: 6,
            borderRadiusLG: 6,
            borderRadiusSM: 4,
            controlHeight: 32,
            fontFamily:
              'Inter, -apple-system, BlinkMacSystemFont, "Segoe UI", "PingFang SC", "Noto Sans SC", sans-serif',
            fontSize: 13,
            wireframe: false,
          },
          components: {
            Layout: { headerBg: "#ffffff", headerHeight: 52, bodyBg: "#f4f6f9" },
            Menu: { itemBorderRadius: 4, horizontalItemSelectedColor: "#1d4ed8", horizontalItemHoverColor: "#1d4ed8" },
            Card: { borderRadiusLG: 6, headerHeight: 44, paddingLG: 16 },
            Button: { borderRadius: 6, controlHeight: 32, controlHeightSM: 28, paddingInline: 12 },
            Table: { headerBg: "#f8fafc", headerSplitColor: "#eef0f3", borderColor: "#eef0f3", cellPaddingBlock: 8, cellPaddingInline: 12, cellPaddingBlockSM: 6, cellPaddingInlineSM: 10, rowHoverBg: "#f8fafc" },
            Tabs: { horizontalItemPadding: "10px 14px", titleFontSize: 13 },
            Modal: { borderRadiusLG: 8 },
            Tag: { borderRadiusSM: 4, defaultBg: "#f8fafc" },
            Input: { borderRadius: 6, controlHeight: 32 },
            Select: { borderRadius: 6, controlHeight: 32 },
            Statistic: { contentFontSize: 22 },
            Alert: { borderRadiusLG: 6 },
          },
        }}
      >
        <BrowserRouter>
          <AuthProvider>
            <App />
          </AuthProvider>
        </BrowserRouter>
      </ConfigProvider>
    </QueryClientProvider>
  </React.StrictMode>
);

