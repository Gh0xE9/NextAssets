import { useEffect, useMemo, useState, type ReactNode } from "react";
import { useNavigate } from "react-router-dom";
import { Input, Modal, Tag, Typography } from "antd";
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
  ProjectOutlined,
  RobotOutlined,
  SafetyCertificateOutlined,
  SearchOutlined,
  SettingOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { $t } from "../i18n";

const { Text } = Typography;

interface NavEntry {
  path: string;
  title: string;
  group: string;
  keywords: string;
  icon: ReactNode;
}

export default function CommandPalette({
  open,
  onClose,
}: {
  open: boolean;
  onClose: () => void;
}) {
  const navigate = useNavigate();
  const [query, setQuery] = useState("");
  const [activeIndex, setActiveIndex] = useState(0);

  const items = useMemo<NavEntry[]>(
    () => [
      { path: "/", title: $t("态势总览"), group: $t("概览"), keywords: "home dashboard overview 首页 总览", icon: <HomeOutlined /> },
      { path: "/assistant", title: $t("AI 助手"), group: $t("概览"), keywords: "ai agent copilot chat 助手", icon: <RobotOutlined /> },
      { path: "/projects", title: $t("项目管理"), group: $t("资产与风险"), keywords: "projects 项目", icon: <ProjectOutlined /> },
      { path: "/assets", title: $t("资产管理"), group: $t("资产与风险"), keywords: "assets ip domain port 资产", icon: <DatabaseOutlined /> },
      { path: "/vulns", title: $t("漏洞中心"), group: $t("资产与风险"), keywords: "vulns vulnerabilities cve risk 漏洞", icon: <BugOutlined /> },
      { path: "/monitoring", title: $t("暴露监测"), group: $t("资产与风险"), keywords: "monitoring watch cert port 监测", icon: <SafetyCertificateOutlined /> },
      { path: "/changes", title: $t("资产变更"), group: $t("资产与风险"), keywords: "changes diff compare 变更 对比", icon: <HistoryOutlined /> },
      { path: "/notes", title: $t("资产备注"), group: $t("资产与风险"), keywords: "notes 备注", icon: <FileTextOutlined /> },
      { path: "/scan-tasks", title: $t("任务中心"), group: $t("扫描与测绘"), keywords: "tasks scan 任务 扫描", icon: <ThunderboltOutlined /> },
      { path: "/passive", title: $t("被动测绘"), group: $t("扫描与测绘"), keywords: "passive fofa hunter quake 被动 测绘", icon: <CloudDownloadOutlined /> },
      { path: "/intel", title: $t("企业情报"), group: $t("扫描与测绘"), keywords: "intel icp equity 情报 备案 股权", icon: <ApartmentOutlined /> },
      { path: "/schedules", title: $t("扫描策略"), group: $t("扫描与测绘"), keywords: "schedules cron templates 策略 定时 模板", icon: <ClockCircleOutlined /> },
      { path: "/rules", title: $t("检测规则"), group: $t("扫描与测绘"), keywords: "rules fingerprint nuclei 指纹 规则", icon: <FileProtectOutlined /> },
      { path: "/nodes", title: $t("分布式节点"), group: $t("扫描与测绘"), keywords: "nodes scanner cloud autoscale 节点", icon: <DeploymentUnitOutlined /> },
      { path: "/settings", title: $t("系统设置"), group: $t("平台"), keywords: "settings config users mcp ai notify 设置", icon: <SettingOutlined /> },
      { path: "/about", title: $t("关于"), group: $t("平台"), keywords: "about license version 关于", icon: <InfoCircleOutlined /> },
    ],
    []
  );

  const trimmed = query.trim();
  const filtered = useMemo(() => {
    if (!trimmed) return items;
    const kw = trimmed.toLowerCase();
    return items.filter(
      (it) =>
        it.title.toLowerCase().includes(kw) ||
        it.group.toLowerCase().includes(kw) ||
        it.keywords.toLowerCase().includes(kw) ||
        it.path.toLowerCase().includes(kw)
    );
  }, [items, trimmed]);

  const showAssetSearchOption = Boolean(trimmed);
  const totalCount = filtered.length + (showAssetSearchOption ? 1 : 0);

  useEffect(() => {
    if (open) {
      setQuery("");
      setActiveIndex(0);
    }
  }, [open]);

  useEffect(() => {
    setActiveIndex(0);
  }, [trimmed]);

  const selectIndex = (idx: number) => {
    if (idx < filtered.length) {
      navigate(filtered[idx].path);
      onClose();
      return;
    }
    if (showAssetSearchOption) {
      navigate(`/assets?q=${encodeURIComponent(trimmed)}`);
      onClose();
    }
  };

  return (
    <Modal
      open={open}
      onCancel={onClose}
      footer={null}
      closable={false}
      width={560}
      className="na-cmd-modal"
      styles={{ body: { padding: 0 } }}
      destroyOnHidden
    >
      <div className="na-cmd-input-wrap">
        <SearchOutlined className="na-cmd-search-icon" />
        <Input
          variant="borderless"
          size="large"
          autoFocus
          value={query}
          onChange={(e) => setQuery(e.target.value)}
          placeholder={$t("跳转页面，或输入资产 DSL（如 ip=\"10.0.0.1\"）回车搜索…")}
          onKeyDown={(e) => {
            if (e.key === "ArrowDown" && totalCount > 0) {
              e.preventDefault();
              setActiveIndex((i) => (i + 1) % totalCount);
            } else if (e.key === "ArrowUp" && totalCount > 0) {
              e.preventDefault();
              setActiveIndex((i) => (i - 1 + totalCount) % totalCount);
            } else if (e.key === "Enter" && totalCount > 0) {
              e.preventDefault();
              selectIndex(activeIndex);
            }
          }}
        />
        <kbd className="na-kbd">ESC</kbd>
      </div>
      <div className="na-cmd-list">
        {filtered.map((item, idx) => (
          <div
            key={item.path}
            className={`na-cmd-item${activeIndex === idx ? " is-active" : ""}`}
            onMouseEnter={() => setActiveIndex(idx)}
            onClick={() => selectIndex(idx)}
          >
            <span className="na-cmd-item-icon">{item.icon}</span>
            <span className="na-cmd-item-title">{item.title}</span>
            <Tag className="na-cmd-item-group">{item.group}</Tag>
          </div>
        ))}
        {showAssetSearchOption && (
          <div
            className={`na-cmd-item na-cmd-item-search${activeIndex === filtered.length ? " is-active" : ""}`}
            onMouseEnter={() => setActiveIndex(filtered.length)}
            onClick={() => selectIndex(filtered.length)}
          >
            <span className="na-cmd-item-icon">
              <SearchOutlined />
            </span>
            <span className="na-cmd-item-title">
              {$t("在资产中心搜索")}: <Text code>{trimmed}</Text>
            </span>
            <Tag color="blue">DSL</Tag>
          </div>
        )}
      </div>
    </Modal>
  );
}
