![](./docs/logo.png)

![Version](https://img.shields.io/badge/version-v0.0.3-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> **下一代全网攻击面分析平台，腾讯云/阿里云/AWS弹性全球分布式地区测绘、API接口分析、敏感信息分析、自动化漏洞攻击等平台**

---

- [简体中文](README-zh-CN.md)
- [繁體中文](README-zh-TW.md)
- [English](README.md)
- [조선어](README-ko-KP.md)

# 项目简介

NextAssets 是一个面向企业网络安全人员与互联网情报分析人员的自动化资产发现与管理平台，支持多维度的网络空间测绘与资产管理，覆盖域名、IP、端口等核心信息。

平台提供 **HTTP/HTTPS 扫描、安全扫描、漏洞扫描、组件与指纹识别、自动化 Fuzzing、JavaScript 安全分析、SSL 证书分析等能力**，通过全球分布式弹性计算机进行扫描节点部署，并用于高效完成网络空间测绘与威胁关联分析。

系统会对采集到的扫描结果自动进行数据清洗与去重，并支持对 SRC（安全应急响应中心）项目的自动化监控。

> PS：如果你觉得这个项目眼熟，那就对了！如有雷同，纯属巧合。

之前我用 Python 写过一个非常拉胯的版本：https://github.com/Gh0xE9/NextAssets

版本已进化为 SaaS 版，我们提供授权用的资产测绘，详情请发送邮件 `contact@nextassets.example` 备注 **[测绘申请] XXX单位外部攻击面测绘**，下面为部分截图

![](./docs/screen.jpg)

![](./docs/index.jpg)

![](./docs/assets.jpg)

## 界面截图(开源版)

以下界面截图已于 2026 年 12 月 1 日按当前控制台更新。资产中心、任务和节点画面仍包含 2026 年 11 月 30 日对团队自有域名 `gh0xe9.top` 的授权测绘结果（2 台腾讯云 2C2G 扫描节点）。AWS 画面仍来自本机 moto 模拟端点，不是真实云账号。界面语言可在右上角切换中文 / English。

| | |
| --- | --- |
| ![登录页](./docs/images/zh/ui/01-login.png) | ![首页](./docs/images/zh/ui/02-dashboard.png) |
| 登录页 | 首页 |
| ![资产中心](./docs/images/zh/ui/03-assets.png) | ![资产详情](./docs/images/zh/ui/04-asset-detail.png) |
| 资产中心 | 资产详情 |
| ![任务详情与漏洞](./docs/images/zh/ui/05-task-detail.png) | ![策略模板](./docs/images/capabilities/zh-schedules-templates.png) |
| 任务详情与漏洞 | 扫描策略模板 |
| ![分布式节点](./docs/images/zh/ui/07-nodes.png) | ![通知设置](./docs/images/zh/ui/08-notify-settings.png) |
| 分布式节点 | 通知设置 |
| ![暴露监测](./docs/images/capabilities/zh-monitoring.png) | ![用户与权限](./docs/images/capabilities/zh-settings-users.png) |
| 暴露监测 | 用户与权限 |
| ![AWS 资产同步](./docs/images/zh/ui/09-aws-settings.png) | ![同步后的 AWS 资产](./docs/images/zh/ui/10-aws-assets.png) |
| AWS 资产同步（本地 moto 模拟） | 同步后的 AWS 资产（本地 moto 模拟） |
| ![切换界面语言](./docs/images/zh/ui/11-language-switch.png) | ![资产变更](./docs/images/capabilities/zh-changes.png) |
| 切换界面语言 | 资产变更 |

同一轮云上测绘的步骤截图如下（凭证已脱敏）：

![云节点下发表单](./docs/images/live/04-cloud-node-dispatch-form-2c2g.png)

![云节点在线](./docs/images/live/07-nodes-cloud-nodes-online.png)

![任务完成](./docs/images/live/15-task-detail-completed.png)


### 对话式扫描与检测规则（2026 年 12 月）

用一句话向 AI 助手交代任务：自动创建项目、下发双引擎扫描并回报任务编号。

![AI 助手下发扫描任务](./docs/images/capabilities/zh-ai-dispatch.png)

扫完直接问结果：AI 汇总全部主机与漏洞（含弱口令凭据证据）。

![AI 助手汇总扫描结果](./docs/images/capabilities/zh-ai-summary.png)

「检测规则」页承载用户指纹库与 Nuclei 模板库，启用内容随任务下发到扫描节点。

![指纹库](./docs/images/capabilities/zh-rules-fingerprint.png)

![Nuclei 模板库](./docs/images/capabilities/zh-rules-nuclei.png)

任务向导新增 Nuclei 引擎勾选与子域名爆破开关。

![任务向导](./docs/images/capabilities/zh-task-wizard.png)



全部命中进入漏洞中心，并自动关联到资产。

![漏洞中心](./docs/images/capabilities/zh-vuln-center.png)

第三方扫描结果通过「导入结果」对话框进入资产中心。

![导入扫描结果](./docs/images/capabilities/zh-import.png)

ICP 备案与股权穿透在独立的「企业情报」页。

![企业情报](./docs/images/capabilities/zh-intel.png)

任务详情逐条回传实时扫描日志。

![实时扫描日志](./docs/images/capabilities/zh-task-logs.png)


## 功能特性

### 扫描引擎

- **双引擎分布式扫描**:自研 NextAssets 测绘引擎（端口扫描 / 服务识别 / Web 探测 / 网站截图 / GeoIP-ASN 归属，以及敏感信息、API / JS 接口采集，可按需开启目录探测和同源爬虫）与嵌入式 fscan 引擎（指纹识别，以及可选的弱口令检测和内置 POC 检测）。一个任务可只跑其中一个，也可两个一起对同一批目标执行，结果合并到同一批资产。fscan 的命中写入漏洞库，不会填充资产中心的「敏感信息」和「API 接口」列。新建任务、模板和定时策略中，「POC 扫描」是一等选项：开启后走 fscan 自带的检查集（若同时开启弱口令检测也会一并运行），双引擎任务同样适用。Lite 不含单独维护的 NextAssets POC 包，界面也不会展示利用载荷。该选项默认关闭
- **目标切片分发**:大网段(/24+)与多目标列表自动展开并轮询切分,平均下发给所有在线节点,多引擎多任务并行扫描
- **不限时任务**:任务默认无时间上限,直至完成或手动取消;实时进度百分比与逐条过程日志(开放端口 / 服务识别 / 弱口令 / POC 命中)全程回传

### 分布式架构

- **多云弹性节点**:在自有腾讯云账号中下发弹性扫描节点,cloud-init 自动安装扫描器,节点开机即自动注册上线。AWS 账号可用于只读同步 EC2 / 弹性 IP；AWS 扫描节点下发尚未作为完整实机流程写出
- **消息驱动**:NATS JetStream 持久化任务队列,节点注册 / 心跳 / Token 认证,断线自动重连,任务中断自动重投递
- **节点并发可调**:单节点并发任务数可配置,多任务多引擎同时执行互不阻塞

### 被动测绘

- **FOFA / Hunter / Quake**:在系统设置中保存官方 API 凭据(加密存储,不会回显)。在「被动测绘」页选择平台、填写查询语法,先看命中数量,再按需拉取到本地
- **同一扫描链路**:把拉取结果导入新建任务向导,或直接在被动测绘页下发扫描,沿用同一套目标规范化、网段切分、多节点分片和断点续扫

### 企业情报

- **ICP 备案查询**（`/intel`）:输入主办单位即可列出其全部备案网站（备案号、域名、网站名称、主办单位），结果自动比对资产中心，备案域名可一键下发扫描
- **股权穿透**:以关系图展示企业持股结构（企查查返回对外投资树，天眼查返回实际控制权投资链），点击节点可继续穿透
- **企查查 / 天眼查任选**:在系统设置中保存任一家的开放平台凭证（加密存储,不会回显）。数据源按次计费,同一关键字 24 小时内走本地缓存,每次调用都记录在查询记录中

### 检测规则

- **用户指纹库**（`/rules`）:自定义 Web 指纹规则（响应头 / 响应体 / 标题 / favicon 哈希按 AND 组合，支持版本提取正则），随每次扫描任务下发到节点，与内置规则并存；支持 YAML / JSON 批量导入和离线测试
- **Nuclei 引擎**:维护 Nuclei YAML 模板库（多文档导入、按内容去重、启停）。任务勾选 Nuclei 引擎后，启用的模板打包下发到节点执行，命中写入漏洞中心并关联资产；节点镜像内置 nuclei
- **子域名爆破**:任务向导开关，内置约 10 万级字典，支持取消、泛解析过滤、自定义字典与条数上限；发现的子域名直接并入本次扫描
- **结果入库扫描**:资产中心一键导入第三方扫描结果（纯文本 / fscan 输出 / Nuclei JSONL / Nmap XML 自动识别），归档到项目并支持一键复扫

### 运维控制台

- **扫描策略模板**:内置预设(常用端口、Web、被动拉取后主动复核)以及用户保存的模板(端口、引擎、fscan 选项、节点策略)。新建任务向导可一键套用
- **定时扫描**:Cron 或固定间隔,按控制台时区(默认 Asia/Shanghai)显示下次运行时间。可启用、停用、立即运行,并查看运行历史。只扫描你指定的目标
- **资产变化对比**:对比两次已完成扫描(或同一项目的连续扫描),查看新增、消失的资产以及端口 / 服务变化
- **通知推送**:钉钉、飞书、企业微信和 Webhook 在任务完成或失败、节点离线、新发现风险、证书到期、受监视端口和资产变化时发送。正文不含密钥。可在设置中测试渠道
- **暴露监测**:按间隔根据已采集资产清单检查证书到期窗口和受监视 / 高危开放端口,结果在「暴露监测」页展示,告警走同一通知渠道。默认避免重复打扰;窗口和端口列表可配置。不会对公网发起新的探测
- **完整导出**:按当前筛选条件在服务端导出全部匹配资产(CSV / JSON),支持导出选中资产报告以及任务 / 项目级完整导出,不只是当前页已加载的行
- **多用户与权限**:管理员、只读、项目成员三种角色。现有 `admin` 账号继续可用,不会被锁定。用户管理在系统设置中,接口与界面执行同一套权限
- **能直接操作平台的 AI 助手**:在系统设置中接入支持函数调用的大模型后，用一句话交代任务，助手按你的权限调用与 MCP 相同的工具；计费或删除类操作先请你确认，密钥通过不经过模型的安全输入卡片提交，每次调用都记入 AI 审计
- **官方 MCP 接口**:AI 客户端可通过 Model Context Protocol 操作平台（同一 UI 端口上的 Streamable HTTP 端点 `/mcp`，以及可选的 stdio 助手）。在系统设置中签发个人访问令牌，只显示一次，可随时撤销。权限与控制台相同，工具结果不会返回密钥

### 数据与可视化

- **资产管理**:项目 → 任务 → 资产全链路;跨任务资产自动去重(hash 聚合),来源任务聚合标签,完整增删改查
- **漏洞中心**:独立的「漏洞中心」页面汇总所有资产上已证实的命中（例如 SSH 爆破、弱口令和内置 POC 名称），可筛选、导出并跳转到对应资产。弱口令和未授权类命中只有在服务指纹或可识别响应支持该服务时才会入库；纯 HTTP 200 或空响应不会记为默认密码/弱口令，重复命中会合并。资产详情中的「漏洞」页签使用同一份数据
- **节点启用与停用**:分布式节点可停用而不必删除。停用后不再分配新任务（队列、下发和自动伸缩都会跳过），正在执行的任务会继续跑完，尚未开始的任务回到队列。启用后重新加入节点池。MCP 提供同样的启停工具，并沿用现有 RBAC
- **DSL 检索**:`ip` / `domain` / `port` / `hash` / `country` 等语法精确与组合查询
- **可视化**:站点关联图谱(任务-资产关系力导向图)、每日新增趋势、资产分布统计
- **全量日志**:扫描过程日志逐行持久化到数据库,任务详情随时完整回看

### 部署与运维

- **开箱即用**:`./scripts/up.sh -d`(或 `make up`)仅在缺少 `.env` 时生成密钥,然后拉起 PostgreSQL / Redis / NATS / 平台,数据库自动迁移。已有 `.env` 不会被覆盖
- **配置可视化**:腾讯云凭证、公网 NATS 地址、扫描器镜像、默认扫描参数等全部入库,Web 界面在线修改
- **截图取证**:Web 资产自动截图存档
- **中英文界面**:前端完整支持简体中文 / English,默认跟随浏览器语言,右上角或登录页可切换;后端、扫描器与启动日志统一为英文;报告导出跟随界面语言,变化通知语言在「系统设置 → 通知」中选择
- **AWS 资产源**:通过官方 AWS SDK for Go v2 只读同步 EC2 实例与弹性 IP 到资产中心,凭证加密存储,见下文「AWS 资产源」

## Lite版本部署

下面是当前版本(平台 + 分布式扫描节点,全部本地构建镜像)从零部署的完整步骤。每一步的截图都来自一次真实部署:Debian 13 + Docker 26.1 + Compose 2.26,终端和浏览器都在同一台桌面上操作。截图中的口令、Token 和账户种子已打码。

全新主机可直接执行 `./scripts/up.sh -d`(或 `make up`)。若缺少 `.env`,`scripts/gen-env.sh` 会根据 `.env.example` 生成随机密钥和 NATS callout 密钥;若 `.env` 已存在则不会改动。Compose 无法在启动前自行生成密钥,所以需要先生成文件再启动(辅助脚本会完成这一步)。也可以继续手动复制 `.env.example` 后自行修改。

### 0. 准备环境

- 一台 Linux 主机,已安装 Docker 和 Compose v2 插件(`docker compose version` 能输出版本)、`git`、`openssl`。
- 需要用到的端口:Web `18080`(所有接口都需要登录);NATS `14222`(默认只绑定 `127.0.0.1`,远程节点接入时才需要对外开放)。
- 构建镜像时需要访问 npm 与 Go 模块代理;国内网络可在 `.env` 中设置 `NPM_REGISTRY` / `GOPROXY`(见 `.env.example` 末尾)。

![准备环境](./docs/images/zh/lite-deploy/01-prerequisites.png)

### 1. 拉取代码

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
```

![拉取代码](./docs/images/zh/lite-deploy/02-clone.png)

> 截图环境是从内网镜像仓库克隆的,内容与 GitHub 仓库同步后一致。

### 2. 配置 `.env`

先生成文件再启动(`./scripts/up.sh` 和 `make up` 会做同样的事):

```bash
./scripts/gen-env.sh
# 可按需修改 ADMIN_PASSWORD、WEB_BIND、NPM_REGISTRY、GOPROXY 等
docker compose --profile agent build
docker compose up -d
```

若 `.env` 已存在,`gen-env.sh` 不会改动它。生成 NATS callout 密钥需要本机有一次 Go 环境(或已编译的 `backend/nextassets`)。若要手动填写已有文件:

```bash
cp .env.example .env
# 四个基础设施口令换成随机长字符串
for k in POSTGRES_PASSWORD REDIS_PASSWORD NATS_TOKEN NATS_SYS_PASSWORD; do
  sed -i "s/^$k=.*/$k=$(openssl rand -hex 24)/" .env
done
# NATS 节点级认证(auth callout)的账户密钥:第一行是种子(SA 开头),第二行是公钥(A 开头)
docker run --rm natsio/nats-box nk -gen account -pubout > /tmp/nk.txt
sed -i "s/^NATS_CALLOUT_SEED=.*/NATS_CALLOUT_SEED=$(sed -n 1p /tmp/nk.txt)/; s/^NATS_CALLOUT_ISSUER=.*/NATS_CALLOUT_ISSUER=$(sed -n 2p /tmp/nk.txt)/" .env
rm -f /tmp/nk.txt
# 加密保存云凭证、AI Key、通知 Webhook 的主密钥(请备份,丢失后已保存的密钥无法解密)
sed -i "s/^SECRET_KEY=.*/SECRET_KEY=$(openssl rand -hex 32)/" .env
```

![配置 .env](./docs/images/zh/lite-deploy/03-env.png)

| 变量 | 说明 |
| --- | --- |
| `POSTGRES_PASSWORD` / `REDIS_PASSWORD` | 数据库与 Redis 口令,必填 |
| `NATS_TOKEN` | 平台自身连接 NATS 的口令(NATS 用户 `platform`),必填 |
| `NATS_SYS_PASSWORD` | NATS 系统账户口令,平台用它在删除节点或重置 Token 时断开该节点的连接,必填 |
| `NATS_CALLOUT_SEED` / `NATS_CALLOUT_ISSUER` | 节点级凭据的签发密钥,必填。有 Go 环境也可用 `cd backend && go run . gen-nats-key` 生成 |
| `ADMIN_USER` / `ADMIN_PASSWORD` | 管理员账号。`ADMIN_PASSWORD` 留空时首次启动随机生成,并强制首次登录后修改 |
| `SECRET_KEY` | 敏感配置的加密主密钥,建议设置 |
| `WEB_BIND` / `WEB_PORT` | Web 监听,默认 `0.0.0.0:18080`;只给本机用可改为 `127.0.0.1` |
| `NATS_BIND` / `NATS_PORT` | NATS 监听,默认 `127.0.0.1:14222` |
| `SCANNER_NODE_ID` / `SCANNER_NODE_TOKEN` | 本机扫描节点的凭据,第 6 步再填 |

### 3. 构建本地镜像

镜像全部从源码本地构建(`nextassets-platform` 含前端与后端,`nextassets-scanner` 是扫描节点),不依赖 Docker Hub 上的预构建镜像。

```bash
docker compose --profile agent build
docker images | grep nextassets
```

![构建镜像](./docs/images/zh/lite-deploy/04-build-images.png)

### 4. 启动

```bash
docker compose up -d
docker compose ps
```

平台由 4 个服务组成:PostgreSQL 16、Redis 7、NATS 2(JetStream + 节点级认证)、平台后端。首次启动会自动建表与迁移。

![启动服务](./docs/images/zh/lite-deploy/05-compose-up.png)

### 5. 首次登录并修改密码

`ADMIN_PASSWORD` 留空时,初始密码只打印在后端首次启动的日志里:

```bash
docker compose logs backend | grep -A2 "admin account initialized"
```

![初始密码日志](./docs/images/zh/lite-deploy/06-admin-password-log.png)

浏览器打开 `http://<服务器 IP>:18080`,用 `admin` 和初始密码登录:

![登录页](./docs/images/zh/lite-deploy/07-login.png)

使用初始密码登录后会强制弹出「修改管理员密码」,改完才能继续使用:

![强制修改密码](./docs/images/zh/lite-deploy/08-force-change-password.png)

![首页](./docs/images/zh/lite-deploy/09-dashboard.png)

### 6. 添加扫描节点并接入

1. 「分布式节点」页点击「添加节点」,填写节点名称后点「创建并生成接入命令」:

   ![添加节点](./docs/images/zh/lite-deploy/10-node-create.png)

2. 弹窗里给出节点 ID、节点 Token 和启动命令。**Token 只显示这一次**,平台只保存哈希;遗失后可在节点操作里「重置 Token」。每个节点使用独立的 NATS 凭据(用户 `node-<ID>`,密码即节点 Token),只能访问自己的任务、结果、心跳和取消通道;删除节点或重置 Token 后平台会立即断开它的连接。

   ![接入信息](./docs/images/zh/lite-deploy/11-node-connect-info.png)

3. **本机节点**(和平台同一台机器,走 compose 内网):把节点 ID 和 Token 写进 `.env` 后启动 `scanner` 服务。

   ```bash
   # .env
   SCANNER_NODE_ID=<弹窗中的节点 ID>
   SCANNER_NODE_TOKEN=<弹窗中的 Token>

   docker compose --profile agent up -d scanner
   docker compose logs scanner | tail
   ```

   日志出现 `connected to NATS` 和 `subscribed to task subject: scan.tasks.<ID>` 即接入成功:

   ![启动本机节点](./docs/images/zh/lite-deploy/12-scanner-up.png)

   回到「分布式节点」页,节点状态变为「在线」:

   ![节点在线](./docs/images/zh/lite-deploy/13-node-online.png)

4. **远程节点**(其他机器):先在「系统设置 → 扫描节点」填写节点接入地址(例如 `nats://<平台公网 IP>:14222`),把 `.env` 中 `NATS_BIND` 改为 `0.0.0.0` 后执行 `docker compose up -d nats`,并在防火墙中只放行扫描节点 IP;然后在扫描机器上执行弹窗中的「Docker」或「二进制」启动命令。

**GeoLite2 说明**:受 MaxMind EULA 限制,GeoLite2-City.mmdb / GeoLite2-ASN.mmdb 不随仓库分发。需要 ASN 与地理位置识别时请自行下载,放到 `./scanner/mmdb/`(scanner 容器以只读方式挂载到 `/app/mmdb`);不放也能正常扫描。 扫描器镜像还内置了 [DB-IP IP to Country Lite](https://db-ip.com)(CC-BY 4.0)作为回退,未挂载 GeoLite2 时公网地址仍可显示国家。

### 7. 创建第一个项目并扫描

> 只扫描你拥有或已获授权的目标。下面的演示目标是在 compose 内网里临时起的一个 nginx 容器。

```bash
docker run -d --name demo-web --network nextassets_default nginx:alpine
docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' demo-web
```

![演示目标](./docs/images/zh/lite-deploy/14-demo-target.png)

1. 「项目管理」→「新建项目」:

   ![新建项目](./docs/images/zh/lite-deploy/15-project-create.png)

2. 进入项目,点「创建任务」。第一步粘贴目标(IP、网段、域名、URL 混合粘贴,自动识别):

   ![填写目标](./docs/images/zh/lite-deploy/16-task-targets.png)

3. 第二步选择引擎和参数：可勾选 NextAssets、fscan，或两个一起跑。公共参数包括端口预设、并发和超时；NextAssets 引擎还可以开启网站截图、目录探测（内置小字典，限速）和同源爬虫。向导中会备注每个引擎负责写入哪些结果：

   ![扫描参数](./docs/images/zh/lite-deploy/17-task-params.png)

4. 第三步确认后「确认下发」:

   ![确认下发](./docs/images/zh/lite-deploy/18-task-confirm.png)

5. 任务完成后可以在项目、任务详情和资产详情中查看结果;任务支持暂停、恢复、断点续扫和失败自动重试,项目页右上角可导出 Excel / PDF 报告,「监控与变更」页可开启定时复扫与钉钉 / 飞书 / 企业微信 / Webhook 通知。

   ![项目任务](./docs/images/zh/lite-deploy/19-project-tasks.png)

   ![任务详情](./docs/images/zh/lite-deploy/20-task-detail.png)

   ![资产详情](./docs/images/zh/lite-deploy/21-asset-detail.png)

### 8. 常见问题排查

```bash
docker compose --profile agent ps -a                      # 各服务状态
docker compose exec -T backend wget -qO- http://nats:8222/healthz
docker compose logs --tail 50 backend                     # 平台日志
docker compose logs --tail 50 scanner                     # 节点日志
```

![排查命令](./docs/images/zh/lite-deploy/22-troubleshooting.png)

- **`docker compose` 提示「请在 .env 中设置 …」**:对应变量为空,回到第 2 步补齐。
- **`backend` 反复重启,日志里是 `Redis connection failed: … i/o timeout`(或 NATS 连接超时)**:容器之间网络不通,通常是宿主机防火墙拦截了 Docker 网桥的转发。用 `iptables -S FORWARD`(以及 `iptables-legacy -S FORWARD`)检查是否默认 DROP,放行 Docker 网桥(`br-*`)的转发后重启。
- **构建在 `pnpm install` 阶段报 `ERR_PNPM_LOCKFILE_CONFIG_MISMATCH`**:代码过旧,`git pull` 到最新版本后重新构建。
- **节点一直「未接入」**:看 `docker compose logs scanner`。出现 `Authorization Violation` 说明 ID 或 Token 不对(Token 只显示一次,可在节点操作中重置后更新 `.env` 再 `docker compose --profile agent up -d scanner`);远程节点还要检查节点接入地址、`NATS_BIND` 和防火墙。
- **找不到初始密码**:初始密码只在首次初始化的日志里出现一次。还没有数据时,可以 `docker compose down -v` 清空数据卷后重新 `up -d`(会删除全部数据)。
- **PDF 报告无法生成**:平台镜像已内置中文字体;自行编译运行时请安装 `wqy-zenhei` 等 TrueType 中文字体,或设置 `NEXTASSETS_PDF_FONT` 指向 `.ttf` / `.ttc` 文件。
- **升级**:`git pull && docker compose --profile agent build && docker compose --profile agent up -d`。

**业务配置存放在数据库 `system_settings` 表,在「系统设置」页面修改**:默认扫描参数、失败重试与中断续扫、变化通知渠道、扫描节点镜像与接入地址(`platform.public_nats_url`)、腾讯云凭证、AWS 凭证、AI 助手接口、通知语言。密钥类配置只写不读,设置 `SECRET_KEY` 后加密存储。


### 云节点下发（腾讯云）

在「系统设置 → 云节点」保存一个或多个腾讯云账号（密钥只写，设置 `SECRET_KEY` 后加密存储）。镜像、VPC、子网和安全组可以留空，平台会自动选择可用的 Ubuntu 镜像和默认网络，系统盘默认 20 GB。

云主机拿不到你本机的 Docker 镜像，需要在「系统设置 → 扫描节点」填写镜像下载地址（`scanner.image_url`，实例可访问的 HTTPS 归档，开机后 `docker load`），以及节点接入地址（`platform.public_nats_url`）。若平台没有公网入口，用下面的 frp 把本机 NATS `127.0.0.1:14222` 转出去，再把公网 `nats://` 地址填在接入地址中。

然后打开「分布式节点 → 云节点」，按云上实时可售规则选择机型。2026 年 11 月 30 日在 `ap-guangzhou` 的实机验证中，没有 1C1G / 1C2G，最低可售规则是 2C2G（`S5.MEDIUM2`）。填写数量并确认计费提示后下发；cloud-init 会安装扫描器并经 NATS 注册。用完后请销毁实例，避免继续计费。

![节点接入地址](./docs/images/live/03-settings-scanner-node-connect-address.png)

![下发表单](./docs/images/live/04-cloud-node-dispatch-form-2c2g.png)

![云节点在线](./docs/images/live/07-nodes-cloud-nodes-online.png)

### 用 frp 转发 NATS

当平台把 NATS 绑在 `127.0.0.1`、自身又没有公网入口时，可在一台有公网 IP 的主机上运行 [frp](https://github.com/fatedier/frp) **v0.72.0**（若写成 `0.0.72.0`，对应的就是这个上游版本）。frps 与 frpc 必须同一版本。

在有公网 IP 的主机上：

```toml
# frps.toml
bindPort = 7000
auth.token = "replace-with-a-long-random-token"
```

在平台主机上转发本地 NATS：

```toml
# frpc.toml
serverAddr = "YOUR_FRPS_PUBLIC_IP"
serverPort = 7000
auth.token = "replace-with-a-long-random-token"

[[proxies]]
name = "nats"
type = "tcp"
localIP = "127.0.0.1"
localPort = 14222
remotePort = 14222
```

然后将节点接入地址设为 `nats://YOUR_FRPS_PUBLIC_IP:14222`。请用防火墙限制来源，不要把含真实令牌的配置提交到 Git。

### 资产中心

资产列表为单行紧凑显示（约 40px）。刷新按钮旁的齿轮可选择显示哪些列，设置保存在浏览器中。敏感信息、API 接口、URL、JS 文件和漏洞的数量会作为列和顶部卡片显示；数量为 0 时为灰色，点击数字进入对应详情页签（包括「漏洞」）。「导出全部 CSV / JSON」会按当前筛选条件导出全部匹配资产（最多 50,000 条），不只是当前页已加载的行；也可导出选中资产的报告。项目页和任务页仍可导出 Excel 和 PDF。

![资产中心](./docs/images/zh/ui/03-assets.png)

### 批量操作

资产、任务、项目和节点列表支持勾选、Shift 连选和批量操作条（导出、打标签、批量删除；任务还可暂停、恢复、重试、取消，以及删除已下发的任务——运行中的会先取消再删除，已发现的资产仍保留在资产中心）。任务中心过长的名称和目标会省略显示，鼠标悬停可查看全文。任务中心的项目 / 状态 / 节点筛选支持多值。新建任务时：不选节点由平台自动分配，选 1 个即固定该节点，选 2 个及以上或打开分片开关则在这些节点之间拆分目标。若节点上仍有未完成任务，普通删除会跳过该节点；「强制删除并重新排队」会在确认后删除节点，并把未完成工作重新排队到其他在线节点。

![任务多选](./docs/images/zh/ops/tasks-selected.png)

### 伸缩策略

「分布式节点 → 伸缩策略」用于自动维持一组云扫描节点，不需要手动下发。选择云账号、可选的地域和主机规则（例如 `2C2G`）后，可以设置：

- **最少 / 最多节点**：在线云节点（含启动中的节点）少于最少节点时自动开机；在线节点多于最多节点时，销毁本策略创建的空闲节点。最少节点设为 0 时，如果有任务在排队且没有节点可用，仍会自动开 1 台。
- **实例上限**（默认 3）：本策略同时持有的云主机数量上限，无论其他设置如何都不会超过，必须不小于最多节点。
- **扩容冷却**：两次自动开机之间的最短间隔。云接口报错后按指数退避；余额不足（如 `InsufficientBalance`）、配额或凭证错误从 30 分钟起退避，并在页面上显示错误。修复后重新保存策略即可清除退避、立即重试。
- **空闲自动缩容 / 空闲超时**：可选。高于最少节点时，销毁空闲超过该时长的策略节点。
- **生效时段**（可选，`HH:MM`–`HH:MM`）：时段外不自动开机。

控制器约每 45 秒检查一次，并通过 Redis 锁保证多副本时只有一个后端在执行。它会对比策略、在线节点和云账号的实例列表：策略节点的云主机消失或停止、创建后 15 分钟内没有心跳、或离线超过 10 分钟时，节点会被标记为离线并自动补开新机器。该节点上已下发或运行中的任务会转为「已中断」并重新排队，从断点续扫到其他在线节点（通常就是新节点）：已完成的目标会被跳过，旧执行晚到的结果会被丢弃，不会重复扫描。策略开启时，即使关闭了 `scan.auto_resume`，中断的任务也会自动续扫。

控制器只销毁自己创建、且没有运行中任务的节点；手动下发的云节点和本地节点永远不会被销毁。「预演」会显示控制器此刻会做什么，但不会创建或销毁任何实例；「伸缩事件」表记录每次扩容、缩容、替换和错误。想在不产生云费用的情况下体验，可以用 `NEXTASSETS_AUTOSCALE_FAKE=1` 启动后端，此时云节点页面和控制器都使用内存中的模拟云。

下面的截图在模拟云（`NEXTASSETS_AUTOSCALE_FAKE=1`）中拍摄，用于展示界面、不产生费用；测试条已裁掉。

![伸缩策略](./docs/images/zh/autoscale/autoscale-policy.png)

### 被动测绘

在「系统设置 → 被动测绘」保存官方 API 凭证（FOFA 邮箱与 API Key、奇安信 Hunter OpenAPI Key、360 Quake 的 `X-QuakeToken`）。凭证加密存储，不会回显。然后打开「被动测绘」页（`/passive`）：

1. 勾选一个或多个平台，并填写各平台自己的查询语法（语法并不通用，请以官方文档为准）。
2. 点击「查询数量」，查看当前命中总量。
3. 填写「拉取数量」，再点击「拉取资产」，把指定条数保存到本地。

随后可在本页使用「扫描所选 / 扫描全部」，或在新建任务向导中选择「从被动测绘导入」。两条路径走同一套扫描链路：URL / IP / 域名 / CIDR 规范化、网段拆分、多节点分片、排队，以及节点中断后的断点续扫（包括伸缩策略新开的节点）。请只扫描已获授权的目标。

![被动测绘](./docs/images/capabilities/zh-passive.png)

### 企业情报

在「系统设置 → 企业情报」选择数据源并保存凭证：企查查的 `AppKey` 与 `SecretKey`（企查查开放平台「账号安全」页），或天眼查的 `Authorization` Token。凭证加密存储，不会回显。「测试企查查 / 测试天眼查」会用一个不会命中记录的关键字验证已保存的凭证，通常不计费。然后打开「企业情报」页（`/intel`）：

1. **ICP 备案查询**：输入主办单位名称（企查查按企业查询；天眼查也支持按域名查询）。表格列出该企业的备案网站；已在资产中心的域名会打上标签，点击「扫描所选 / 扫描全部域名」即可把域名带入新建任务向导。
2. **股权穿透**：输入企业名称和穿透层数。关系图以箭头表示「持股方 → 被投企业」并标注持股比例；点击某家企业可继续穿透，查询路径标签可用于回退。

两家数据源均按成功查询次数计费。同一关键字 24 小时内走本地缓存，勾选「强制刷新」可重新查询。「查询记录」卡片记录每次调用（数据源、结果数、耗时、用户），便于对账。

### 扫描策略

「扫描策略」（`/schedules`）有两个页签。「策略模板」包含内置预设 **Common ports**、**Web**、**Passive pull, then active verify**，以及你保存的模板（端口、引擎、fscan 选项、节点策略）。在新建任务向导中选择「使用策略模板」即可一键套用。fscan 参数以开关、下拉框和输入框呈现，不需要手工拼接命令行。

「定时扫描」按**固定间隔**（最短 5 分钟）或五段式 **Cron 表达式**创建任务，时区可选 `Asia/Shanghai`、`UTC`、`America/New_York`、`Europe/London`（默认 `Asia/Shanghai`）。可以启用或停用、立即运行，并查看运行历史和下次运行时间。只扫描你指定的目标。

![策略模板](./docs/images/capabilities/zh-schedules-templates.png)

### 资产变更

「资产中心 → 资产变更」（`/changes`）对比同一项目下两次已完成扫描：新增、消失的资产，以及端口或服务变化。「复扫变更历史」页签查看项目定时复扫留下的记录。对比只使用已入库的结果，不会对目标发起新的探测。

![资产变更](./docs/images/capabilities/zh-changes.png)

### 暴露监测

在「系统设置 → 暴露监测」打开总开关，并设置评估间隔、证书提醒窗口（如 `30,14,7`）、监视端口和告警冷却。「资产中心 → 暴露监测」（`/monitoring`）展示证书到期和高危端口发现。监测只评估已采集清单，不会对公网发起新的探测。告警走下面的通知渠道。

![暴露监测](./docs/images/capabilities/zh-monitoring.png)

### 通知与用户

「系统设置 → 通知」用于启用钉钉、飞书、企业微信或通用 Webhook，并勾选事件：新增端口、资产下线、资产恢复、标题变化、任务完成、任务失败、节点离线、新发现风险、证书即将过期、高危端口暴露。每个已保存渠道都可以单独测试。通知正文不含密钥。保存时留空的密钥字段表示保持原值。

「系统设置 → 用户与权限」可创建用户，角色为**管理员**、**只读**或**项目成员**。现有 `admin` 账号不会被锁定，也不能在界面中删除。

![用户与权限](./docs/images/capabilities/zh-settings-users.png)

### AI 助手

内置的「AI 助手」页面（`/assistant`，首页右侧也有精简版）可以把一句话变成平台操作，例如「帮我对 example.com 做全量扫描并每周复扫」或「帮我接入腾讯云并下发 2 台节点」。模型通过函数调用规划并调用工具，每一次调用都以可展开的步骤显示在对话中，包含脱敏后的参数摘要和执行状态。回复流式显示，对话按用户分别保存，生成中可点击「停止」。

- **配置**：在「系统设置 → AI 助手」选择模型服务商（OpenAI、DeepSeek、Ollama 或其他 OpenAI 兼容接口），填写 API Base、API Key 和支持函数调用的模型。API Key 加密保存，保存后不再显示。「测试连接」发送一条固定的函数调用探测请求，不含平台数据。未配置时页面会说明如何配置。
- **与 MCP 同一套工具和权限**：助手在平台内部直接调用 MCP 服务的工具注册表，以当前登录用户的身份执行。只读账号只能拿到查询类工具，项目成员只能访问自己的项目，助手不会提升权限。
- **确认卡片**：会产生费用的操作（下发云节点、伸缩策略）、删除或终止类操作（删除、终止、停用、批量）、用户/角色/设置变更，以及对话中没有出现过的扫描目标，都会先弹出确认卡片，点击「确认执行」后才会运行。
- **安全输入密钥**：需要腾讯云/AWS 密钥、FOFA/Hunter/Quake 密钥或通知 Webhook 时，助手会弹出掩码输入卡片。提交的值通过平台已有的加密设置或云账号接口保存，不会发送给模型服务商，不写入聊天记录和日志，也不会再次显示，模型只看到「已配置」。在聊天中粘贴的疑似密钥会在发送给模型前被移除。MCP 令牌只能在系统设置中签发。
- **审计**：管理员可在「系统设置 → AI 审计」查看助手的每一次工具调用，包括用户、工具、脱敏参数、确认方式、决定、结果和时间。

只对你拥有或已获授权测试的资产发起扫描。助手不提供漏洞利用代码或攻击方法。

### MCP 接口

平台在与控制台相同的端口上提供官方 [Model Context Protocol](https://modelcontextprotocol.io) 端点 `/mcp`（例如 `http://127.0.0.1:18080/mcp`），传输为规范中的 Streamable HTTP。每次调用都需要在 `Authorization: Bearer` 头中携带个人访问令牌。令牌在「系统设置 → MCP 接口」中创建，只显示一次，平台只保存哈希，可随时撤销。

令牌继承签发账号的角色：

- **管理员**：与控制台相同的操作，包括查看节点、下发官方云扫描节点、创建和控制扫描任务，以及管理用户与设置。
- **只读**：只能使用查询类工具，不能创建、修改、删除、启动扫描、开通或销毁节点，也不能改设置或用户。只读账号仍可为自己签发和撤销 MCP 令牌。
- **项目成员**：范围与控制台相同，只能访问被分配的项目，以及该角色本来就被允许的操作。

工具结果不会返回腾讯云 / AWS 密钥、NATS 令牌或种子、用户口令、FOFA / Hunter / Quake 供应商密钥，以及已经显示过的原始令牌。设置类工具只说明某个密钥是否已配置，不回显其值。首次部署时，已有 `.env` 不会被覆盖。

Cursor 或 Claude Desktop 的远程连接示例（把令牌换成创建时显示的值）：

```json
{
  "mcpServers": {
    "nextassets": {
      "url": "http://127.0.0.1:18080/mcp",
      "headers": {
        "Authorization": "Bearer na_mcp_your_token"
      }
    }
  }
}
```

仓库还提供 stdio 助手 `nextassets-mcp`（也可以执行 `nextassets mcp-stdio`）。设置环境变量 `NEXTASSETS_URL` 为平台地址、`NEXTASSETS_MCP_TOKEN` 为个人令牌即可。助手只转发官方 JSON-RPC，不会绕过权限。

不要对未获授权的目标调用扫描类工具；也不要在未打算产生云费用时使用开通节点的工具。


### AWS 资产源(EC2 / 弹性 IP)

平台可以把 AWS 账号里的 EC2 实例和弹性 IP 同步为资产,使用官方 AWS SDK for Go v2,只调用只读接口 `ec2:DescribeInstances`、`ec2:DescribeAddresses`、`ec2:DescribeRegions`。

1. 在 IAM 中单独建一个用户,只授予下面的最小权限策略(这几个 Describe 操作不支持资源级权限,`Resource` 只能是 `*`):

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

2. 「系统设置 → AWS」填写 Access Key ID、Secret Access Key 和同步区域(逗号分隔,例如 `us-east-1,ap-northeast-1`)。两个密钥只写不读,设置 `SECRET_KEY` 后以 AES-GCM 加密入库;平台只使用这里保存的密钥,不读取宿主机的环境变量或 `~/.aws`。
3. 点「测试连接」,可选一个项目,再点「立即同步」。运行中的实例和已绑定的弹性 IP 记为在线,已停止的实例和未绑定的弹性 IP 记为离线;同一 IP 与扫描结果合并为同一条资产,标签为 `aws`、`ec2`/`eip` 和区域。

![AWS 资产同步](./docs/images/zh/ui/09-aws-settings.png)

导入本身不发起扫描,只扫描你拥有或已获授权的地址。接口、导入规则和测试方法见 [docs/aws.zh-CN.md](docs/aws.zh-CN.md)。

### 架构说明

系统分为两大部分：**平台**（Go 后端 + 内嵌前端的单体服务，态势聚合与任务调度）和**扫描器**（分布式探针 Agent）。

![image-20250709001409876](./docs/image-20250709001409876.png)

- 平台：Web UI、资产管理、语法搜索、系统设置，全部业务配置存于数据库；通过 NATS（JetStream）向扫描节点分发任务并回收结果。
- 扫描器：`nextassets_scanner agent` 模式启动，连接 NATS 接收任务，双引擎设计 —— `nextassets` 自研引擎（端口扫描 / HTTP 探测 / 截图 / GeoIP / 敏感信息与 API、JS 接口）+ `fscan` 嵌入式 SDK 引擎（指纹识别 / 可选弱口令与内置 POC 检测）。两个引擎可在同一任务中一起跑，结果合并到同一批资产。
- 节点管理：在 Web 界面统一管理扫描节点，并支持腾讯云 CVM 弹性节点一键拉起 / 销毁。AWS 账号可用于只读导入 EC2 / 弹性 IP，扫描节点下发不以完整实机流程写出。
- 任务模型：项目 → 任务的层级结构，资产跨任务自动去重，并保留来源任务标记。

扫描器独立运行，可以分布式部署到不同机器上，只要能回连平台的 NATS 地址即可。

我自己的扫描配置：从 Amazon、Vultr 之类的厂商各弄了三台 VPS，节点分布在日本、美国、新加坡，以及中国香港、中国台湾等地区。扫描任务从这些节点发起，数据最终汇总回一台服务器。

### 语法指南

首页有一个搜索框，输入对应语法即可检索资产。

> 搜索

![image-20250713162049187](./docs/image-20250713162049187.png)

- 语法明细

```bash
ip	查询资产IP	ip="116.62.191.10"
ip.port	端口 (context.ports)	支持 IN、=、!=
domain	域名	domain="example.com"
hash	资产hash	hash="c4ca4238a0b923820dcc509a6f75849b"
country	国家	country="cn"
province	省份	province="福建"
create_time	创建时间	create_time>="1989-01-01"
update_time	更新时间	update_time>="1989-01-01"
```

### 数据展示

> 态势大屏

![image-20250713164642611](./docs/image-20250713164642611.png)

> 数据展示

![image-20250714132631395](./docs/image-20250714132631395.png)

![image-20250714132617620](./docs/image-20250714132617620.png)

![image-20250714132525069](./docs/image-20250714132525069.png)

![image-20250714131828920](./docs/image-20250714131828920.png)

![image-20250713160959980](./docs/image-20250713160959980.png)

> 敏感信息识别

![image-20250713164757443](./docs/image-20250713164757443.png)

> 站点截图

![image-20250713164829394](./docs/image-20250713164829394.png)

> 资产归纳整理

![image-20250713164940913](./docs/image-20250713164940913.png)

> 风险路径识别

![image-20250713164838437](./docs/image-20250713164838437.png)

图不传了，打码好累的说

### 论文参考

> 感谢各位专家提供的论文，本人在阅读完后发现什么都不懂，但还是硬着头皮写了出来，所以才会有很多bug

- CHEN Qing, LI Han, DU Yuejin, ZHANG Yirong, . Practice and thinking of cyberspace surveying and mapping technology[J]. Information and Communications Technology and Policy, 2021, 47(8): 30-38.
- 周杨,徐青,罗向阳,刘粉林,张龙,胡校飞.网络空间测绘的概念及其技术体系的研究[J].计算机科学,2018,45(5):1-7.
- 王宸东,郭渊博,甄帅辉,杨威超.网络资产探测技术研究[J].计算机科学,2018,45(12):24-31.
- 绿盟科技《网络空间地图测绘理论体系白皮书》https://www.shujiaowang.cn/uploads/20230702/db8df40f3c9a663ddd9ff1e203489940.pdf
- [ 全球网络空间测绘地图研究综述](https://jcs.iie.ac.cn/ch/reader/view_reference.aspx?pcid=5B3AB970F71A803DEACDC0559115BFCF0A068CD97DD29835&cid=8240383F08CE46C8B05036380D75B607&jid=09F0A586465924BAA255CE91FDD7C7DF&aid=E21E6737789C2A772C2343BD4521F616&yid=B6351343F4791CA3&vid=2B25C5E62F83A049&iid=94C357A881DFC066&sid=CA4FD0336C81A37A&eid=B31275AF3241DB2D)[J].微型机与应用

# 法律 && 免责声明

如果您下载、安装、使用、修改本工具及相关代码，即表明您信任本工具，在使用本工具时造成对您自己或他人任何形式的损失和伤害，我们不承担任何责任，如您在使用本工具的过程中存在任何非法行为，您需自行承担相应后果，我们将不承担任何法律及连带责任，请您务必审慎阅读、充分理解各条款内容，特别是免除或者限制责任的条款，并选择接受或不接受，除非您已阅读并接受本协议所有条款，否则您无权下载、安装或使用本工具，您的下载、安装、使用等行为即视为您已阅读并同意上述协议的约束，非引战，非水军，非反串，仅为个人感想，合法合宪，无任何衍生含义内容，不代表任何其他团体、个人，无任何隐喻，暗示，反串，碰瓷，蹭热度等想法。本人家庭和睦安康、无任何心理或精神疾病，智力正常完整接受了九年义务教育。本人观点及言论仅代表我个人一点浅薄的看法，非专业学术内容仅为个人理解，部分内容仅为猜测，不代表实际情况，与本人所在群体、父母亲朋、所在国家、省、市、地区无关，如有不同观点欢迎礼貌讨论、指正。本言论不含有对任何群体的歧视，不含有任何挑起对立的含义。本人认知范围浅薄，无专业团队，内容偏个人想法，如有误会歧义欢迎指正。如有疑惑欢迎私信质疑，本人会尽量——回复，未回复也可能是手滑没看到。本人使用字体为免费开源字体，无任何恶意侵权行为，评论中如果引用、化用了他人观点我会尽量表明出处，如有侵权请证明关联性，本人会尽快处理。本人的表达能力一般，如果文字过于欠揍绝非恶意鄙视某个人、团体、组织、群体。评论区其他网友的意见不代表本人想法，不代表本人意思，如有点赞到您不认可的内容纯属手滑，绝非故意针对你个人或你所在群体、团体、组织。本人神经天马行空，常常脱离常识，如有歧义欢迎指正。本人为地球人，热爱地球文化文明，严格遵守所在地区的法律法规，绝无任何反人类倾向，本人承诺未向三体发送过地球坐标，未向任何外星人、异次元文明、平行宇宙、其它宇宙、平行宇宙透露过地球信息。本人个人性别为男性，尊重男性、女性和其他性少数群体，坚定支持男女平等，男女两字的排序不分前后。尊重人权，不种族歧视，不地域黑。本人用词较为偏向网络口语，绝无任何恶意，绝无任何将严肃话题娱乐话的意图。本人承诺热爱动物、植物、对人体和自然环境有益的、无害的微生物，如若把人比喻成某种动物、植物或微生物仅为通俗调侃，绝无任何践踏人类人格、尊严、人权等意图，也绝无歧视该动物、植物、微生物的意图。本人素质为平均素质，发表言论不具备任何专业性，仅供参考。本人对自己发表内容会负所有责任。如看不惯可以拉黑处理。
。

## Star History

[![Star History Chart](https://api.star-history.com/svg?repos=Gh0xE9/NextAssets&type=Date)](https://www.star-history.com/#Gh0xE9/NextAssets&Date)
