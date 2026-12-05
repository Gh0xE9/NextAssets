import { useEffect, useState } from "react";
import { Button, Form, Input, Modal, Popconfirm, Select, Space, Switch, Table, Tag, Typography, message } from "antd";
import { PlusOutlined } from "@ant-design/icons";
import { $t } from "../i18n";
import { formatDateTime } from "../utils/format";
import { api, reportError } from "../api";
import { createUser, deleteUser, listUsers, updateUser, type PublicUser, type Role } from "../api/product";
import { usePerm } from "../hooks/usePerm";

const { Text, Paragraph } = Typography;

const ROLE_LABEL: Record<Role, () => string> = {
  admin: () => $t("管理员"),
  readonly: () => $t("只读"),
  project: () => $t("项目成员"),
};

export default function UsersPanel() {
  const perm = usePerm();
  const [users, setUsers] = useState<PublicUser[]>([]);
  const [projects, setProjects] = useState<Array<{ id: number; name: string }>>([]);
  const [open, setOpen] = useState(false);
  const [saving, setSaving] = useState(false);
  const [editing, setEditing] = useState<PublicUser | null>(null);
  const [form] = Form.useForm();
  const role = Form.useWatch("role", form) as Role | undefined;

  const load = async () => {
    try {
      const [u, p] = await Promise.all([
        listUsers(),
        api.get<{ list?: Array<{ id: number; name: string }> }>("/api/v1/projects"),
      ]);
      setUsers(u.data.items || []);
      setProjects(p.data.list || []);
    } catch (err) {
      reportError(err, $t("加载用户失败"));
    }
  };

  useEffect(() => { void load(); }, []);

  const openCreate = () => {
    setEditing(null);
    setOpen(true);
  };
  const openEdit = (u: PublicUser) => {
    setEditing(u);
    setOpen(true);
  };

  useEffect(() => {
    if (!open) return;
    if (editing) {
      form.setFieldsValue({
        username: editing.username,
        display_name: editing.display_name,
        role: editing.role,
        enabled: editing.enabled,
        project_ids: editing.project_ids,
        password: "",
      });
    } else {
      form.resetFields();
      form.setFieldsValue({ role: "readonly", enabled: true });
    }
  }, [open, editing, form]);

  const save = async () => {
    let v: any;
    try {
      v = await form.validateFields();
    } catch {
      return;
    }
    setSaving(true);
    try {
      if (editing) {
        await updateUser(editing.id, {
          display_name: v.display_name, role: v.role, enabled: v.enabled,
          project_ids: v.project_ids, password: v.password || undefined,
        });
        message.success($t("用户已更新"));
      } else {
        await createUser({
          username: v.username, password: v.password, display_name: v.display_name,
          role: v.role, enabled: v.enabled, project_ids: v.project_ids,
        });
        message.success($t("用户已创建"));
      }
      setOpen(false);
      await load();
    } catch (err) {
      reportError(err, $t("保存失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <div>
      <Paragraph type="secondary">
        {$t("管理员拥有全部权限。只读账号可以查看但不能改动。项目成员只能查看和操作被分配的项目。不会锁定现有的 admin 账号。")}
      </Paragraph>
      <div className="page-toolbar" style={{ marginBottom: 12 }}>
        <Text type="secondary">{$t("{0} 个用户", users.length)}</Text>
        {perm.canManageUsers && <Button type="primary" icon={<PlusOutlined />} onClick={openCreate}>{$t("新建用户")}</Button>}
      </div>
      <Table
        rowKey="id"
        size="small"
        dataSource={users}
        pagination={false}
        columns={[
          { title: $t("用户名"), dataIndex: "username", render: (v: string, r: PublicUser) => (
            <Space orientation="vertical" size={0}><Text strong>{v}</Text>{r.display_name && <Text type="secondary">{r.display_name}</Text>}</Space>
          ) },
          { title: $t("角色"), dataIndex: "role", width: 120, render: (r: Role) => <Tag color={r === "admin" ? "blue" : r === "readonly" ? "default" : "geekblue"}>{ROLE_LABEL[r]?.() ?? r}</Tag> },
          { title: $t("项目"), dataIndex: "project_ids", render: (ids: number[], r: PublicUser) => r.role !== "project" ? $t("全部") : (ids || []).map((id) => projects.find((p) => p.id === id)?.name || `#${id}`).join(", ") || "—" },
          { title: $t("状态"), dataIndex: "enabled", width: 90, render: (v: boolean) => v ? <Tag color="green">{$t("启用")}</Tag> : <Tag>{$t("停用")}</Tag> },
          { title: $t("上次登录"), dataIndex: "last_login_at", width: 200, render: (v: string) => formatDateTime(v, false) },
          { title: $t("操作"), width: 140, render: (_: unknown, r: PublicUser) => perm.canManageUsers && (
            <Space>
              <Button size="small" type="link" onClick={() => openEdit(r)}>{$t("编辑")}</Button>
              <Popconfirm title={$t("删除用户 {0}?", r.username)} onConfirm={() => deleteUser(r.id).then(() => { message.success($t("已删除")); void load(); }).catch((e) => reportError(e, $t("删除失败")))}>
                <Button size="small" type="link" danger disabled={r.id === perm.session.id}>{$t("删除")}</Button>
              </Popconfirm>
            </Space>
          ) },
        ]}
      />
      <Modal
        title={editing ? $t("编辑用户") : $t("新建用户")}
        open={open}
        onCancel={() => setOpen(false)}
        onOk={() => void save()}
        confirmLoading={saving}
        okText={$t("保存")}
        destroyOnHidden
      >
        <Form form={form} layout="vertical">
          <Form.Item name="username" label={$t("用户名")} rules={editing ? [] : [{ required: true }]}>
            <Input disabled={!!editing} autoComplete="off" />
          </Form.Item>
          <Form.Item name="display_name" label={$t("显示名")}><Input /></Form.Item>
          <Form.Item name="role" label={$t("角色")} rules={[{ required: true }]}>
            <Select options={[
              { value: "admin", label: $t("管理员 — 全部权限") },
              { value: "readonly", label: $t("只读 — 可查看不能改动") },
              { value: "project", label: $t("项目成员 — 仅限分配的项目") },
            ]} />
          </Form.Item>
          {role === "project" && (
            <Form.Item name="project_ids" label={$t("可访问的项目")} rules={[{ required: true, message: $t("至少选择一个项目") }]}>
              <Select mode="multiple" options={projects.map((p) => ({ value: p.id, label: p.name }))} />
            </Form.Item>
          )}
          <Form.Item name="password" label={editing ? $t("重置密码（留空则不改）") : $t("密码")} rules={editing ? [] : [{ required: true, min: 8, message: $t("密码至少 8 位") }]}>
            <Input.Password autoComplete="new-password" />
          </Form.Item>
          <Form.Item name="enabled" label={$t("启用")} valuePropName="checked"><Switch /></Form.Item>
        </Form>
      </Modal>
    </div>
  );
}
