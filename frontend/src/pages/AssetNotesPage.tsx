import { useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { api, reportError } from "../api";
import {
  Card,
  Table,
  Input,
  Space,
  Tag,
  Typography,
  Button,
  message,
} from "antd";
import {
  EditOutlined,
  FileTextOutlined,
  LinkOutlined,
} from "@ant-design/icons";

const { Text } = Typography;
const { TextArea } = Input;
const { Search } = Input;

interface Asset {
  id: number;
  unique_key: string;
  ip?: string;
  port?: number;
  protocol?: string;
  domain?: string;
  title?: string;
  task_name?: string;
  note?: string;
  screenshot_path?: string;
}

function AssetNotesPage() {
  const [assets, setAssets] = useState<Asset[]>([]);
  const [loading, setLoading] = useState(false);
  const [searchKeyword, setSearchKeyword] = useState("");
  const [editingNote, setEditingNote] = useState<{ assetId: number; note: string } | null>(null);

  async function loadAssets() {
    setLoading(true);
    try {
      // 先获取第一页，了解总数
      const firstRes = await api.get<{
        total: number;
        page: number;
        page_size: number;
        assets: Asset[];
      }>("/api/assets", {
        params: {
          page: 1,
          page_size: 200, // 使用最大允许的page_size
        },
      });

      let allAssets = [...firstRes.data.assets];
      const total = firstRes.data.total;
      const pageSize = 200;
      const totalPages = Math.ceil(total / pageSize);

      // 如果还有更多页，继续加载
      if (totalPages > 1) {
        const remainingPages = Array.from({ length: totalPages - 1 }, (_, i) => i + 2);
        const promises = remainingPages.map((page) =>
          api.get<{
            total: number;
            page: number;
            page_size: number;
            assets: Asset[];
          }>("/api/assets", {
            params: {
              page,
              page_size: 200,
            },
          })
        );
        
        const results = await Promise.all(promises);
        results.forEach((res) => {
          allAssets = [...allAssets, ...res.data.assets];
        });
      }
      
      // 只显示有备注的资产
      const assetsWithNotes = allAssets.filter(a => a.note);
      setAssets(assetsWithNotes);
    } catch (error) {
      console.error("加载资产失败:", error);
      reportError(error, "加载资产失败");
    } finally {
      setLoading(false);
    }
  }

  async function updateNote(assetId: number, note: string) {
    try {
      await api.put(`/api/assets/${assetId}/note`, {
        note: note || null,
      });
      message.success("备注更新成功");
      setEditingNote(null);
      loadAssets();
    } catch (error) {
      reportError(error, "更新备注失败");
    }
  }

  useEffect(() => {
    loadAssets();
  }, []);

  // 过滤资产
  const filteredAssets = assets.filter((asset) => {
    if (!searchKeyword) return true;
    const keyword = searchKeyword.toLowerCase();
    return (
      (asset.domain?.toLowerCase().includes(keyword)) ||
      (asset.ip?.toLowerCase().includes(keyword)) ||
      (asset.title?.toLowerCase().includes(keyword)) ||
      (asset.note?.toLowerCase().includes(keyword)) ||
      (asset.task_name?.toLowerCase().includes(keyword))
    );
  });

  const columns = [
    {
      title: "ID",
      dataIndex: "id",
      key: "id",
      width: 80,
    },
    {
      title: "资产信息",
      key: "asset",
      render: (_: any, record: Asset) => (
        <Space direction="vertical" size={4}>
          <Link to={`/assets/${record.id}`} target="_blank">
            <Space>
              <LinkOutlined />
              <Text strong>{record.title || record.domain || record.ip || "未命名资产"}</Text>
            </Space>
          </Link>
          <Space size="small">
            {record.domain && <Text type="secondary">{record.domain}</Text>}
            {record.ip && <Text type="secondary">{record.ip}</Text>}
            {record.port && <Tag>{record.port}</Tag>}
            {record.protocol && <Tag>{record.protocol}</Tag>}
          </Space>
        </Space>
      ),
    },
    {
      title: "任务",
      dataIndex: "task_name",
      key: "task_name",
      width: 150,
      render: (text: string) => text || "-",
    },
    {
      title: "备注",
      dataIndex: "note",
      key: "note",
      render: (text: string, record: Asset) => {
        if (editingNote?.assetId === record.id) {
          return (
            <Space direction="vertical" style={{ width: "100%" }}>
              <TextArea
                rows={3}
                value={editingNote.note}
                onChange={(e) => setEditingNote({ ...editingNote, note: e.target.value })}
                placeholder="请输入备注..."
                maxLength={1000}
                showCount
              />
              <Space>
                <Button
                  size="small"
                  type="primary"
                  onClick={() => updateNote(record.id, editingNote.note)}
                >
                  保存
                </Button>
                <Button
                  size="small"
                  onClick={() => setEditingNote(null)}
                >
                  取消
                </Button>
              </Space>
            </Space>
          );
        }
        return (
          <Space direction="vertical" size={4} style={{ width: "100%" }}>
            <Text>{text || "-"}</Text>
            <Button
              type="link"
              size="small"
              icon={<EditOutlined />}
              onClick={() => setEditingNote({ assetId: record.id, note: text || "" })}
            >
              编辑
            </Button>
          </Space>
        );
      },
    },
    {
      title: "操作",
      key: "action",
      width: 100,
      render: (_: any, record: Asset) => (
        <Space>
          <Link to={`/assets/${record.id}`} target="_blank">
            <Button type="link" size="small">
              详情
            </Button>
          </Link>
        </Space>
      ),
    },
  ];

  return (
    <div>
      <Card
        title={
          <Space>
            <FileTextOutlined />
            <span>资产备注</span>
          </Space>
        }
        extra={
          <Button onClick={loadAssets} loading={loading}>
            刷新
          </Button>
        }
      >
        <Space direction="vertical" style={{ width: "100%" }} size="middle">
          <Search
            placeholder="搜索域名、IP、标题、备注或任务名称"
            value={searchKeyword}
            onChange={(e) => setSearchKeyword(e.target.value)}
            style={{ width: 400 }}
            allowClear
          />
          <Table
            columns={columns}
            dataSource={filteredAssets}
            rowKey="id"
            loading={loading}
            pagination={{
              pageSize: 20,
              showSizeChanger: true,
              showTotal: (total) => `共 ${total} 条备注`,
            }}
          />
        </Space>
      </Card>
    </div>
  );
}

export default AssetNotesPage;

