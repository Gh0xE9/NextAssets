import { Suspense, lazy, useEffect, useMemo, useState } from "react";
import { Link, Navigate, Route, Routes, useLocation } from "react-router-dom";
import {
  Button,
  ConfigProvider,
  Drawer,
  Grid,
  Layout,
  Menu,
  Skeleton,
  Typography,
} from "antd";
import type { MenuProps } from "antd";
import zhCN from "antd/locale/zh_CN";
import {
  MenuOutlined,
  HomeOutlined,
  ProjectOutlined,
  DatabaseOutlined,
  FundOutlined,
  FileTextOutlined,
  HistoryOutlined,
  ClockCircleOutlined,
  ClusterOutlined,
  SafetyOutlined,
  CodeOutlined,
  SettingOutlined,
  InfoCircleOutlined,
  DeploymentUnitOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import "./styles.css";
const { Header, Content } = Layout;
const { Title } = Typography;
const HomePage = lazy(() => import("./pages/HomePage"));
const ProjectPage = lazy(() => import("./pages/ProjectPage"));
const AssetListPage = lazy(() => import("./pages/AssetListPage"));
const AssetDetailPage = lazy(() => import("./pages/AssetDetailPage"));
const AssetNotesPage = lazy(() => import("./pages/AssetNotesPage"));
const PlatformSettingsPage = lazy(() => import("./pages/PlatformSettingsPage"));
const AboutPage = lazy(() => import("./pages/AboutPage"));
const NodeListPage = lazy(() => import("./pages/NodeListPage"));
const ScanTaskPage = lazy(() => import("./pages/ScanTaskPage"));
const ProjectDetailPage = lazy(() => import("./pages/ProjectDetailPage"));
const TaskDetailPage = lazy(() => import("./pages/TaskDetailPage"));

function App() {
  const screens = Grid.useBreakpoint();
  const location = useLocation();

  const [mobileNavOpen, setMobileNavOpen] = useState(false);

  const selectedKey =
    location.pathname.startsWith("/projects")
      ? "/projects"
      : location.pathname.startsWith("/assets")
      ? "/assets"
      : location.pathname.startsWith("/notes")
      ? "/notes"
      : location.pathname.startsWith("/nodes")
      ? "/nodes"
      : location.pathname.startsWith("/scan-tasks")
      ? "/scan-tasks"
      : location.pathname.startsWith("/about")
      ? "/about"
      : location.pathname.startsWith("/settings") ||
        location.pathname.startsWith("/agent")
      ? "/settings"
      : "/";

  const standaloneItems = useMemo(
    () => [
      { key: "/", icon: <HomeOutlined />, text: "首页" },
      { key: "/scan-tasks", icon: <ThunderboltOutlined />, text: "任务中心" },
      { key: "/nodes", icon: <DeploymentUnitOutlined />, text: "分布式节点" },
      { key: "/projects", icon: <ProjectOutlined />, text: "项目管理" },
      { key: "/settings", icon: <SettingOutlined />, text: "系统设置" },
      { key: "/about", icon: <InfoCircleOutlined />, text: "关于" },
    ],
    []
  );

  const groupedItems = useMemo(
    () => [
      {
        key: "grp-assets",
        icon: <DatabaseOutlined />,
        label: "资产中心",
        children: [
          { key: "/assets", icon: <DatabaseOutlined />, text: "资产管理" },
          { key: "/notes", icon: <FileTextOutlined />, text: "资产备注" },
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

  return (
    <ConfigProvider
      locale={zhCN}
      theme={{
        token: {
          colorPrimary: "#1677ff",
          borderRadius: 8,
        },
      }}
    >
      <Layout className="app-layout">
        <Header className="app-header">
          <div className="header-inner">
            {/* LOGO */}
            <div className="logo-section">
              <Title level={4} style={{ margin: 0 }}>
                <div className="logo-wrapper logo-chip">
                  <img
                    src="/img/logo.png"
                    alt="NextAssets"
                    className="logo-img"
                    style={{ height: 32, maxWidth: 160, objectFit: "contain" }}
                  />
                </div>
              </Title>
            </div>

            {/* 桌面导航 */}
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
          </div>

          {/* 移动端抽屉 */}
          <Drawer
            title="导航"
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
                <div style={{ padding: 16 }}>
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
                <Route path="/notes" element={<AssetNotesPage />} />
                <Route path="/nodes" element={<NodeListPage />} />
                <Route path="/scan-tasks" element={<ScanTaskPage />} />
                <Route path="/settings" element={<PlatformSettingsPage />} />
                <Route path="/about" element={<AboutPage />} />
                <Route
                  path="/agent"
                  element={<Navigate to="/settings" replace />}
                />
              </Routes>
            </Suspense>
          </div>
        </Content>
      </Layout>
    </ConfigProvider>
  );
}

export default App;