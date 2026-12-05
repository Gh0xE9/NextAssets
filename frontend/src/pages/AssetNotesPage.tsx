import { useCallback, useEffect, useState } from "react";
import { Link } from "react-router-dom";
import { Alert, Button, Card, Empty, Input, Modal, Popconfirm, Space, Table, Tag, Typography, message } from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, EditOutlined, FileTextOutlined, ReloadOutlined } from "@ant-design/icons";
import { api, reportError } from "../api";
import { $t, $td } from "../i18n";
import PageHeader from "../components/PageHeader";
import SelectionBar from "../components/SelectionBar";
import { useRowSelection } from "../hooks/useRowSelection";
import { usePerm } from "../hooks/usePerm";
import { formatDateTime } from "../utils/format";

const { Text, Paragraph } = Typography;

interface NoteItem {
  id: number;
  ip: string;
  domain?: string;
  note: string;
  tags?: string;
  title?: string;
  port?: number | string;
  service?: string;
  url?: string;
  update_time?: string;
}

function AssetNotesPage() {
  const perm = usePerm();
  const [items, setItems] = useState<NoteItem[]>([]);
  const [total, setTotal] = useState(0);
  const [page, setPage] = useState(1);
  const [pageSize, setPageSize] = useState(20);
  const [keyword, setKeyword] = useState("");
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [editing, setEditing] = useState<NoteItem | null>(null);
  const [draft, setDraft] = useState("");
  const [saving, setSaving] = useState(false);

  const load = useCallback(async () => {
    try {
      setLoading(true);
      const res = await api.get<{ total: number; items: NoteItem[] }>("/api/assets/notes", {
        params: { page, page_size: pageSize, q: keyword || undefined },
        headers: { "X-Silent": "1" },
      });
      setItems(res.data.items ?? []);
      setTotal(res.data.total ?? 0);
      setError(null);
    } catch (err) {
      const e = err as { response?: { data?: { error?: string } }; message?: string };
      setError($td(e.response?.data?.error ?? e.message ?? $t("加载备注失败")));
    } finally {
      setLoading(false);
    }
  }, [page, pageSize, keyword]);

  useEffect(() => {
    void load();
  }, [load]);

  const saveNote = async (id: number, note: string) => {
    try {
      setSaving(true);
      await api.put(`/api/assets/${id}/note`, { note });
      message.success(note ? $t("备注已保存") : $t("备注已删除"));
      setEditing(null);
      void load();
    } catch (err) {
      reportError(err, $t("保存备注失败"));
    } finally {
      setSaving(false);
    }
  };

  const columns: ColumnsType<NoteItem> = [
    {
      title: $t("资产"),
      key: "asset",
      width: 320,
      render: (_, r) => (
        <Space orientation="vertical" size={0}>
          <Link to={`/assets/${r.id}`}>{r.title || r.domain || r.ip}</Link>
          <Text type="secondary" style={{ fontSize: 12, fontFamily: "var(--na-font-mono)" }}>
            {r.url || `${r.ip}${r.port ? `:${r.port}` : ""}`}
          </Text>
        </Space>
      ),
    },
    {
      title: $t("服务"),
      dataIndex: "service",
      width: 110,
      render: (v) => (v ? <Tag>{v}</Tag> : <Text type="secondary">-</Text>),
    },
    {
      title: $t("备注"),
      dataIndex: "note",
      render: (v: string) => (
        <Paragraph style={{ margin: 0, whiteSpace: "pre-wrap" }} ellipsis={{ rows: 3, expandable: true, symbol: $t("展开") }}>
          {v}
        </Paragraph>
      ),
    },
    {
      title: $t("更新时间"),
      dataIndex: "update_time",
      width: 170,
      render: (v) => formatDateTime(v),
    },
    ...(perm.canWrite
      ? [
          {
            title: $t("操作"),
            key: "op",
            width: 130,
            render: (_: unknown, r: NoteItem) => (
              <Space size={4}>
                <Button
                  type="link"
                  size="small"
                  icon={<EditOutlined />}
                  onClick={() => {
                    setEditing(r);
                    setDraft(r.note);
                  }}
                >
                  {$t("编辑")}
                </Button>
                <Popconfirm
                  title={$t("删除这条备注?")}
                  okText={$t("删除")}
                  cancelText={$t("取消")}
                  onConfirm={() => void saveNote(r.id, "")}
                >
                  <Button type="link" size="small" danger>
                    {$t("删除")}
                  </Button>
                </Popconfirm>
              </Space>
            ),
          },
        ]
      : []),
  ];

  const noteSel = useRowSelection(items, (r: NoteItem) => r.id);
  const handleBatchDeleteNotes = () => {
    if (!noteSel.selected.length) return;
    Modal.confirm({
      title: $t("确认删除选中的 {0} 条备注?", noteSel.selected.length),
      content: $t("只会清除备注内容,不会删除资产"),
      okText: $t("删除"),
      okType: "danger",
      cancelText: $t("取消"),
      onOk: async () => {
        const results = await Promise.allSettled(
          noteSel.selected.map((id) =>
            api.put(`/api/assets/${id}/note`, { note: "" }, { headers: { "X-Silent": "1" } })
          )
        );
        const ok = results.filter((r) => r.status === "fulfilled").length;
        const fail = results.length - ok;
        if (fail === 0) message.success($t("已删除 {0} 条备注", ok));
        else message.warning($t("已删除 {0} 条备注,{1} 个失败", ok, fail));
        noteSel.clear();
        void load();
      },
    });
  };

  return (
    <div className="page-stack">
      <PageHeader
        icon={<FileTextOutlined />}
        title={$t("资产备注")}
        badge={total > 0 ? <Tag color="blue">{total}</Tag> : undefined}
        extra={
          <Space wrap>
            <Input.Search
              allowClear
              placeholder={$t("搜索 IP / 域名 / 备注内容")}
              style={{ width: 260 }}
              onSearch={(v) => {
                setPage(1);
                setKeyword(v.trim());
              }}
            />
            <Button icon={<ReloadOutlined />} onClick={() => void load()} loading={loading}>
              {$t("刷新")}
            </Button>
          </Space>
        }
      />

      <Card>
        {error ? (
          <Alert
            type="error"
            showIcon
            title={error}
            action={<Button size="small" onClick={() => void load()}>{$t("重试")}</Button>}
          />
        ) : (
          <>
            {perm.canWrite && (
              <SelectionBar count={noteSel.selected.length} onClear={noteSel.clear}>
                <Button size="small" danger icon={<DeleteOutlined />} onClick={handleBatchDeleteNotes}>
                  {$t("删除")}
                </Button>
              </SelectionBar>
            )}
            <Table
              rowSelection={perm.canWrite ? noteSel.rowSelection : undefined}
              rowKey="id"
              dataSource={items}
              columns={columns}
              loading={loading}
              scroll={{ x: "max-content" }}
              pagination={{
                current: page,
                pageSize,
                total,
                showSizeChanger: true,
                hideOnSinglePage: total <= 20,
                showTotal: (t) => $t("共 {0} 条", t),
                onChange: (p, ps) => {
                  setPage(p);
                  setPageSize(ps);
                },
              }}
              locale={{
                emptyText: (
                  <Empty
                    image={Empty.PRESENTED_IMAGE_SIMPLE}
                    description={keyword ? $t("没有匹配的备注") : $t("还没有资产备注。在资产详情页可以为资产添加备注。")}
                  />
                ),
              }}
            />
          </>
        )}
      </Card>

      <Modal
        title={editing ? $t("编辑备注 · {0}", editing.title || editing.domain || editing.ip) : ""}
        open={editing !== null}
        onCancel={() => setEditing(null)}
        onOk={() => editing && void saveNote(editing.id, draft.trim())}
        confirmLoading={saving}
        okText={$t("保存")}
        cancelText={$t("取消")}
        destroyOnHidden
      >
        <Input.TextArea rows={6} value={draft} onChange={(e) => setDraft(e.target.value)} maxLength={2000} showCount autoFocus />
      </Modal>
    </div>
  );
}

export default AssetNotesPage;
