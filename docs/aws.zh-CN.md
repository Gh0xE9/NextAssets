# AWS 资产源(EC2 / 弹性 IP)

NextAssets 可以把 AWS 账号中的 EC2 实例和弹性 IP 导入资产中心。实现使用官方 AWS SDK for Go v2,只调用只读接口:

| 接口 | 用途 |
| --- | --- |
| `ec2:DescribeRegions` | 「测试连接」按钮 |
| `ec2:DescribeInstances` | 实例(公网 IPv4、公网 DNS、Name 标签、状态、规格、VPC) |
| `ec2:DescribeAddresses` | 弹性 IP,含未绑定的 |

## 最小 IAM 权限策略

建议单独创建 IAM 用户,只授予下面这条策略。这几个 Describe 操作不支持资源级权限,`Resource` 只能写 `*`。

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "NextAssetsReadOnlyEC2",
      "Effect": "Allow",
      "Action": [
        "ec2:DescribeInstances",
        "ec2:DescribeAddresses",
        "ec2:DescribeRegions"
      ],
      "Resource": "*"
    }
  ]
}
```

## 配置

系统设置 → **AWS**:

| 配置 | 键 | 说明 |
| --- | --- | --- |
| Access Key ID | `aws.access_key_id` | 只写不读,接口只返回打码值 |
| Secret Access Key | `aws.secret_access_key` | 只写不读,加密存储 |
| 同步区域 | `aws.regions` | 逗号分隔,默认 `us-east-1` |
| 包含私有 IP | `aws.include_private` | 没有公网 IP 的实例按私有 IP 导入 |
| 自定义 Endpoint | `aws.endpoint` | 仅用于测试(LocalStack / moto);`http` 只允许 localhost |

设置了 `NEXTASSETS_SECRET_KEY` 时(Lite 部署默认生成),两个密钥以 AES-GCM 加密入库;未设置时明文存储,平台启动时会打印警告。平台只使用设置里保存的密钥,不读取宿主机的环境变量和 `~/.aws` 文件。

点「测试连接」,可选一个项目,再点「立即同步」。也可以直接调用接口:

```bash
curl -b cookies.txt -X POST http://127.0.0.1:18080/api/v1/cloud/aws/test
curl -b cookies.txt -X POST -H 'Content-Type: application/json' \
  -d '{"project_id": 2}' http://127.0.0.1:18080/api/v1/cloud/aws/sync
```

## 导入规则

- 每个地址一条资产。资产 hash 与扫描结果同样按 `ip|domain` 计算,之后扫描同一 IP 会补充到同一条资产,不会重复。
- 标签:`aws`、`ec2` 或 `eip`、区域,按私有 IP 导入的加 `private`。原有标签保留。
- 状态:运行中的实例和已绑定的弹性 IP 记为在线;已停止的实例和未绑定的弹性 IP 记为离线。
- 已终止和正在终止的实例跳过。公网 IP 是弹性 IP 的实例只出现一次(`ec2`),并附带分配 ID。
- AWS 元数据存放在资产 context 的 `aws` 字段,context 里已有的扫描结果保留。

导入本身不发起任何扫描。只扫描你拥有或已获授权测试的地址。

## 测试

`backend/biz/cloudaws` 的单元测试分两类:mock EC2 客户端,以及在本机起一个假的 EC2 端点、驱动真实 SDK 客户端(SigV4 签名、Query 协议、分页)。全部使用假凭证,不访问 AWS:

```bash
cd backend && go test ./biz/cloudaws/
```

没有 AWS 账号时可以做端到端验证:在 `127.0.0.1:4566` 运行开源的 [moto](https://github.com/getmoto/moto) 服务,用 boto3 和假密钥写入测试数据,再把 `aws.endpoint` 设为 `http://127.0.0.1:4566`。
