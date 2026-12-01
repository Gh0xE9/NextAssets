import { Suspense, lazy, useEffect, useMemo, useState } from "react";
import { Link, Navigate, Route, Routes, useLocation } from "react-router-dom";
import {
  Avatar,
  Button,
  Drawer,
  Dropdown,
  Grid,
  Layout,
  Menu,
  Result,
  Skeleton,
} from "antd";
import type { MenuProps } from "antd";
import { useAuth } from "./auth/AuthProvider";
import ChangePasswordModal from "./components/ChangePasswordModal";
import LangSwitch from "./components/LangSwitch";
import {
  MenuOutlined,
  HomeOutlined,
  ProjectOutlined,
  DatabaseOutlined,
  FileTextOutlined,
  HistoryOutlined,
  SettingOutlined,
  InfoCircleOutlined,
  DeploymentUnitOutlined,
  ThunderboltOutlined,
  CloudDownloadOutlined,
  ClockCircleOutlined,
  SafetyCertificateOutlined,
  BugOutlined,
  UserOutlined,
  LogoutOutlined,
  KeyOutlined,
  RobotOutlined,
  ApartmentOutlined,
  FileProtectOutlined,
} from "@ant-design/icons";
import { $t } from "./i18n";
import "./styles.css";
const { Header, Content } = Layout;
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

function App() {
  const screens = Grid.useBreakpoint();
  const location = useLocation();

  const [mobileNavOpen, setMobileNavOpen] = useState(false);
  const { session, logout, refresh } = useAuth();
  const [pwOpen, setPwOpen] = useState(false);
  const forcePw = session.must_change_password;

  const userMenu: MenuProps["items"] = [
    { key: "pw", icon: <KeyOutlined />, label: $t("修改密码"), onClick: () => setPwOpen(true) },
    { type: "divider" },
    { key: "logout", icon: <LogoutOutlined />, label: $t("退出登录"), danger: true, onClick: () => void logout() },
  ];

  const selectedKey =
    location.pathname.startsWith("/projects")
      ? "/projects"
      : location.pathname.startsWith("/assets")
      ? "/assets"
      : location.pathname.startsWith("/notes")
      ? "/notes"
      : location.pathname.startsWith("/changes")
      ? "/changes"
      : location.pathname.startsWith("/monitoring")
      ? "/monitoring"
      : location.pathname.startsWith("/schedules")
      ? "/schedules"
      : location.pathname.startsWith("/nodes")
      ? "/nodes"
      : location.pathname.startsWith("/vulns")
      ? "/vulns"
      : location.pathname.startsWith("/intel")
      ? "/intel"
      : location.pathname.startsWith("/rules")
      ? "/rules"
      : location.pathname.startsWith("/scan-tasks") || location.pathname.startsWith("/tasks")
      ? "/scan-tasks"
      : location.pathname.startsWith("/passive")
      ? "/passive"
      : location.pathname.startsWith("/about")
      ? "/about"
      : location.pathname.startsWith("/assistant")
      ? "/assistant"
      : location.pathname.startsWith("/settings") ||
        location.pathname.startsWith("/agent")
      ? "/settings"
      : "/";

  const standaloneItems = useMemo(
    () => [
      { key: "/", icon: <HomeOutlined />, text: $t("首页") },
      { key: "/assistant", icon: <RobotOutlined />, text: $t("AI 助手") },
      { key: "/scan-tasks", icon: <ThunderboltOutlined />, text: $t("任务中心") },
      { key: "/vulns", icon: <BugOutlined />, text: $t("漏洞中心") },
      { key: "/schedules", icon: <ClockCircleOutlined />, text: $t("扫描策略") },
      { key: "/rules", icon: <FileProtectOutlined />, text: $t("检测规则") },
      { key: "/passive", icon: <CloudDownloadOutlined />, text: $t("被动测绘") },
      { key: "/nodes", icon: <DeploymentUnitOutlined />, text: $t("分布式节点") },
      { key: "/projects", icon: <ProjectOutlined />, text: $t("项目管理") },
      { key: "/settings", icon: <SettingOutlined />, text: $t("系统设置") },
      { key: "/about", icon: <InfoCircleOutlined />, text: $t("关于") },
    ],
    []
  );

  const groupedItems = useMemo(
    () => [
      {
        key: "grp-assets",
        icon: <DatabaseOutlined />,
        label: $t("资产中心"),
        children: [
          { key: "/assets", icon: <DatabaseOutlined />, text: $t("资产管理") },
          { key: "/vulns", icon: <BugOutlined />, text: $t("漏洞中心") },
          { key: "/notes", icon: <FileTextOutlined />, text: $t("资产备注") },
          { key: "/changes", icon: <HistoryOutlined />, text: $t("资产变更") },
          { key: "/monitoring", icon: <SafetyCertificateOutlined />, text: $t("暴露监测") },
          { key: "/intel", icon: <ApartmentOutlined />, text: $t("企业情报") },
        ],
      },
    ],
    []
  );

  const topNavItems: MenuProps["items"] = useMemo(
    () => [
      ...standaloneItems.slice(0, 1).map((item) => ({
        key: item.key,
        icon: item.icon,
        label: <Link to={item.key}>{item.text}</Link>,
      })),
      ...groupedItems.map((group) => ({
        key: group.key,
        icon: group.icon,
        label: group.label,
        children: group.children.map((item) => ({
          key: item.key,
          icon: item.icon,
          label: <Link to={item.key}>{item.text}</Link>,
        })),
      })),
      ...standaloneItems.slice(1).map((item) => ({
        key: item.key,
        icon: item.icon,
        label: <Link to={item.key}>{item.text}</Link>,
      })),
    ],
    [standaloneItems, groupedItems]
  );

  const flatNavItems = useMemo(
    () => [
      ...standaloneItems,
      ...groupedItems.flatMap((group) => group.children),
    ],
    [standaloneItems, groupedItems]
  );

  useEffect(() => {
    setMobileNavOpen(false);
  }, [location.pathname]);

  useEffect(() => {
    const titles: Record<string, string> = {
      "/": $t("首页"),
      "/scan-tasks": $t("任务中心"),
      "/vulns": $t("漏洞中心"),
      "/passive": $t("被动测绘"),
      "/nodes": $t("分布式节点"),
      "/projects": $t("项目管理"),
      "/settings": $t("系统设置"),
      "/about": $t("关于"),
      "/assets": $t("资产管理"),
      "/notes": $t("资产备注"),
      "/changes": $t("资产变更"),
      "/monitoring": $t("暴露监测"),
      "/schedules": $t("扫描策略"),
      "/intel": $t("企业情报"),
      "/rules": $t("检测规则"),
    };
    const base = titles[selectedKey] ?? "NextAssets";
    document.title = selectedKey === "/" ? "NextAssets" : `${base} — NextAssets`;
  }, [selectedKey, location.pathname]);

  return (
    <>
      <Layout className="app-layout">
        <Header className="app-header">
          <div className="header-inner">
            {}
            <div className="logo-section">
              <div className="logo-wrapper logo-chip">
                <img
                  src="/img/logo.png"
                  alt="NextAssets"
                  className="logo-img"
                />
              </div>
            </div>

            {}
            {screens.md ? (
              <Menu
                mode="horizontal"
                items={topNavItems}
                selectedKeys={[selectedKey]}
                style={{ flex: 1, minWidth: 0, borderBottom: "none", background: "transparent" }}
              />
            ) : (
              <Button
                type="text"
                icon={<MenuOutlined />}
                className="mobile-menu-btn"
                onClick={() => setMobileNavOpen(true)}
              />
            )}
            <div className="header-user">
              <LangSwitch compact={!screens.md} />
              <Dropdown menu={{ items: userMenu }} placement="bottomRight" trigger={["click"]}>
                <Button type="text" className="header-user-btn">
                  <Avatar size={26} icon={<UserOutlined />} style={{ background: "#1d4ed8" }} />
                  {screens.md && <span>{session.username}</span>}
                </Button>
              </Dropdown>
            </div>
          </div>

          {}
          <Drawer
            title={$t("导航")}
            placement="right"
            width="min(320px, 85vw)"
            open={mobileNavOpen}
            onClose={() => setMobileNavOpen(false)}
          >
            <div className="mobile-nav">
              {flatNavItems.map((item) => (
                <Link
                  key={item.key}
                  to={item.key}
                  className={`mobile-nav-item ${
                    selectedKey === item.key ? "active" : ""
                  }`}
                >
                  {item.icon}
                  <span>{item.text}</span>
                </Link>
              ))}
            </div>
          </Drawer>
        </Header>

        <Content className="app-content">
          <div className="page-wrapper">
            <Suspense
              fallback={
                <div className="page-fill" style={{ padding: 8 }}>
                  <Skeleton active paragraph={{ rows: 8 }} />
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
                <Route
                  path="/agent"
                  element={<Navigate to="/settings" replace />}
                />
                <Route
                  path="*"
                  element={
                    <div className="page-fill page-center">
                      <Result
                        status="404"
                        title={$t("页面不存在")}
                        subTitle={$t("您访问的页面不存在或已被移动。")}
                        extra={<Link to="/"><Button type="primary">{$t("返回首页")}</Button></Link>}
                      />
                    </div>
                  }
                />
              </Routes>
            </Suspense>
          </div>
        </Content>
      </Layout>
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
