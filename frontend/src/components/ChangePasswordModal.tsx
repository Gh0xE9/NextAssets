import { useState } from "react";
import { Alert, Form, Input, Modal, message } from "antd";
import { changePassword } from "../auth/session";

import { $t } from "../i18n";
interface Props {
  open: boolean;
  forced?: boolean;
  onClose: () => void;
  onChanged: () => void;
}

export default function ChangePasswordModal({ open, forced, onClose, onChanged }: Props) {
  const [form] = Form.useForm();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const submit = async () => {
    const v = await form.validateFields();
    setSaving(true);
    setError(null);
    try {
      await changePassword(v.old_password, v.new_password);
      message.success($t("密码已修改,其他已登录的会话已失效"));
      form.resetFields();
      onChanged();
    } catch (err) {
      const e = err as { response?: { data?: { error?: string } } };
      setError(e.response?.data?.error ?? $t("修改失败"));
    } finally {
      setSaving(false);
    }
  };

  return (
    <Modal
      title={$t("修改管理员密码")}
      open={open}
      onOk={submit}
      okText={$t("保存")}
      confirmLoading={saving}
      onCancel={forced ? undefined : onClose}
      closable={!forced}
      maskClosable={false}
      cancelButtonProps={forced ? { style: { display: "none" } } : undefined}
      destroyOnHidden
    >
      {forced && (
        <Alert
          type="warning"
          showIcon
          style={{ marginBottom: 16 }}
          message={$t("当前使用的是系统生成的初始密码,请先设置新密码再继续使用。")}
        />
      )}
      {error && <Alert type="error" showIcon style={{ marginBottom: 16 }} message={error} />}
      <Form form={form} layout="vertical" requiredMark={false}>
        <Form.Item name="old_password" label={$t("当前密码")} rules={[{ required: true, message: $t("请输入当前密码") }]}>
          <Input.Password autoComplete="current-password" />
        </Form.Item>
        <Form.Item
          name="new_password"
          label={$t("新密码")}
          rules={[
            { required: true, message: $t("请输入新密码") },
            { min: 8, message: $t("至少 8 个字符") },
          ]}
          hasFeedback
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
        <Form.Item
          name="confirm"
          label={$t("确认新密码")}
          dependencies={["new_password"]}
          hasFeedback
          rules={[
            { required: true, message: $t("请再次输入新密码") },
            ({ getFieldValue }) => ({
              validator(_, value) {
                return !value || getFieldValue("new_password") === value
                  ? Promise.resolve()
                  : Promise.reject(new Error($t("两次输入的密码不一致")));
              },
            }),
          ]}
        >
          <Input.Password autoComplete="new-password" />
        </Form.Item>
      </Form>
    </Modal>
  );
}
