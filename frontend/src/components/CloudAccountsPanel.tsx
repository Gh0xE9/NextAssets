import { useCallback, useEffect, useState } from "react";
import {
  Button,
  Collapse,
  Form,
  Input,
  Modal,
  Popconfirm,
  Space,
  Table,
  Tag,
  Typography,
  message,
} from "antd";
import type { ColumnsType } from "antd/es/table";
import { DeleteOutlined, EditOutlined, PlusOutlined } from "@ant-design/icons";
import { reportError } from "../api/client";
import {
  type CloudAccount,
  type CloudAccountInput,
  createCloudAccount,
  deleteCloudAccount,
  listCloudAccounts,
  updateCloudAccount,
} from "../api/dist";
import { $t } from "../i18n";

const { Text } = Typography;

export const AWS_REGION_OPTIONS = [
  { value: "us-east-1", label: "US East (N. Virginia) · us-east-1" },
  { value: "us-east-2", label: "US East (Ohio) · us-east-2" },
  { value: "us-west-1", label: "US West (N. California) · us-west-1" },
  { value: "us-west-2", label: "US West (Oregon) · us-west-2" },
  { value: "ap-east-1", label: "Asia Pacific (Hong Kong) · ap-east-1" },
  { value: "ap-northeast-1", label: "Asia Pacific (Tokyo) · ap-northeast-1" },
  { value: "ap-northeast-2", label: "Asia Pacific (Seoul) · ap-northeast-2" },
  { value: "ap-southeast-1", label: "Asia Pacific (Singapore) · ap-southeast-1" },
  { value: "ap-southeast-2", label: "Asia Pacific (Sydney) · ap-southeast-2" },
  { value: "ap-south-1", label: "Asia Pacific (Mumbai) · ap-south-1" },
  { value: "eu-central-1", label: "Europe (Frankfurt) · eu-central-1" },
  { value: "eu-west-1", label: "Europe (Ireland) · eu-west-1" },
  { value: "eu-west-2", label: "Europe (London) · eu-west-2" },
  { value: "eu-north-1", label: "Europe (Stockholm) · eu-north-1" },
  { value: "ca-central-1", label: "Canada (Central) · ca-central-1" },
  { value: "sa-east-1", label: "South America (São Paulo) · sa-east-1" },
];

type Props = {
  provider: "tencent" | "aws";
  onChange?: (accounts: CloudAccount[]) => void;
};

function CloudAccountsPanel({ provider, onChange }: Props) {
  const [accounts, setAccounts] = useState<CloudAccount[]>([]);
  const [loading, setLoading] = useState(false);
  const [saving, setSaving] = useState(false);
  const [editing, setEditing] = useState<CloudAccount | "new" | null>(null);
  const [form] = Form.useForm();

  const load = useCallback(async () => {
    try {
      setLoading(true);
      const res = await listCloudAccounts(provider);
      const items = res.data.items ?? [];
      setAccounts(items);
      onChange?.(items);
    } catch (err) {
      reportError(err, $t("加载云账号失败"));
    } finally {
      setLoading(false);
    }
  }, [provider, onChange]);

  useEffect(() => {
    void load();
  }, [load]);

  const openNew = () => {
    form.resetFields();
    form.setFieldsValue({
      provider,
      region: provider === "aws" ? "us-east-1" : "ap-guangzhou",
    });
    setEditing("new");
  };

  const openEdit = (a: CloudAccount) => {
    form.setFieldsValue({
      provider: a.provider,
      name: a.name,
      secret_id: "",
      secret_key: "",
      region: a.region,
      regions: a.regions,
      instance_type: a.instance_type,
      image_id: a.image_id,
      vpc_id: a.vpc_id,
      subnet_id: a.subnet_id,
      security_group_id: a.security_group_id,
      endpoint: a.endpoint,
      remark: a.remark,
    });
    setEditing(a);
  };

  const submit = async () => {
    const values = await form.validateFields();
    const payload: CloudAccountInput = {
      provider,
      name: values.name,
      secret_id: values.secret_id,
      secret_key: values.secret_key,
      region: values.region,
      regions: values.regions,
      instance_type: values.instance_type,
      image_id: values.image_id,
      vpc_id: values.vpc_id,
      subnet_id: values.subnet_id,
      security_group_id: values.security_group_id,
      endpoint: values.endpoint,
      remark: values.remark,
    };
    try {
      setSaving(true);
      if (editing === "new") {
        await createCloudAccount(payload);
      } else if (editing) {
        await updateCloudAccount(editing.id, payload);
      }
      message.success($t("账号已保存"));
      setEditing(null);
      await load();
    } catch (err) {
      reportError(err, $t("保存账号失败"));
    } finally {
      setSaving(false);
    }
  };

  const remove = async (a: CloudAccount) => {
    try {
      await deleteCloudAccount(a.id);
      message.success($t("账号已删除"));
      await load();
    } catch (err) {
      reportError(err, $t("删除账号失败"));
    }
  };

  const columns: ColumnsType<CloudAccount> = [
    { title: $t("账号名称"), dataIndex: "name", ellipsis: true },
    { title: $t("默认区域"), dataIndex: "region", render: (v) => v || "-" },
    { title: $t("实例规格"), dataIndex: "instance_type", render: (v) => v || "-" },
    {
      title: $t("凭证"),
      key: "creds",
      render: (_, r) =>
        r.configured ? <Tag color="success">{$t("凭证已设置")}</Tag> : <Tag>{$t("凭证未设置")}</Tag>,
    },
    {
      title: $t("操作"),
      key: "actions",
      width: 120,
      render: (_, r) => (
        <Space>
          <Button type="text" size="small" icon={<EditOutlined />} onClick={() => openEdit(r)} />
          <Popconfirm title={$t("确定删除账号 {0}?", r.name)} okText={$t("删除")} okButtonProps={{ danger: true }} cancelText={$t("取消")} onConfirm={() => void remove(r)}>
            <Button type="text" size="small" danger icon={<DeleteOutlined />} />
          </Popconfirm>
        </Space>
      ),
    },
  ];

  const isAWS = provider === "aws";
  const secretSet = editing !== "new" && editing !== null && Boolean(editing.secret_id || editing.has_secret_key);

  return (
    <Space direction="vertical" style={{ width: "100%" }} size={12}>
      <div className="toolbar-row">
        <Text type="secondary">
          {isAWS
            ? $t("可保存多个 AWS 账号。开通扫描节点或同步资产时,选择要用的账号。")
            : $t("可保存多个腾讯云账号。开通扫描节点时,选择要用的账号。")}
        </Text>
        <Button type="primary" icon={<PlusOutlined />} onClick={openNew}>
          {$t("添加账号")}
        </Button>
      </div>
      <Table
        dataSource={accounts}
        columns={columns}
        rowKey={(r) => String(r.id)}
        loading={loading}
        pagination={false}
        size="small"
        locale={{ emptyText: $t("还没有云账号") }}
      />
      <Modal
        title={editing === "new" ? $t("添加账号") : $t("编辑账号")}
        open={editing !== null}
        onCancel={() => setEditing(null)}
        onOk={() => void submit()}
        confirmLoading={saving}
        okText={$t("保存账号")}
        cancelText={$t("取消")}
        destroyOnHidden
        width="min(640px, calc(100vw - 32px))"
      >
        <Form form={form} layout="vertical" preserve={false}>
          <Form.Item name="name" label={$t("账号名称")} rules={[{ required: true, whitespace: true, message: $t("请输入账号名称") }, { max: 100, message: $t("不超过 100 个字符") }]}>
            <Input placeholder={isAWS ? $t("例如:AWS 生产账号") : $t("例如:腾讯云生产账号")} maxLength={100} />
          </Form.Item>
          <Form.Item
            name="secret_id"
            label={isAWS ? "Access Key ID" : "SecretId"}
            extra={secretSet ? $t("已设置,留空保持不变") : isAWS ? undefined : $t("建议使用具备 CVM 创建/销毁权限的子账号")}
            rules={editing === "new" ? [{ required: true, whitespace: true, message: $t("请填写凭证") }] : []}
          >
            <Input.Password autoComplete="new-password" placeholder={isAWS ? "AKIA..." : $t("腾讯云 API SecretId")} />
          </Form.Item>
          <Form.Item
            name="secret_key"
            label={isAWS ? "Secret Access Key" : "SecretKey"}
            extra={
              secretSet
                ? $t("已设置,留空保持不变")
                : isAWS
                  ? $t("开通节点需 EC2 RunInstances / TerminateInstances / DescribeInstances / CreateTags;仅同步资产时使用只读策略即可,见 README")
                  : $t("建议使用具备 CVM 创建/销毁权限的子账号")
            }
            rules={editing === "new" ? [{ required: true, whitespace: true, message: $t("请填写凭证") }] : []}
          >
            <Input.Password autoComplete="new-password" placeholder={isAWS ? undefined : $t("腾讯云 API SecretKey")} />
          </Form.Item>
          <Form.Item name="region" label={$t("默认区域")} extra={$t("开通节点时若未另行指定,则使用此区域")}>
            <Input placeholder={isAWS ? "us-east-1" : "ap-guangzhou"} />
          </Form.Item>
          {isAWS && (
            <Form.Item name="regions" label={$t("同步区域")} extra={$t("逗号分隔,同步时逐个区域调用 DescribeInstances / DescribeAddresses")}>
              <Input placeholder="us-east-1,ap-northeast-1" />
            </Form.Item>
          )}
          <Collapse
            ghost
            items={[{
              key: "advanced",
              label: $t("高级选项(可选)"),
              children: (
                <>
                  <Form.Item name="instance_type" label={$t("实例规格")} extra={$t("留空则按所选主机规则自动匹配可售规格")}>
                    <Input placeholder={isAWS ? "t3.medium" : "S5.MEDIUM4"} />
                  </Form.Item>
                  <Form.Item name="image_id" label={isAWS ? $t("AMI ID") : $t("镜像 ID")} extra={$t("留空则自动选择可用的 Ubuntu 镜像")}>
                    <Input placeholder={isAWS ? "ami-xxxxxxxx" : "img-l8ogq96v"} />
                  </Form.Item>
                  {!isAWS && (
                    <Form.Item name="vpc_id" label="VPC ID">
                      <Input placeholder={$t("vpc-xxxxxx(可选)")} />
                    </Form.Item>
                  )}
                  {isAWS && (
                    <Form.Item name="subnet_id" label={$t("子网 ID")}>
                      <Input placeholder={$t("subnet-xxxxxx(可选)")} />
                    </Form.Item>
                  )}
                  <Form.Item name="security_group_id" label={$t("安全组 ID")}>
                    <Input placeholder={$t("sg-xxxxxx(可选)")} />
                  </Form.Item>
                </>
              ),
            }]}
          />
          {isAWS && (
            <Form.Item name="endpoint" label={$t("自定义 Endpoint")} extra={$t("仅用于测试环境(如 LocalStack / moto),http 只允许 localhost")}>
              <Input placeholder={$t("留空使用 AWS 官方端点")} />
            </Form.Item>
          )}
          <Form.Item name="remark" label={$t("备注")} rules={[{ max: 500, message: $t("不超过 500 个字符") }]}>
            <Input.TextArea rows={2} maxLength={500} showCount />
          </Form.Item>
        </Form>
      </Modal>
    </Space>
  );
}

export default CloudAccountsPanel;
