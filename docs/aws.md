# AWS asset source (EC2 / Elastic IP)

NextAssets can import EC2 instances and Elastic IPs from your AWS account into the Asset Center. It uses the official AWS SDK for Go v2 and only calls read-only APIs:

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

System Settings → **AWS**:

| Setting | Key | Notes |
| --- | --- | --- |
| Access Key ID | `aws.access_key_id` | write-only; the API returns a masked value |
| Secret Access Key | `aws.secret_access_key` | write-only; encrypted at rest |
| Regions to sync | `aws.regions` | comma-separated, default `us-east-1` |
| Include private IPs | `aws.include_private` | import instances without a public IP using their private IP |
| Custom endpoint | `aws.endpoint` | testing only (LocalStack / moto); `http` is accepted only for localhost |

Both keys are stored AES-GCM encrypted when `NEXTASSETS_SECRET_KEY` is set (it is in the Lite deployment). Without it they are stored in plaintext and the platform logs a warning at startup. Only the keys saved in settings are used; environment variables and `~/.aws` files on the platform host are ignored.

Click **Test connection**, optionally pick a project, then **Sync now**. The same can be done from the API:

```bash
curl -b cookies.txt -X POST http://127.0.0.1:18080/api/v1/cloud/aws/test
curl -b cookies.txt -X POST -H 'Content-Type: application/json' \
  -d '{"project_id": 2}' http://127.0.0.1:18080/api/v1/cloud/aws/sync
```

## What gets imported

- One asset per address. The asset hash uses the same `ip|domain` key as scan results, so a later scan of the same IP enriches the same asset instead of creating a duplicate.
- Tags: `aws`, `ec2` or `eip`, the region, and `private` for private-IP imports. Existing tags are kept.
- Status: running instances and associated Elastic IPs are online; stopped instances and unassociated Elastic IPs are offline.
- Terminated and shutting-down instances are skipped. An instance whose public IP is an Elastic IP appears once, as `ec2`, with the allocation ID attached.
- The AWS metadata is stored under `aws` in the asset context; existing scan results in the context are preserved.

Importing does not scan anything. Only scan addresses you own or are authorized to test.

## Tests

`backend/biz/cloudaws` has unit tests against a mocked EC2 client and against a local fake EC2 endpoint that exercises the real SDK client (SigV4 signing, query protocol, pagination). They use dummy credentials and never contact AWS:

```bash
cd backend && go test ./biz/cloudaws/
```

For an end-to-end check without an AWS account you can run the open-source [moto](https://github.com/getmoto/moto) server on `127.0.0.1:4566`, seed it with boto3 using dummy keys, and set `aws.endpoint` to `http://127.0.0.1:4566`.
