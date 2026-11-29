# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.1-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> A next-generation full-network attack surface analysis platform, providing globally distributed regional mapping, API interface analysis, sensitive information analysis, and automated vulnerability exploitation.


---

- [简体中文](README.md)
- [繁體中文](README-zh-TW.md)
- [English](README-en-US.md)
- [조선어](README-ko-KP.md)

## Introduction

NextAssets is an automated asset discovery and management platform for cybersecurity practitioners and internet intelligence analysts. It supports multi-dimensional cyberspace mapping and asset management, covering core information such as domains, IPs, and ports.
The platform provides HTTP/HTTPS scanning, security scanning, vulnerability scanning, component and fingerprint identification, automated Fuzzing, JavaScript security analysis, and SSL certificate analysis, enabling efficient cyberspace mapping and threat correlation analysis.

Collected scan results are automatically cleaned and deduplicated, and the system supports automated monitoring of SRC (Security Response Center) programs.

> PS: If this project looks familiar, you are right — any resemblance is purely coincidental.

An earlier version was written in Python, and it was pretty rough: https://github.com/Gh0xE9/NextAssets

The project has since evolved into a SaaS edition. We provide authorized asset mapping; for details, email `contact@nextassets.example` with the note **[测绘申请] XXX单位外部攻击面测绘**. Some screenshots are shown below.

![](./docs/images/screen.jpg)

![](./docs/images/index.jpg)

![](./docs/images/assets.jpg)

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

> Asset polling usage — use the command-line version first, it works better than the built-in one

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d example.com,blog.example.com --brute -t 64 -g "演示站点"
```

![](./docs/images/muzumi.png)

**⚠ Important: the following is the deployment guide for the offline / self-hosted version of this repository**

## Quick Start

All you need is Docker (with the Compose plugin) — no `.env`, no config files:

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
docker compose up -d
```

Then open `http://localhost:18080` in your browser. On first start the platform connects to PostgreSQL and runs the database migrations automatically — no manual schema setup required.

> The stack includes five infrastructure services: PostgreSQL 16, Redis 7, NATS 2 (JetStream, host port `14222` for cloud scanner nodes to connect back), and the platform backend (web UI mapped to host port `18080`).

**All business configuration lives in the database `system_settings` table and is edited from the "System Settings" page in the web UI**, including:

- Tencent Cloud AK/SK (`cloud.secret_id` / `cloud.secret_key`, used for cloud asset sync and elastic CVM nodes)
- Public NATS URL (`platform.public_nats_url`, for external scanner nodes to connect back)
- Scanner image, default scan parameters, and more

## Adding Scanner Nodes

1. Create a node on the node management page in the web UI; the platform generates a `docker run` command containing `NEXTASSETS_NODE_ID` / `NEXTASSETS_NODE_TOKEN`.
2. Copy that command to your scanning machine and run it. The scanner (image `gh0xe9/nextassets-scanner`) connects back to the platform via NATS and starts receiving dispatched tasks automatically.
3. Alternatively, run a built-in node locally: `docker compose --profile agent up -d` (node ID, token, and NATS URL are injected via the compose environment variables `NEXTASSETS_NODE_ID`, `NEXTASSETS_NODE_TOKEN`, `NEXTASSETS_NATS_URL` — see `docker-compose.yml`).

**GeoLite2 note**: due to the MaxMind EULA, GeoLite2-City.mmdb / GeoLite2-ASN.mmdb are not distributed with this repository. Download them from MaxMind yourself and place them in `./nextassets_scanner/mmdb/` (the agent container mounts that directory read-only at `/app/mmdb`) for ASN and geolocation identification.

![image-20250713155509753](./docs/images/image-20250713155509753.png)

## Local Development

- Backend: Go 1.26, `go run .` (requires a reachable PostgreSQL / Redis / NATS).
- Frontend: pnpm 12 + Node 22, `pnpm install && pnpm dev`; the `pnpm build` output is embedded into the Go binary (`dict/`) when packaging.

## Architecture

The system consists of two major parts: the **platform** (a single Go backend with an embedded frontend, handling situation aggregation and task dispatch) and the **scanner** (a distributed probe agent).

![image-20250709001409876](./docs/images/image-20250709001409876.png)

- Platform: web UI, asset management, syntax search, and system settings; all business configuration is stored in the database. Tasks are dispatched to scanner nodes and results collected via NATS (JetStream).
- Scanner: started in `nextassets_scanner agent` mode, connects to NATS to receive tasks, with a dual-engine design — the in-house `nextassets` engine (port scanning / HTTP probing / screenshots / GeoIP) plus the embedded `fscan` SDK engine (weak passwords / POC / service identification).
- Node management: scanner nodes are managed centrally in the web UI, with one-click Tencent Cloud CVM elastic node provisioning / destruction.
- Task model: a project → task hierarchy, with assets automatically deduplicated across tasks while keeping their source-task tags.

The scanner runs independently and can be deployed in a distributed fashion across different machines, as long as it can reach the platform's NATS address.

My own scanning setup: three VPS each from providers such as Amazon and Vultr, with nodes in Japan, the United States, Singapore, as well as Hong Kong, China and Taiwan, China. Scan tasks are launched from these nodes and the data is aggregated back to a single server.

## Syntax Guide

There is a search box on the homepage; enter the corresponding syntax to search for assets.

> Search

![image-20250713162049187](./docs/images/image-20250713162049187.png)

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

> Situation dashboard

![image-20250713164642611](./docs/images/image-20250713164642611.png)

> Data display

![image-20250714132631395](./docs/images/image-20250714132631395.png)

![image-20250714132617620](./docs/images/image-20250714132617620.png)

![image-20250714132525069](./docs/images/image-20250714132525069.png)

![image-20250714131828920](./docs/images/image-20250714131828920.png)

![image-20250713160959980](./docs/images/image-20250713160959980.png)

> Sensitive information identification

![image-20250713164757443](./docs/images/image-20250713164757443.png)

> Site screenshots

![image-20250713164829394](./docs/images/image-20250713164829394.png)

> Asset summary and organization

![image-20250713164940913](./docs/images/image-20250713164940913.png)

> Risk path identification

![image-20250713164838437](./docs/images/image-20250713164838437.png)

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
