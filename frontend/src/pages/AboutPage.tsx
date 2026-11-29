import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import {
  AlertOutlined,
  BookOutlined,
  GithubOutlined,
  GlobalOutlined,
  SafetyCertificateOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import { Card, Col, Divider, Row, Space, Tag, Typography } from "antd";

const { Title, Text, Paragraph } = Typography;

export default function AboutPage() {
  const [version, setVersion] = useState("v1.0-lite");

  useEffect(() => {
    document.title = "关于 — NextAssets";
  }, []);

  return (
    <div style={{ maxWidth: 1080, margin: "0 auto" }}>
      <Card
        style={{
          borderRadius: 12,
          marginBottom: 20,
          background: "linear-gradient(135deg, #f8fbff 0%, #ffffff 60%)",
        }}
        styles={{ body: { padding: 32 } }}
      >
        <Row gutter={[24, 24]} align="middle">
          <Col xs={24} md={12} style={{ textAlign: "center" }}>
            <img
              src="/img/logo.png"
              alt="NextAssets"
              style={{ maxWidth: "100%", height: 64, objectFit: "contain" }}
            />
          </Col>
          <Col xs={24} md={12} style={{ textAlign: "center" }}>
            <img
              src="/img/team-logo.png"
              alt="Gh0xE9 Team"
              style={{ maxWidth: "100%", height: 56, objectFit: "contain" }}
            />
            <div style={{ marginTop: 8 }}>
              <Tag color="red" style={{ fontSize: 12 }}>
                Gh0xE9 TEAM 出品
              </Tag>
            </div>
          </Col>
        </Row>
        <Divider />
        <div style={{ textAlign: "center" }}>
          <Space size="middle" wrap style={{ justifyContent: "center" }}>
            <Tag color="blue" icon={<ThunderboltOutlined />}>
              版本 {version}
            </Tag>
            <Tag color="cyan">Lite 轻量版</Tag>
            <Tag color="geekblue">分布式资产测绘</Tag>
            <Tag color="purple">双引擎扫描</Tag>
          </Space>
        </div>
      </Card>

      <Row gutter={[20, 20]}>
        <Col xs={24} md={12}>
          <Card title={<Space><GlobalOutlined />关于 Lite 版本</Space>} style={{ borderRadius: 12, height: "100%" }}>
            <Paragraph>
              你正在使用的是 <Text strong>NextAssets Lite(轻量)版本</Text>
              ——面向个人研究者与小型团队的<strong>开源版本</strong>,开箱即用:
            </Paragraph>
            <ul style={{ paddingLeft: 20, lineHeight: 2 }}>
              <li>分布式扫描架构(NATS JetStream 任务分发,节点全球可部署)</li>
              <li>双扫描引擎:自研 NextAssets Scanner + 嵌入式 fscan</li>
              <li>项目 / 任务 / 资产全链路管理,资产跨任务自动去重</li>
              <li>腾讯云弹性扫描节点一键拉起与销毁</li>
              <li>全部配置入库,Web 界面可视化管理</li>
            </ul>
            <Paragraph type="secondary">
              企业级能力(多租户、扫描流程编排、报告中心、RBAC 等)仅在全版本提供。
            </Paragraph>
          </Card>
        </Col>

        <Col xs={24} md={12}>
          <Card
            title={
              <Space>
                <SafetyCertificateOutlined style={{ color: "#faad14" }} />
                法律声明与免责协议
              </Space>
            }
            style={{ borderRadius: 12, height: "100%" }}
          >
            <AlertOutlined style={{ color: "#faad14", fontSize: 20 }} />
            <Paragraph strong style={{ marginTop: 8 }}>
              使用前请务必阅读并理解以下条款:
            </Paragraph>
            <ol style={{ paddingLeft: 20, lineHeight: 2 }}>
              <li>
                本工具仅限用于<strong>已获得合法授权</strong>的安全测试、资产测绘与安全教育场景;
              </li>
              <li>
                <Text strong type="danger">
                  谁使用,谁负责
                </Text>
                :使用者因下载、安装、使用本工具所产生的<strong>一切直接或间接后果,均由使用者自行承担</strong>,与开发团队无关;
              </li>
              <li>
                严禁将本工具用于任何<strong>未授权</strong>的渗透测试、破坏、窃取等违法行为,否则将依法承担全部法律责任;
              </li>
              <li>继续安装或使用即视为已完整阅读并同意上述条款。</li>
            </ol>
          </Card>
        </Col>

        <Col xs={24}>
          <Card title={<Space><BookOutlined />项目信息</Space>} style={{ borderRadius: 12 }}>
            <Row gutter={[16, 16]}>
              <Col xs={24} md={8}>
                <Text type="secondary">开源地址</Text>
                <div>
                  <Link to="https://github.com/Gh0xE9/NextAssets" target="_blank">
                    <GithubOutlined /> github.com/Gh0xE9/NextAssets
                  </Link>
                </div>
              </Col>
              <Col xs={24} md={8}>
                <Text type="secondary">技术栈</Text>
                <div>
                  <Text>Go / Gin / PostgreSQL / NATS JetStream / React / antd</Text>
                </div>
              </Col>
              <Col xs={24} md={8}>
                <Text type="secondary">开源协议</Text>
                <div>
                  <Text>MIT License</Text>
                </div>
              </Col>
            </Row>
            <Divider style={{ margin: "16px 0" }} />
            <Text type="secondary" style={{ fontSize: 12 }}>
              NextAssets Lite © 2026 Gh0xE9 Team · 基于 MIT 协议开源 · 请遵守当地法律法规与目标授权范围使用
            </Text>
          </Card>
        </Col>
      </Row>
    </div>
  );
}
