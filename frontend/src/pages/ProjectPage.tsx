import { reportError } from "../api/client";
import { useCallback, useEffect, useState } from "react";
import { Link, useNavigate } from "react-router-dom";
import { useCurrentProject, setCurrentProjectId } from "../utils/currentProject";
import {
  Button,
  Card,
  Checkbox,
  Col,
  Empty,
  Form,
  Input,
  Modal,
  Row,
  Space,
  Spin,
  Statistic,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import {
  DeleteOutlined,
  AimOutlined,
  EditOutlined,
  FolderOutlined,
  PlusOutlined,
  ReloadOutlined,
  ThunderboltOutlined,
} from "@ant-design/icons";
import {
  type DistProject,
  createProjectV1,
  deleteProjectV1,
  batchDeleteProjects,
  listProjectsV1,
  updateProjectV1,
} from "../api/dist";
import { useViewMode, ViewModeSegmented } from "../hooks/useViewMode";

import { $t, $td } from "../i18n";
import RowActions from "../components/RowActions";
import SelectionBar from "../components/SelectionBar";
import { useRowSelection } from "../hooks/useRowSelection";
const { Text, Paragraph } = Typography;
const { TextArea } = Input;

function getErrMsg(err: unknown): string {
  const e = err as { response?: { data?: { error?: string; message?: string } }; message?: string };
  return $td(e?.response?.data?.error ?? e?.response?.data?.message ?? e?.message ?? $t("操作失败"));
}

function ProjectPage() {
  const navigate = useNavigate();
  const [currentProjectId, selectCurrentProject] = useCurrentProject();
  const [projects, setProjects] = useState<DistProject[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [modalOpen, setModalOpen] = useState(false);
  const [editing, setEditing] = useState<DistProject | null>(null);
  const [form] = Form.useForm();
  const [viewMode, setViewMode] = useViewMode("projects", "card");

  const loadProjects = useCallback(async (silent = false) => {
    if (!silent) setLoading(true);
    try {
      const res = await listProjectsV1();
      const data = res.data;
      setProjects(Array.isArray(data?.list) ? data.list : []);
    } catch (err) {
      if (!silent) reportError(err);
    } finally {
      if (!silent) setLoading(false);
    }
  }, []);

  useEffect(() => {
    loadProjects();
  }, [loadProjects]);

  const openCreate = () => {
    setEditing(null);
    form.resetFields();
    setModalOpen(true);
  };

  const openEdit = (project: DistProject) => {
    setEditing(project);
    form.setFieldsValue({
      name: project.name,
      description: project.description ?? "",
    });
    setModalOpen(true);
  };

  const handleSave = async () => {
    try {
      const values = await form.validateFields();
      setSaving(true);
      if (editing) {
        await updateProjectV1(editing.id, values);
        message.success($t("项目更新成功"));
      } else {
        await createProjectV1(values);
        message.success($t("项目创建成功"));
      }
      setModalOpen(false);
      setEditing(null);
      loadProjects(true);
    } catch (err: unknown) {
      if (err && typeof err === "object" && "errorFields" in err) return;
      reportError(err);
    } finally {
      setSaving(false);
    }
  };

  const handleDelete = async (project: DistProject) => {
    try {
      await deleteProjectV1(project.id);
      message.success($t("项目删除成功"));
      loadProjects(true);
    } catch (err) {
      reportError(err);
    }
  };

  const confirmDelete = (project: DistProject) => {
    const taskCount = project.task_count ?? 0;
    Modal.confirm({
      title: $t("确认删除项目？"),
      content: (
        <span>
          {$t("项目")} <Text strong>{project.name}</Text> {$t("下共有")}{" "}
          <Text strong type="danger">
            {taskCount}
          </Text>{" "}
          {$t("个扫描任务，删除后不可恢复。")}
        </span>
      ),
      okText: $t("删除"),
      okType: "danger",
      cancelText: $t("取消"),
      onOk: () => handleDelete(project),
    });
  };

  const totalTasks = projects.reduce((acc, p) => acc + (p.task_count ?? 0), 0);


  const projectSel = useRowSelection(projects, (p: DistProject) => p.id);
  const handleBatchDeleteProjects = () => {
    if (!projectSel.selected.length) return;
    Modal.confirm({
      title: $t("确认删除选中的 {0} 个项目?", projectSel.selected.length),
      content: $t("此操作不可恢复"),
      okText: $t("删除"),
      okType: "danger",
      cancelText: $t("取消"),
      onOk: async () => {
        const { data } = await batchDeleteProjects(projectSel.selected);
        message.success($t("已删除 {0} 个项目", data.ok ?? projectSel.selected.length));
        projectSel.clear();
        void loadProjects(true);
      },
    });
  };

  return (
    <div className="page-fill">
      <Card
        title={$t("项目管理")}
        className="page-static"
        extra={
          <Space wrap>
            <ViewModeSegmented value={viewMode} onChange={setViewMode} />
            <Button icon={<ReloadOutlined />} onClick={() => loadProjects()} loading={loading}>
              {$t("刷新")}
            </Button>
            <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>
              {$t("新建项目")}
            </Button>
          </Space>
        }
      >
        <Row gutter={[16, 16]} style={{ marginBottom: 4 }}>
          <Col xs={24} sm={12} md={8} xl={6}>
            <Statistic
              title={$t("项目总数")}
              value={projects.length}
              prefix={<FolderOutlined style={{ color: "#1677ff" }} />}
            />
          </Col>
          <Col xs={24} sm={12} md={8} xl={6}>
            <Statistic
              title={$t("扫描任务总数")}
              value={totalTasks}
              prefix={<ThunderboltOutlined style={{ color: "#faad14" }} />}
            />
          </Col>
        </Row>
      </Card>

      <div className="page-fill-body">
      <SelectionBar count={projectSel.selected.length} onClear={projectSel.clear}>
        <Button size="small" danger icon={<DeleteOutlined />} onClick={handleBatchDeleteProjects}>{$t("删除")}</Button>
      </SelectionBar>
      {viewMode === "card" ? (
        <Row gutter={[16, 16]}>
          {loading ? (
            <Col span={24} style={{ textAlign: "center", padding: 64 }}>
              <Spin size="large" />
            </Col>
          ) : projects.length === 0 ? (
            <Col span={24}>
              <Card>
                <Empty description={$t("暂无项目，点击右上角「新建项目」创建")} />
              </Card>
            </Col>
          ) : (
            projects.map((p) => (
            <Col key={String(p.id)} xs={24} md={12} xl={8} xxl={6}>
              <Card
                className="project-card"
                style={{ height: "100%" }}
                onClick={() => navigate(`/projects/${p.id}`)}
                actions={[
                  <Button
                    key="current"
                    type="text"
                    icon={<AimOutlined />}
                    disabled={currentProjectId === p.id}
                    onClick={(e) => {
                      e.stopPropagation();
                      selectCurrentProject(Number(p.id));
                      message.success($t("已将「{0}」设为当前项目", p.name));
                    }}
                  >
                    {currentProjectId === p.id ? $t("当前项目") : $t("设为当前")}
                  </Button>,
                  <Button
                    key="edit"
                    type="text"
                    icon={<EditOutlined />}
                    onClick={(e) => {
                      e.stopPropagation();
                      openEdit(p);
                    }}
                  >
                    {$t("编辑")}
                  </Button>,
                  <Button
                    key="delete"
                    type="text"
                    danger
                    icon={<DeleteOutlined />}
                    onClick={(e) => {
                      e.stopPropagation();
                      confirmDelete(p);
                    }}
                  >
                    {$t("删除")}
                  </Button>,
                ]}
              >
                <Card.Meta
                  avatar={
                    <FolderOutlined
                      style={{ fontSize: 32, color: "#1677ff", marginTop: 4 }}
                    />
                  }
                  title={
                    <Space size={8} onClick={(e) => e.stopPropagation()}>
                      <Checkbox
                        checked={projectSel.selected.includes(p.id)}
                        onChange={(e) => projectSel.rowSelection.onSelect(p, e.target.checked, [], e.nativeEvent)}
                      />
                      <span
                        className="project-card-title"
                        onClick={() => navigate(`/projects/${p.id}`)}
                      >
                        {p.name}
                      </span>
                    </Space>
                  }
                  description={
                    <>
                      <Paragraph
                        type="secondary"
                        ellipsis={{ rows: 2 }}
                        style={{ marginBottom: 8, minHeight: 44 }}
                      >
                        {p.description || $t("暂无描述")}
                      </Paragraph>
                      <Space wrap>
                        <Tag icon={<ThunderboltOutlined />} color="processing">
                          {p.task_count ?? 0} {$t("个任务")}
                        </Tag>
                        <Tag color="default">ID: {String(p.id)}</Tag>
                      </Space>
                    </>
                  }
                />
              </Card>
            </Col>
          ))
        )}
        </Row>
      ) : (
        <Card
          title={$t("项目列表")}
          style={{ minWidth: 0 }}
          extra={
            <Button size="small" icon={<ReloadOutlined />} onClick={() => loadProjects()}>
              {$t("刷新")}
            </Button>
          }
        >
          <Table
          rowSelection={projectSel.rowSelection as any}
          dataSource={projects}
          rowKey={(r) => String(r?.id ?? "")}
          loading={loading}
          scroll={{ x: "max-content" }}
          pagination={{ pageSize: 10, showTotal: (total) => $t("共 {0} 个项目", total) }}
          columns={[
            { title: "ID", dataIndex: "id", key: "id", width: 80 },
            {
              title: $t("项目名称"),
              dataIndex: "name",
              key: "name",
              width: 200,
              ellipsis: true,
              render: (v?: string, record?: DistProject) =>
                record ? (
                  <Link to={`/projects/${record.id}`}>{v || $t("项目 #{0}", record.id)}</Link>
                ) : (
                  (v ?? "-")
                ),
            },
            {
              title: $t("项目描述"),
              dataIndex: "description",
              key: "description",
              width: 280,
              ellipsis: true,
              render: (v?: string | null) => v || <Text type="secondary">-</Text>,
            },
            {
              title: $t("任务数"),
              dataIndex: "task_count",
              key: "task_count",
              width: 100,
              render: (v?: number) => <Tag color="processing">{v ?? 0}</Tag>,
            },
            {
              title: $t("操作"),
              key: "actions",
              width: 240,
              fixed: "right" as const,
              className: "cell-nowrap",
              render: (_: unknown, record?: DistProject) => (
                record ? (
                  <RowActions
                    inline={3}
                    actions={[
                      {
                        key: "current",
                        icon: <AimOutlined />,
                        disabled: currentProjectId === record.id,
                        label: currentProjectId === record.id ? $t("当前项目") : $t("设为当前"),
                        onClick: () => {
                          selectCurrentProject(Number(record.id));
                          message.success($t("已将「{0}」设为当前项目", record.name));
                        },
                      },
                      { key: "edit", icon: <EditOutlined />, label: $t("编辑"), onClick: () => openEdit(record) },
                      { key: "delete", icon: <DeleteOutlined />, label: $t("删除"), danger: true, onClick: () => confirmDelete(record) },
                    ]}
                  />
                ) : null
              ),
            },
          ]}
        />
        </Card>
      )}

      </div>
      <Modal
        title={editing ? $t("编辑项目") : $t("新建项目")}
        open={modalOpen}
        width="min(560px, calc(100vw - 32px))"
        styles={{ body: { maxHeight: "65vh", overflowY: "auto" } }}
        onOk={handleSave}
        onCancel={() => {
          setModalOpen(false);
          setEditing(null);
        }}
        okText={editing ? $t("保存") : $t("创建")}
        cancelText={$t("取消")}
        confirmLoading={saving}
        destroyOnClose
      >
        <Form form={form} layout="vertical" style={{ marginTop: 8 }}>
          <Form.Item
            name="name"
            label={$t("项目名称")}
            rules={[{ required: true, message: $t("请输入项目名称") }]}
          >
            <Input placeholder={$t("例如：内网渗透 - 2024Q4")} maxLength={64} />
          </Form.Item>
          <Form.Item name="description" label={$t("项目描述")}>
            <TextArea rows={4} placeholder={$t("项目目标、范围说明等（可选）")} maxLength={500} />
          </Form.Item>
        </Form>
      </Modal>
    </div>
  );
}

export default ProjectPage;
