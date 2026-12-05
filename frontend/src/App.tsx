import { Suspense, lazy, useEffect, useMemo, useState } from "react";
import { Link, Navigate, Route, Routes, useLocation } from "react-router-dom";
import {
  Avatar,
  Breadcrumb,
  Button,
  Drawer,
  Dropdown,
  Grid,
  Layout,
  Menu,
  Result,
  Skeleton,
  Tag,
  Tooltip,
} from "antd";
import type { MenuProps } from "antd";
import {
  ApartmentOutlined,
  BugOutlined,
  ClockCircleOutlined,
  CloudDownloadOutlined,
  DatabaseOutlined,
  DeploymentUnitOutlined,
  FileProtectOutlined,
  FileTextOutlined,
  HistoryOutlined,
  HomeOutlined,
  InfoCircleOutlined,
  KeyOutlined,
  LogoutOutlined,
  MenuFoldOutlined,
  MenuOutlined,
  MenuUnfoldOutlined,
  MoonOutlined,
  ProjectOutlined,
  RadarChartOutlined,
  RobotOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  SettingOutlined,
  SunOutlined,
  ThunderboltOutlined,
  UserOutlined,
} from "@ant-design/icons";
import { useAuth } from "./auth/AuthProvider";
import { useThemeMode } from "./theme/ThemeProvider";
import ChangePasswordModal from "./components/ChangePasswordModal";
import CommandPalette from "./components/CommandPalette";
import ErrorBoundary from "./components/ErrorBoundary";
import LangSwitch from "./components/LangSwitch";
import { $t } from "./i18n";

const { Header, Sider, Content } = Layout;

const HomePage = lazy(() => import("./pages/HomePage"));
const ProjectPage = lazy(() => import("./pages/ProjectPage"));
const AssetListPage = lazy(() => import("./pages/AssetListPage"));
const AssetDetailPage = lazy(() => import("./pages/AssetDetailPage"));
const AssetNotesPage = lazy(() => import("./pages/AssetNotesPage"));
const AssetChangesPage = lazy(() => import("./pages/AssetChangesPage"));
const PlatformSettingsPage = lazy(() => import("./pages/PlatformSettingsPage"));
const AboutPage = lazy(() => import("./pages/AboutPage"));
const NodeListPage = lazy(() => import("./pages/NodeListPage"));
const ScanTaskPage = lazy(() => import("./pages/ScanTaskPage"));
const PassiveMappingPage = lazy(() => import("./pages/PassiveMappingPage"));
const ProjectDetailPage = lazy(() => import("./pages/ProjectDetailPage"));
const TaskDetailPage = lazy(() => import("./pages/TaskDetailPage"));
const SchedulesPage = lazy(() => import("./pages/SchedulesPage"));
const MonitoringPage = lazy(() => import("./pages/MonitoringPage"));
const VulnCenterPage = lazy(() => import("./pages/VulnCenterPage"));
const AssistantPage = lazy(() => import("./pages/AssistantPage"));
const IntelPage = lazy(() => import("./pages/IntelPage"));
const RulesPage = lazy(() => import("./pages/RulesPage"));

const SIDER_STORAGE_KEY = "nextassets.sider.collapsed";

function getInitialCollapsed(): boolean {
  try {
    return localStorage.getItem(SIDER_STORAGE_KEY) === "1";
  } catch {
    return false;
  }
}

interface NavGroup {
  key: string;
  label: string;
  items: { key: string; icon: React.ReactNode; label: string }[];
}

function App() {
  const screens = Grid.useBreakpoint();
  const location = useLocation();
  const isDesktop = Boolean(screens.lg);

  const [collapsed, setCollapsed] = useState(getInitialCollapsed);
  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const [cmdOpen, setCmdOpen] = useState(false);
  const [pwOpen, setPwOpen] = useState(false);

  const { session, logout, refresh } = useAuth();
  const { isDark, toggleTheme } = useThemeMode();
  const forcePw = session.must_change_password;

  const toggleCollapsed = () => {
    setCollapsed((prev) => {
      const next = !prev;
      try {
        localStorage.setItem(SIDER_STORAGE_KEY, next ? "1" : "0");
      } catch {
        // ignore
      }
      return next;
    });
  };

  useEffect(() => {
    const onKeyDown = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setCmdOpen((v) => !v);
      }
    };
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, []);

  const navGroups = useMemo<NavGroup[]>(
    () => [
      {
        key: "grp-workspace",
        label: $t("概览"),
        items: [
          { key: "/", icon: <HomeOutlined />, label: $t("态势总览") },
          { key: "/assistant", icon: <RobotOutlined />, label: $t("AI 助手") },
        ],
      },
      {
        key: "grp-surface",
        label: $t("资产与风险"),
        items: [
          { key: "/projects", icon: <ProjectOutlined />, label: $t("项目管理") },
          { key: "/assets", icon: <DatabaseOutlined />, label: $t("资产管理") },
          { key: "/vulns", icon: <BugOutlined />, label: $t("漏洞中心") },
          { key: "/monitoring", icon: <SafetyCertificateOutlined />, label: $t("暴露监测") },
          { key: "/changes", icon: <HistoryOutlined />, label: $t("资产变更") },
          { key: "/notes", icon: <FileTextOutlined />, label: $t("资产备注") },
        ],
      },
      {
        key: "grp-ops",
        label: $t("扫描与测绘"),
        items: [
          { key: "/scan-tasks", icon: <ThunderboltOutlined />, label: $t("任务中心") },
          { key: "/passive", icon: <CloudDownloadOutlined />, label: $t("被动测绘") },
          { key: "/intel", icon: <ApartmentOutlined />, label: $t("企业情报") },
          { key: "/schedules", icon: <ClockCircleOutlined />, label: $t("扫描策略") },
          { key: "/rules", icon: <FileProtectOutlined />, label: $t("检测规则") },
          { key: "/nodes", icon: <DeploymentUnitOutlined />, label: $t("分布式节点") },
        ],
      },
      {
        key: "grp-platform",
        label: $t("平台"),
        items: [
          { key: "/settings", icon: <SettingOutlined />, label: $t("系统设置") },
          { key: "/about", icon: <InfoCircleOutlined />, label: $t("关于") },
        ],
      },
    ],
    []
  );

  const selectedKey = useMemo(() => {
    const p = location.pathname;
    if (p.startsWith("/projects")) return "/projects";
    if (p.startsWith("/assets")) return "/assets";
    if (p.startsWith("/notes")) return "/notes";
    if (p.startsWith("/changes")) return "/changes";
    if (p.startsWith("/monitoring")) return "/monitoring";
    if (p.startsWith("/schedules")) return "/schedules";
    if (p.startsWith("/nodes")) return "/nodes";
    if (p.startsWith("/vulns")) return "/vulns";
    if (p.startsWith("/intel")) return "/intel";
    if (p.startsWith("/rules")) return "/rules";
    if (p.startsWith("/scan-tasks") || p.startsWith("/tasks")) return "/scan-tasks";
    if (p.startsWith("/passive")) return "/passive";
    if (p.startsWith("/about")) return "/about";
    if (p.startsWith("/assistant")) return "/assistant";
    if (p.startsWith("/settings") || p.startsWith("/agent")) return "/settings";
    return "/";
  }, [location.pathname]);

  const siderMenuItems: MenuProps["items"] = useMemo(
    () =>
      navGroups.map((g) => ({
        type: "group" as const,
        key: g.key,
        label: collapsed && isDesktop ? null : g.label,
        children: g.items.map((item) => ({
          key: item.key,
          icon: item.icon,
          label: <Link to={item.key}>{item.label}</Link>,
        })),
      })),
    [navGroups, collapsed, isDesktop]
  );

  const activeMeta = useMemo(() => {
    for (const g of navGroups) {
      const hit = g.items.find((i) => i.key === selectedKey);
      if (hit) return { group: g.label, title: hit.label };
    }
    return { group: $t("概览"), title: "NextAssets" };
  }, [navGroups, selectedKey]);

  const breadcrumbItems = useMemo(() => {
    const items: { title: React.ReactNode }[] = [
      { title: <span className="na-crumb-group">{activeMeta.group}</span> },
      { title: <Link to={selectedKey} className="na-crumb-page">{activeMeta.title}</Link> },
    ];
    const p = location.pathname;
    if (/^\/projects\/\d+/.test(p)) {
      items.push({ title: <span>{$t("项目详情")}</span> });
    } else if (/^\/tasks\/\d+/.test(p)) {
      items.push({ title: <span>{$t("任务详情")}</span> });
    } else if (/^\/assets\/\d+/.test(p)) {
      items.push({ title: <span>{$t("资产详情")}</span> });
    }
    return items;
  }, [activeMeta, selectedKey, location.pathname]);

  useEffect(() => {
    setMobileNavOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    document.title = selectedKey === "/" ? "NextAssets" : `${activeMeta.title} — NextAssets`;
  }, [selectedKey, activeMeta.title]);

  const roleLabel =
    session.role === "readonly"
      ? $t("只读")
      : session.role === "project"
        ? $t("项目成员")
        : $t("管理员");

  const userMenu: MenuProps["items"] = [
    {
      key: "info",
      disabled: true,
      label: (
        <div className="na-user-menu-head">
          <div className="na-user-menu-name">{session.display_name || session.username}</div>
          <Tag color={session.role === "admin" ? "blue" : "default"} style={{ marginInlineEnd: 0 }}>
            {roleLabel}
          </Tag>
        </div>
      ),
    },
    { type: "divider" },
    { key: "pw", icon: <KeyOutlined />, label: $t("修改密码"), onClick: () => setPwOpen(true) },
    { key: "settings", icon: <SettingOutlined />, label: <Link to="/settings">{$t("系统设置")}</Link> },
    { type: "divider" },
    { key: "logout", icon: <LogoutOutlined />, label: $t("退出登录"), danger: true, onClick: () => void logout() },
  ];

  // Full-viewport workspaces (AI assistant & resizable asset detail) keep exact viewport height
  const isViewportPage =
    location.pathname.startsWith("/assistant") || /^\/assets\/\d+/.test(location.pathname);

  const renderBrand = (isCollapsed: boolean) => (
    <Link to="/" className={`na-sider-brand${isCollapsed ? " is-collapsed" : ""}`}>
      <div className="na-brand-mark" style={{ background: "linear-gradient(135deg, #2563eb 0%, #3b82f6 100%)", color: "#ffffff", fontSize: 18 }}>
        <RadarChartOutlined />
      </div>
      {!isCollapsed && (
        <div className="na-brand-text">
          <span className="na-brand-name">NextAssets</span>
          <span className="na-brand-sub">ASM Console</span>
        </div>
      )}
    </Link>
  );

  return (
    <>
      <Layout className="na-shell">
        {isDesktop && (
          <Sider
            width={236}
            collapsedWidth={68}
            collapsed={collapsed}
            trigger={null}
            className="na-sider"
          >
            {renderBrand(collapsed)}
            <div className="na-sider-scroll">
              <Menu
                mode="inline"
                selectedKeys={[selectedKey]}
                items={siderMenuItems}
                className="na-sider-menu"
                inlineCollapsed={collapsed}
              />
            </div>
            <div className="na-sider-footer">
              <Tooltip title={collapsed ? $t("展开侧边栏") : $t("收起侧边栏")} placement="right">
                <Button
                  type="text"
                  block
                  className="na-sider-collapse-btn"
                  icon={collapsed ? <MenuUnfoldOutlined /> : <MenuFoldOutlined />}
                  onClick={toggleCollapsed}
                >
                  {!collapsed && <span>{$t("收起菜单")}</span>}
                </Button>
              </Tooltip>
            </div>
          </Sider>
        )}

        <Layout className="na-main-shell">
          <Header className="na-topbar">
            <div className="na-topbar-left">
              {!isDesktop && (
                <Button
                  type="text"
                  icon={<MenuOutlined />}
                  onClick={() => setMobileNavOpen(true)}
                  aria-label={$t("导航")}
                />
              )}
              <Breadcrumb items={breadcrumbItems} className="na-breadcrumb" />
            </div>

            <div className="na-topbar-right">
              <button
                type="button"
                className="na-cmd-trigger"
                onClick={() => setCmdOpen(true)}
                aria-label={$t("快速跳转")}
              >
                <SearchOutlined />
                {screens.sm && <span className="na-cmd-trigger-text">{$t("搜索页面或资产 DSL…")}</span>}
                {screens.md && <kbd className="na-kbd">Ctrl K</kbd>}
              </button>

              <Tooltip title={isDark ? $t("切换到浅色模式") : $t("切换到深色模式")}>
                <Button
                  type="text"
                  shape="circle"
                  className="na-icon-btn"
                  icon={isDark ? <SunOutlined /> : <MoonOutlined />}
                  onClick={toggleTheme}
                />
              </Tooltip>

              <LangSwitch compact={!screens.md} />

              <Dropdown menu={{ items: userMenu }} placement="bottomRight" trigger={["click"]}>
                <Button type="text" className="na-user-pill">
                  <Avatar size={26} icon={<UserOutlined />} className="na-user-avatar">
                    {(session.username || "U").slice(0, 1).toUpperCase()}
                  </Avatar>
                  {screens.md && (
                    <span className="na-user-name">{session.display_name || session.username}</span>
                  )}
                </Button>
              </Dropdown>
            </div>
          </Header>

          <Content className={`na-content${isViewportPage ? " is-viewport" : ""}`}>
            <div className={`na-page-container${isViewportPage ? " is-viewport" : ""}`}>
              <ErrorBoundary>
                <Suspense
                  fallback={
                    <div className="na-suspense-fallback">
                      <Skeleton active paragraph={{ rows: 10 }} />
                    </div>
                  }
                >
                  <Routes>
                    <Route path="/" element={<HomePage />} />
                    <Route path="/projects" element={<ProjectPage />} />
                    <Route path="/projects/:projectId" element={<ProjectDetailPage />} />
                    <Route
                      path="/projects/:projectId/tasks/:taskId/assets"
                      element={<AssetListPage />}
                    />
                    <Route path="/tasks/:taskId" element={<TaskDetailPage />} />
                    <Route path="/assets" element={<AssetListPage />} />
                    <Route path="/assets/:id" element={<AssetDetailPage />} />
                    <Route path="/vulns" element={<VulnCenterPage />} />
                    <Route path="/notes" element={<AssetNotesPage />} />
                    <Route path="/changes" element={<AssetChangesPage />} />
                    <Route path="/monitoring" element={<MonitoringPage />} />
                    <Route path="/schedules" element={<SchedulesPage />} />
                    <Route path="/nodes" element={<NodeListPage />} />
                    <Route path="/scan-tasks" element={<ScanTaskPage />} />
                    <Route path="/passive" element={<PassiveMappingPage />} />
                    <Route path="/intel" element={<IntelPage />} />
                    <Route path="/rules" element={<RulesPage />} />
                    <Route path="/settings" element={<PlatformSettingsPage />} />
                    <Route path="/assistant" element={<AssistantPage />} />
                    <Route path="/about" element={<AboutPage />} />
                    <Route path="/agent" element={<Navigate to="/settings?tab=ai" replace />} />
                    <Route
                      path="*"
                      element={
                        <div className="na-not-found">
                          <Result
                            status="404"
                            title={$t("页面不存在")}
                            subTitle={$t("您访问的页面不存在或已被移动。")}
                            extra={
                              <Link to="/">
                                <Button type="primary">{$t("返回首页")}</Button>
                              </Link>
                            }
                          />
                        </div>
                      }
                    />
                  </Routes>
                </Suspense>
              </ErrorBoundary>
            </div>
          </Content>
        </Layout>
      </Layout>

      <Drawer
        title={renderBrand(false)}
        placement="left"
        size="default"
        open={mobileNavOpen}
        onClose={() => setMobileNavOpen(false)}
        styles={{ body: { padding: "8px 0" }, header: { padding: "10px 16px" }, wrapper: { width: 268 } }}
      >
        <Menu
          mode="inline"
          selectedKeys={[selectedKey]}
          items={navGroups.map((g) => ({
            type: "group" as const,
            key: g.key,
            label: g.label,
            children: g.items.map((item) => ({
              key: item.key,
              icon: item.icon,
              label: <Link to={item.key}>{item.label}</Link>,
            })),
          }))}
          className="na-sider-menu"
        />
      </Drawer>

      <CommandPalette open={cmdOpen} onClose={() => setCmdOpen(false)} />

      <ChangePasswordModal
        open={pwOpen || forcePw}
        forced={forcePw}
        onClose={() => setPwOpen(false)}
        onChanged={() => {
          setPwOpen(false);
          void refresh();
        }}
      />
    </>
  );
}

export default App;
