# AWS asset source (EC2 / Elastic IP)

NextAssets can import EC2 instances and Elastic IPs from one or more named AWS accounts into the Asset Center. It uses the official AWS SDK for Go v2 and only calls read-only APIs:

| API | Purpose |
| --- | --- |
| `ec2:DescribeRegions` | "Test connection" button |
| `ec2:DescribeInstances` | instances (public IPv4, public DNS, Name tag, state, type, VPC) |
| `ec2:DescribeAddresses` | Elastic IPs, including unassociated ones |

## Minimal IAM policy

Create a dedicated IAM user (or an access key for a role you assume elsewhere) with only this policy. These Describe actions do not support resource-level permissions, so `Resource` must be `*`.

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

## Configure

System Settings → **AWS**: add one or more named accounts. Each account has its own credentials, default region, optional sync region list, instance type, AMI, subnet, security group and custom endpoint. A global switch, **Include private IPs**, still lives on the AWS settings tab.

| Field | Notes |
| --- | --- |
| Name | shown when you pick the account for asset sync or node dispatch |
| Access Key ID / Secret Access Key | write-only; the API returns a masked Access Key ID and never returns the secret |
| Default region | used when dispatching scanner nodes if you do not override the region |
| Regions to sync | comma-separated, default `us-east-1` (or the default region) |
| Instance type / AMI / subnet / security group | used when dispatching scanner nodes on this account; an AMI ID is required before AWS dispatch |
| Custom endpoint | testing only (LocalStack / moto); `http` is accepted only for localhost |

Credentials that were previously stored as the single `aws.access_key_id` / `aws.secret_access_key` settings are migrated once into a named account called `Default`. New accounts are stored in the `cloud_accounts` table. Both keys are stored AES-GCM encrypted when `NEXTASSETS_SECRET_KEY` is set (it is in the Lite deployment). Without it they are stored in plaintext and the platform logs a warning at startup. Only the keys saved on the selected account are used; environment variables and `~/.aws` files on the platform host are ignored. Updating or failing one account does not rewrite the others.

Select an account, click **Test connection**, optionally pick a project, then **Sync now**. The same can be done from the API with `account_id`:

```bash
curl -b cookies.txt -X POST -H 'Content-Type: application/json' \
  -d '{"account_id": 1}' http://127.0.0.1:18080/api/v1/cloud/aws/test
curl -b cookies.txt -X POST -H 'Content-Type: application/json' \
  -d '{"account_id": 1, "project_id": 2}' http://127.0.0.1:18080/api/v1/cloud/aws/sync
```

## What gets imported

- One asset per address. The asset hash uses the same `ip|domain` key as scan results, so a later scan of the same IP enriches the same asset instead of creating a duplicate.
- Tags: `aws`, `ec2` or `eip`, the region, and `private` for private-IP imports. Existing tags are kept.
- Status: running instances and associated Elastic IPs are online; stopped instances and unassociated Elastic IPs are offline.
- Terminated and shutting-down instances are skipped. An instance whose public IP is an Elastic IP appears once, as `ec2`, with the allocation ID attached.
- The AWS metadata is stored under `aws` in the asset context; existing scan results in the context are preserved.

Importing does not scan anything. Only scan addresses you own or are authorized to test.


## Scanner node dispatch

The same named AWS accounts can provision scanner nodes. On the Nodes → Cloud nodes tab, select one or more configured Tencent Cloud or AWS accounts, optionally override the region or instance type, and set the instance count per account. The platform starts an EC2 instance tagged `Name=nextassets-scanner`, installs the scanner with cloud-init, and the agent registers itself over NATS.

An account used for dispatch needs an AMI ID for the target region and at least this IAM policy (in addition to, or instead of, the read-only sync policy above). Tightening `Resource` on `RunInstances` / `TerminateInstances` / `CreateTags` to your AMI, subnet and instance ARNs is recommended in production:

```json
{
  "Version": "2012-10-17",
  "Statement": [
    {
      "Sid": "NextAssetsScannerNodes",
      "Effect": "Allow",
      "Action": [
        "ec2:RunInstances",
        "ec2:TerminateInstances",
        "ec2:DescribeInstances",
        "ec2:CreateTags"
      ],
      "Resource": "*"
    }
  ]
}
```

Only provision nodes in accounts you own. Tests in this repository use dummy keys against a mocked EC2 client or a local fake endpoint; they never call a real AWS account or create paid resources.

## Tests

`backend/biz/cloudaws` has unit tests against a mocked EC2 client and against a local fake EC2 endpoint that exercises the real SDK client (SigV4 signing, query protocol, pagination). They use dummy credentials and never contact AWS:

```bash
cd backend && go test ./biz/cloudaws/
```

For an end-to-end check without an AWS account you can run the open-source [moto](https://github.com/getmoto/moto) server on `127.0.0.1:4566`, seed it with boto3 using dummy keys, and set `aws.endpoint` to `http://127.0.0.1:4566`.
