# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.1-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> A next-generation full-network attack surface analysis platform, providing globally distributed regional mapping, API interface analysis, sensitive information analysis, and automated vulnerability exploitation.


---

- [简体中文](README-zh-CN.md)
- [繁體中文](README-zh-TW.md)
- [English](README.md)
- [조선어](README-ko-KP.md)

## Introduction

NextAssets is an automated asset discovery and management platform for cybersecurity practitioners and internet intelligence analysts. It supports multi-dimensional cyberspace mapping and asset management, covering core information such as domains, IPs, and ports.
The platform provides HTTP/HTTPS scanning, security scanning, vulnerability scanning, component and fingerprint identification, automated Fuzzing, JavaScript security analysis, and SSL certificate analysis, enabling efficient cyberspace mapping and threat correlation analysis.

Collected scan results are automatically cleaned and deduplicated, and the system supports automated monitoring of SRC (Security Response Center) programs.

> PS: If this project looks familiar, you are right — any resemblance is purely coincidental.

An earlier version was written in Python, and it was pretty rough: https://github.com/Gh0xE9/NextAssets

The project has since evolved into a SaaS edition. We provide authorized asset mapping; for details, email `contact@nextassets.example` with the note **[测绘申请] XXX单位外部攻击面测绘**. Some screenshots are shown below.

![](./docs/screen.jpg)

![](./docs/index.jpg)

![](./docs/assets.jpg)

## Screenshots

These screenshots are from the current version of this repository running in a local demo environment: every scan target is a service started on the same machine, and the AWS data comes from a local moto mock endpoint, not a real cloud account. The UI language defaults to English and can be switched between English and 中文 in the top-right corner.

| | |
| --- | --- |
| ![Sign-in page](./docs/images/en/ui/01-login.png) | ![Dashboard](./docs/images/en/ui/02-dashboard.png) |
| Sign-in page | Dashboard |
| ![Asset Center](./docs/images/en/ui/03-assets.png) | ![Asset detail](./docs/images/en/ui/04-asset-detail.png) |
| Asset Center | Asset detail |
| ![Task detail and findings](./docs/images/en/ui/05-task-detail.png) | ![Scheduled rescans and change history](./docs/images/en/ui/06-project-monitor.png) |
| Task detail and findings | Scheduled rescans and change history |
| ![Scanner nodes](./docs/images/en/ui/07-nodes.png) | ![Notification settings (with notification language)](./docs/images/en/ui/08-notify-settings.png) |
| Scanner nodes | Notification settings (with notification language) |
| ![AWS asset sync](./docs/images/en/ui/09-aws-settings.png) | ![Synced AWS assets](./docs/images/en/ui/10-aws-assets.png) |
| AWS asset sync | Synced AWS assets |
| ![Switching the UI language](./docs/images/en/ui/11-language-switch.png) |  |
| Switching the UI language |  |

## Product lifecycle

The diagram below is the current product loop: create a project, attach scanner nodes, dispatch a scan, control it (pause, resume from a checkpoint, retry), file the results, watch for changes, notify, and export. AWS sync is an optional way to add EC2 instances and Elastic IPs to the same inventory.

![NextAssets lifecycle flowchart](./docs/images/en/lifecycle/flow.svg)

Every screenshot in this section is from the English UI of a local demo. Scan targets were services started on the same machine. AWS screenshots used a local moto mock endpoint, not a real cloud account.

### 1. Sign in

The interface defaults to English. You can still switch to 中文 from the control in the corner. In the English UI the product name is **NextAssets**.

![Sign-in page](./docs/images/en/ui/01-login.png)

### 2. Create a project

A project is the container for tasks, assets, monitoring, and exports.

![Create a project](./docs/images/en/lite-deploy/15-project-create.png)

![Dashboard](./docs/images/en/ui/02-dashboard.png)

### 3. Configure scanner nodes

Register a node, copy the connect info, and wait until the scanner is online.

![Create a scanner node](./docs/images/en/lite-deploy/10-node-create.png)

![Node connect information](./docs/images/en/lite-deploy/11-node-connect-info.png)

![Node online](./docs/images/en/ui/07-nodes.png)

### 4–5. Set targets, parameters, and dispatch the scan

Enter authorized targets, choose engines and parameters, then confirm dispatch. Work is queued to online nodes.

![Task targets](./docs/images/en/lite-deploy/16-task-targets.png)

![Scan parameters](./docs/images/en/lite-deploy/17-task-params.png)

![Confirm dispatch](./docs/images/en/lite-deploy/18-task-confirm.png)

![Project tasks](./docs/images/en/lite-deploy/19-project-tasks.png)

### 6. Run, pause, resume, checkpoint, and retry

A running task can be paused and later resumed from a checkpoint. The task detail view shows progress and how many targets have already been checkpointed. Failed work can be retried, and System Settings → Default scan parameters controls automatic retries, backoff, and auto-resume after an interruption.

![Task detail while running](./docs/images/en/ui/05-task-detail.png)

![A running scan with Pause and a checkpoint count](./docs/images/en/lifecycle/06-pause-resume.png)

![Task paused, ready to resume from the checkpoint](./docs/images/en/lifecycle/06-paused.png)

![Automatic retry and auto-resume settings](./docs/images/en/lifecycle/06-retry.png)

### 7. Assets and findings

Ports, services, fingerprints, certificates, and findings are deduplicated into the project inventory.

![Asset Center](./docs/images/en/ui/03-assets.png)

![Asset detail](./docs/images/en/ui/04-asset-detail.png)

### 8–9. Change monitoring and notifications

Schedule rescans on a project, review change history, and send notifications when the surface moves. The notification language is set under System Settings → Notifications.

![Scheduled rescans and change history](./docs/images/en/ui/06-project-monitor.png)

![Notification settings](./docs/images/en/ui/08-notify-settings.png)

### 10. Export reports

Export the current project or task as Excel or PDF. The report language follows the UI language.

![Export menu](./docs/images/en/lifecycle/10-export-menu.png)

![After exporting a report](./docs/images/en/lifecycle/10-export-done.png)

### AWS asset sync (optional)

You can also sync AWS EC2 instances and Elastic IPs into the same project. The screenshots below used a local mock endpoint, not a real account.

![AWS asset sync settings](./docs/images/en/ui/09-aws-settings.png)

![Synced AWS assets](./docs/images/en/ui/10-aws-assets.png)


## Features

### Scanning Engines

- **Dual-engine distributed scanning**: the in-house NextAssets mapping engine (port scanning / service identification / web probing / website screenshots / GeoIP-ASN attribution) + an embedded fscan engine (POC scanning / brute forcing / fingerprinting / API route extraction / sensitive-info extraction & crawling), freely selectable per task
- **Target slicing**: large CIDRs (/24+) and multi-target lists are expanded and round-robin sliced across all online nodes — multi-engine, multi-task parallel scanning
- **Unlimited task duration**: tasks run with no time limit by default until completion or manual cancellation; live progress and per-event logs (open ports / services / weak credentials / POC hits) stream back in real time

### Distributed Architecture

- **Multi-cloud elastic nodes**: provision global elastic compute nodes on Tencent Cloud / Alibaba Cloud / AWS and more; cloud-init installs the scanner automatically and nodes register themselves on boot
- **Message-driven**: NATS JetStream persistent task queues, node registration / heartbeats / token auth, automatic reconnection and task redelivery on interruption
- **Adjustable concurrency**: per-node concurrent task count is configurable — multiple tasks and engines run without blocking each other

### Data & Visualization

- **Asset management**: project → task → asset pipeline; assets auto-deduplicated across tasks (hash aggregation) with source-task tags and full CRUD
- **Vulnerability store**: weak credentials, unauthorized access and POC hits are stored automatically, risk-rated and traceable to their tasks
- **DSL search**: exact and combined queries over `ip` / `domain` / `port` / `hash` / `country` and more
- **Visualization**: site relation graph (task-asset force-directed graph), daily discovery trends, asset distribution stats
- **Full logs**: scan process logs are persisted line-by-line to the database and fully reviewable in task details

### Deployment & Operations

- **Out of the box**: `docker compose up -d` boots PostgreSQL / Redis / NATS / platform with automatic DB migration and zero config files
- **Visual configuration**: Tencent Cloud credentials, public NATS address, scanner image, default scan parameters — all stored in the database and editable in the web UI
- **Screenshot evidence**: web assets are automatically screenshotted and archived
- **English and Chinese UI**: the whole frontend is available in English and Simplified Chinese, defaults to English, and can be switched from the header or the sign-in page; backend, scanner and startup logs are in English; exported reports follow the UI language and the notification language is set under System Settings → Notifications
- **AWS asset source**: read-only sync of EC2 instances and Elastic IPs into the Asset Center with the official AWS SDK for Go v2; credentials are encrypted at rest (see "AWS asset source" below)

> Asset polling usage — use the command-line version first, it works better than the built-in one

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d example.com,blog.example.com --brute -t 64 -g "演示站点"
```


## Lite Deployment

Step-by-step deployment of the current version (platform + distributed scanner nodes, all images built locally). Every screenshot comes from a real deployment on Debian 13 with Docker 26.1 and Compose 2.26, with the terminal and browser on the same desktop. Passwords, tokens and the account seed are redacted in the screenshots.

### 0. Prerequisites

- A Linux host with Docker and the Compose v2 plugin (`docker compose version` prints a version), `git` and `openssl`.
- Ports: web `18080` (every API requires login); NATS `14222` (bound to `127.0.0.1` by default, only exposed when remote nodes connect).
- Building the images needs access to npm and the Go module proxy; set `NPM_REGISTRY` / `GOPROXY` in `.env` to use mirrors (see the end of `.env.example`).

![Prerequisites](./docs/images/en/lite-deploy/01-prerequisites.png)

### 1. Clone

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
```

![Clone](./docs/images/en/lite-deploy/02-clone.png)

> The screenshot clones from an internal mirror whose content matches the GitHub repository once synced.

### 2. Configure `.env`

```bash
cp .env.example .env
# replace the four infrastructure passwords with long random strings
for k in POSTGRES_PASSWORD REDIS_PASSWORD NATS_TOKEN NATS_SYS_PASSWORD; do
  sed -i "s/^$k=.*/$k=$(openssl rand -hex 24)/" .env
done
# account key for per-node NATS auth (auth callout): line 1 is the seed (SA...), line 2 the public key (A...)
docker run --rm natsio/nats-box nk -gen account -pubout > /tmp/nk.txt
sed -i "s/^NATS_CALLOUT_SEED=.*/NATS_CALLOUT_SEED=$(sed -n 1p /tmp/nk.txt)/; s/^NATS_CALLOUT_ISSUER=.*/NATS_CALLOUT_ISSUER=$(sed -n 2p /tmp/nk.txt)/" .env
rm -f /tmp/nk.txt
# master key that encrypts cloud credentials, the AI key and notification webhooks (back it up; without it saved secrets cannot be decrypted)
sed -i "s/^SECRET_KEY=.*/SECRET_KEY=$(openssl rand -hex 32)/" .env
```

![Configure .env](./docs/images/en/lite-deploy/03-env.png)

| Variable | Purpose |
| --- | --- |
| `POSTGRES_PASSWORD` / `REDIS_PASSWORD` | Database and Redis passwords, required |
| `NATS_TOKEN` | Password the platform itself uses for NATS (NATS user `platform`), required |
| `NATS_SYS_PASSWORD` | NATS system account password, used to disconnect a node when it is deleted or its token is reset, required |
| `NATS_CALLOUT_SEED` / `NATS_CALLOUT_ISSUER` | Signing key for per-node credentials, required. With Go installed you can also run `cd backend && go run . gen-nats-key` |
| `ADMIN_USER` / `ADMIN_PASSWORD` | Admin account. If `ADMIN_PASSWORD` is empty a random password is generated on first start and must be changed at first login |
| `SECRET_KEY` | Master key for encrypting sensitive settings, recommended |
| `WEB_BIND` / `WEB_PORT` | Web listener, default `0.0.0.0:18080`; use `127.0.0.1` for local-only access |
| `NATS_BIND` / `NATS_PORT` | NATS listener, default `127.0.0.1:14222` |
| `SCANNER_NODE_ID` / `SCANNER_NODE_TOKEN` | Credentials of the local scanner node, filled in at step 6 |

### 3. Build the images

All images are built locally from source (`nextassets-platform` contains the frontend and backend, `nextassets-scanner` is the scanner node); no prebuilt Docker Hub images are needed.

```bash
docker compose --profile agent build
docker images | grep nextassets
```

![Build images](./docs/images/en/lite-deploy/04-build-images.png)

### 4. Start

```bash
docker compose up -d
docker compose ps
```

The platform consists of 4 services: PostgreSQL 16, Redis 7, NATS 2 (JetStream + per-node auth) and the platform backend. Tables and migrations are created automatically on first start.

![Start](./docs/images/en/lite-deploy/05-compose-up.png)

### 5. First login and password change

With `ADMIN_PASSWORD` empty, the initial password is printed only in the backend log of the first start:

```bash
docker compose logs backend | grep -A2 "admin account initialized"
```

![Initial password in the log](./docs/images/en/lite-deploy/06-admin-password-log.png)

Open `http://<server IP>:18080` and sign in as `admin` with the initial password:

![Login](./docs/images/en/lite-deploy/07-login.png)

After signing in with the generated password, a "Change admin password" dialog is forced before anything else can be used:

![Forced password change](./docs/images/en/lite-deploy/08-force-change-password.png)

![Dashboard](./docs/images/en/lite-deploy/09-dashboard.png)

### 6. Add and connect a scanner node

1. On the "Nodes" page click "Add node", enter a name and click "Create and generate connect command":

   ![Add node](./docs/images/en/lite-deploy/10-node-create.png)

2. The dialog shows the node ID, the node token and the start command. **The token is shown only once**; the platform stores only its hash, and a lost token can be reset from the node actions. Each node uses its own NATS credentials (user `node-<ID>`, password = node token) and can only access its own task, result, heartbeat and cancel subjects; deleting a node or resetting its token disconnects it immediately.

   ![Connect info](./docs/images/en/lite-deploy/11-node-connect-info.png)

3. **Local node** (same machine as the platform, over the compose network): put the node ID and token into `.env` and start the `scanner` service.

   ```bash
   # .env
   SCANNER_NODE_ID=<node ID from the dialog>
   SCANNER_NODE_TOKEN=<token from the dialog>

   docker compose --profile agent up -d scanner
   docker compose logs scanner | tail
   ```

   The node is connected once the log shows it connected to NATS and subscribed to `scan.tasks.<ID>`:

   ![Start the local node](./docs/images/en/lite-deploy/12-scanner-up.png)

   Back on the "Nodes" page the node is "Online":

   ![Node online](./docs/images/en/lite-deploy/13-node-online.png)

4. **Remote nodes** (other machines): set the node connect address under "System Settings → Scanner nodes" (for example `nats://<platform public IP>:14222`), change `NATS_BIND` to `0.0.0.0` in `.env`, run `docker compose up -d nats`, and allow only the scanner IPs in your firewall. Then run the "Docker" or "Binary" start command from the dialog on the scanning machine.

**GeoLite2 note**: due to the MaxMind EULA, GeoLite2-City.mmdb / GeoLite2-ASN.mmdb are not distributed with this repository. For ASN and geolocation data, download them yourself and place them in `./scanner/mmdb/` (mounted read-only at `/app/mmdb` in the scanner container); scanning works without them.

### 7. First project and scan

> Only scan targets you own or are authorized to test. The demo target below is a temporary nginx container on the compose network.

```bash
docker run -d --name demo-web --network nextassets_default nginx:alpine
docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' demo-web
```

![Demo target](./docs/images/en/lite-deploy/14-demo-target.png)

1. "Projects" → "New project":

   ![New project](./docs/images/en/lite-deploy/15-project-create.png)

2. Open the project and click "Create task". Step 1: paste targets (IPs, CIDRs, domains and URLs can be mixed and are detected automatically):

   ![Targets](./docs/images/en/lite-deploy/16-task-targets.png)

3. Step 2: engine and parameters — port preset, concurrency, timeout; the NextAssets engine can also take screenshots, run directory probing (small built-in wordlist, rate limited) and a same-origin crawler:

   ![Parameters](./docs/images/en/lite-deploy/17-task-params.png)

4. Step 3: review the summary and click "Dispatch":

   ![Confirm](./docs/images/en/lite-deploy/18-task-confirm.png)

5. When the task finishes, results are available on the project, task detail and asset detail pages. Tasks can be paused, resumed from checkpoint and retried automatically on failure; the project page can export Excel / PDF reports, and its "Monitoring & changes" tab enables scheduled rescans with DingTalk / Feishu / WeCom / Webhook notifications.

   ![Project tasks](./docs/images/en/lite-deploy/19-project-tasks.png)

   ![Task detail](./docs/images/en/lite-deploy/20-task-detail.png)

   ![Asset detail](./docs/images/en/lite-deploy/21-asset-detail.png)

### 8. Troubleshooting

```bash
docker compose --profile agent ps -a                      # service status
docker compose exec -T backend wget -qO- http://nats:8222/healthz
docker compose logs --tail 50 backend                     # platform log
docker compose logs --tail 50 scanner                     # node log
```

![Troubleshooting](./docs/images/en/lite-deploy/22-troubleshooting.png)

- **`docker compose` says a variable must be set in `.env`**: that variable is empty; go back to step 2.
- **`backend` keeps restarting with `Redis connection failed: … i/o timeout` (or a NATS timeout)**: containers cannot reach each other, usually because the host firewall blocks forwarding on the Docker bridge. Check `iptables -S FORWARD` (and `iptables-legacy -S FORWARD`) for a default DROP policy, allow forwarding for the Docker bridges (`br-*`) and restart.
- **The build fails at `pnpm install` with `ERR_PNPM_LOCKFILE_CONFIG_MISMATCH`**: the checkout is outdated; `git pull` and rebuild.
- **A node stays "Not connected"**: check `docker compose logs scanner`. `Authorization Violation` means the ID or token is wrong (the token is shown once; reset it from the node actions, update `.env` and run `docker compose --profile agent up -d scanner`). For remote nodes also check the connect address, `NATS_BIND` and the firewall.
- **Lost the initial password**: it appears only once in the log of the first initialization. If there is no data yet, `docker compose down -v` removes the volumes and `up -d` initializes again (this deletes all data).
- **PDF reports fail**: the platform image ships a CJK font; when running a self-built binary, install a TrueType CJK font such as `wqy-zenhei` or point `NEXTASSETS_PDF_FONT` to a `.ttf` / `.ttc` file.
- **Upgrade**: `git pull && docker compose --profile agent build && docker compose --profile agent up -d`.

**Business settings live in the `system_settings` table and are edited on the "System Settings" page**: default scan parameters, failure retry and interrupted-task resume, notification channels, scanner image and node connect address (`platform.public_nats_url`), Tencent Cloud credentials, AWS credentials, the AI assistant endpoint and the notification language. Secrets are write-only and are encrypted at rest when `SECRET_KEY` is set.

### AWS asset source (EC2 / Elastic IP)

The platform can import EC2 instances and Elastic IPs from an AWS account as assets. It uses the official AWS SDK for Go v2 and only calls the read-only APIs `ec2:DescribeInstances`, `ec2:DescribeAddresses` and `ec2:DescribeRegions`.

1. Create a dedicated IAM user with only this minimal policy (these Describe actions do not support resource-level permissions, so `Resource` must be `*`):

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

2. Under System Settings → AWS, enter the Access Key ID, the Secret Access Key and the regions to sync (comma-separated, e.g. `us-east-1,ap-northeast-1`). Both keys are write-only and are stored AES-GCM encrypted when `SECRET_KEY` is set; only the keys saved here are used, never environment variables or `~/.aws` on the platform host.
3. Click Test connection, optionally pick a project, then Sync now. Running instances and associated Elastic IPs are online; stopped instances and unassociated Elastic IPs are offline. An IP that is also found by a scan is merged into the same asset, tagged `aws`, `ec2`/`eip` and the region.

![AWS asset sync](./docs/images/en/ui/09-aws-settings.png)

Importing does not scan anything; only scan addresses you own or are authorized to test. API, import rules and tests: [docs/aws.md](docs/aws.md).

## Local Development

- Backend: Go 1.27.4+, `go run .` (requires a reachable PostgreSQL / Redis / NATS).
- Frontend: pnpm 12 + Node 22, `pnpm install && pnpm dev`; the `pnpm build` output is embedded into the Go binary (`dict/`) when packaging.

## Architecture

The system consists of two major parts: the **platform** (a single Go backend with an embedded frontend, handling situation aggregation and task dispatch) and the **scanner** (a distributed probe agent).

![image-20250709001409876](./docs/image-20250709001409876.png)

- Platform: web UI, asset management, syntax search, and system settings; all business configuration is stored in the database. Tasks are dispatched to scanner nodes and results collected via NATS (JetStream).
- Scanner: started in `nextassets_scanner agent` mode, connects to NATS to receive tasks, with a dual-engine design — the in-house `nextassets` engine (port scanning / HTTP probing / screenshots / GeoIP) plus the embedded `fscan` SDK engine (weak passwords / POC / service identification).
- Node management: scanner nodes are managed centrally in the web UI, with one-click Tencent Cloud CVM elastic node provisioning / destruction.
- Task model: a project → task hierarchy, with assets automatically deduplicated across tasks while keeping their source-task tags.

The scanner runs independently and can be deployed in a distributed fashion across different machines, as long as it can reach the platform's NATS address.

My own scanning setup: three VPS each from providers such as Amazon and Vultr, with nodes in Japan, the United States, Singapore, as well as Hong Kong, China and Taiwan, China. Scan tasks are launched from these nodes and the data is aggregated back to a single server.

## Syntax Guide

There is a search box on the homepage; enter the corresponding syntax to search for assets.

> Search

![image-20250713162049187](./docs/image-20250713162049187.png)

- Syntax details

```bash
ip	Query asset IP	ip="116.62.191.10"
ip.port	Port (context.ports)	Supports IN, =, !=
domain	Domain name	domain="example.com"
hash	Asset hash	hash="c4ca4238a0b923820dcc509a6f75849b"
country	Country	country="cn"
province	Province	province="福建"
create_time	Creation time	create_time>="1989-01-01"
update_time	Update time	update_time>="1989-01-01"
```

## Data Display

> The screenshots in this section are from the SaaS edition and show its Chinese UI. For the current open-source UI in English see [Screenshots](#screenshots).

> Situation dashboard

![image-20250713164642611](./docs/image-20250713164642611.png)

> Data display

![image-20250714132631395](./docs/image-20250714132631395.png)

![image-20250714132617620](./docs/image-20250714132617620.png)

![image-20250714132525069](./docs/image-20250714132525069.png)

![image-20250714131828920](./docs/image-20250714131828920.png)

![image-20250713160959980](./docs/image-20250713160959980.png)

> Sensitive information identification

![image-20250713164757443](./docs/image-20250713164757443.png)

> Site screenshots

![image-20250713164829394](./docs/image-20250713164829394.png)

> Asset summary and organization

![image-20250713164940913](./docs/image-20250713164940913.png)

> Risk path identification

![image-20250713164838437](./docs/image-20250713164838437.png)

Not uploading any more images — masking them is exhausting.

## Paper References

> Thanks to all the experts for the papers. After reading them I realized I understood nothing, but I still forced myself to write this anyway — hence all the bugs.

- CHEN Qing, LI Han, DU Yuejin, ZHANG Yirong, . Practice and thinking of cyberspace surveying and mapping technology[J]. Information and Communications Technology and Policy, 2021, 47(8): 30-38.
- 周杨,徐青,罗向阳,刘粉林,张龙,胡校飞.网络空间测绘的概念及其技术体系的研究[J].计算机科学,2018,45(5):1-7.
- 王宸东,郭渊博,甄帅辉,杨威超.网络资产探测技术研究[J].计算机科学,2018,45(12):24-31.
- 绿盟科技《网络空间地图测绘理论体系白皮书》https://www.shujiaowang.cn/uploads/20230702/db8df40f3c9a663ddd9ff1e203489940.pdf
- [ 全球网络空间测绘地图研究综述](https://jcs.iie.ac.cn/ch/reader/view_reference.aspx?pcid=5B3AB970F71A803DEACDC0559115BFCF0A068CD97DD29835&cid=8240383F08CE46C8B05036380D75B607&jid=09F0A586465924BAA255CE91FDD7C7DF&aid=E21E6737789C2A772C2343BD4521F616&yid=B6351343F4791CA3&vid=2B25C5E62F83A049&iid=94C357A881DFC066&sid=CA4FD0336C81A37A&eid=B31275AF3241DB2D)[J].微型机与应用

## Legal && Disclaimer

If you download, install, use, or modify this tool and its related code, you indicate that you trust this tool. We assume no liability for any form of loss or damage caused to yourself or to others while using this tool. If you engage in any illegal conduct in the course of using it, you bear the corresponding consequences yourself, and we will not bear any legal or joint liability. Please read carefully and fully understand every clause, especially those that exempt or limit liability, and choose whether to accept them. Unless you have read and accepted all the clauses of this agreement, you are not entitled to download, install, or use this tool; your downloading, installation, or use is deemed to mean that you have read and agreed to be bound by the above. This is not flame-bait, not paid posting, not irony; it is merely a personal opinion, lawful and constitutional, carrying no derivative meaning and representing no other group or individual, with no metaphors, hints, irony, provocation, or attempts to ride on trends. The author's family is harmonious and healthy; the author has no mental or psychological illness, has normal intelligence, and has completed the full nine-year compulsory education. The views and statements here represent only the author's own shallow personal opinion; they are not professional academic content but personal understanding, and parts of them are mere speculation that do not reflect actual circumstances; they are unrelated to any group the author belongs to, to parents or relatives, or to the country, province, city, or region. Different views are welcome in polite discussion and correction. This statement contains no discrimination against any group and no intent to provoke opposition. The author's cognitive range is shallow, there is no professional team, and the content is personal in nature; any misunderstanding or ambiguity is welcome to be pointed out. Questions are welcome via private message, and the author will try to reply to each one; a missing reply may simply be an overlooked slip. The font used is a free, open-source font and involves no malicious infringement; if quotations or adaptations of others' views appear in the comments, the author will try to indicate the source; if infringement is claimed, please demonstrate the connection and the author will handle it promptly. The author's expressive ability is average; if the wording is overly irritating, it is by no means malicious contempt toward any person, group, organization, or community. Opinions of other commenters do not represent the author's views or intentions; if a liked piece of content is not to your approval, it was a slip of the hand, not a deliberate attack on you or your group, organization, or community. The author's mind wanders freely and often departs from common sense; any ambiguity is welcome to be corrected. The author is an Earthling, loves Earth's culture and civilization, strictly abides by the laws and regulations of the region, and has absolutely no anti-human tendencies; the author promises never to have sent Earth's coordinates to the Three-Body civilization, nor to have disclosed information about Earth to any extraterrestrial, extra-dimensional, parallel-universe, or other-universe civilization. The author's gender is male; the author respects men, women, and other sexual minorities, firmly supports gender equality, and the order of the words "men" and "women" implies no priority. The author respects human rights, does not discriminate by race, and does not engage in regional prejudice. The author's wording leans toward internet colloquialism, is entirely without malice, and has no intention of turning serious topics into entertainment. The author promises to love animals, plants, and microorganisms that are beneficial or harmless to the human body and the natural environment; if a person is compared to an animal, plant, or microorganism, it is only a colloquial joke, with no intent to trample human personality, dignity, or human rights, and no intent to discriminate against that animal, plant, or microorganism. The author's quality is average, and the published content carries no professionalism and is for reference only. The author takes full responsibility for the content published. If you dislike it, feel free to block.
.
