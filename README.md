![](./docs/logo.png)

![Version](https://img.shields.io/badge/version-v0.0.1-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> **下一代全网攻击面分析平台，腾讯云/阿里云/AWS弹性全球分布式地区测绘、API接口分析、敏感信息分析、自动化漏洞攻击等平台**

---

- [简体中文](README.md)
- [繁體中文](README-zh-TW.md)
- [English](README-en-US.md)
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

## 功能特性

### 扫描引擎

- **双引擎分布式扫描**:自研 NextAssets 测绘引擎(端口扫描 / 服务识别 / Web 探测 / 网站截图 / GeoIP-ASN 归属)+ 嵌入式 fscan 引擎(POC 扫描 / 弱口令爆破 / 指纹识别 / API 路由提取 / 站点敏感信息提取与爬虫),按任务自由选择
- **目标切片分发**:大网段(/24+)与多目标列表自动展开并轮询切分,平均下发给所有在线节点,多引擎多任务并行扫描
- **不限时任务**:任务默认无时间上限,直至完成或手动取消;实时进度百分比与逐条过程日志(开放端口 / 服务识别 / 弱口令 / POC 命中)全程回传

### 分布式架构

- **多云弹性节点**:基于腾讯云 / 阿里云 / AWS 等多个云进行全球分布式弹性计算节点下发,cloud-init 自动安装扫描器,节点开机即自动注册上线
- **消息驱动**:NATS JetStream 持久化任务队列,节点注册 / 心跳 / Token 认证,断线自动重连,任务中断自动重投递
- **节点并发可调**:单节点并发任务数可配置,多任务多引擎同时执行互不阻塞

### 数据与可视化

- **资产管理**:项目 → 任务 → 资产全链路;跨任务资产自动去重(hash 聚合),来源任务聚合标签,完整增删改查
- **漏洞库**:弱口令、未授权访问、POC 命中自动入库,风险分级,来源任务可追溯
- **DSL 检索**:`ip` / `domain` / `port` / `hash` / `country` 等语法精确与组合查询
- **可视化**:站点关联图谱(任务-资产关系力导向图)、每日新增趋势、资产分布统计
- **全量日志**:扫描过程日志逐行持久化到数据库,任务详情随时完整回看

### 部署与运维

- **开箱即用**:`docker compose up -d` 一键拉起 PostgreSQL / Redis / NATS / 平台,数据库自动迁移,零配置文件
- **配置可视化**:腾讯云凭证、公网 NATS 地址、扫描器镜像、默认扫描参数等全部入库,Web 界面在线修改
- **截图取证**:Web 资产自动截图存档

## Lite版本部署



**⚠重要：以下为仓库离线版本（旧版本）部署教程**

## NextAssets旧版引擎部署

只需要 Docker(含 Compose 插件):

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
cp .env.example .env          # 修改 POSTGRES_PASSWORD / REDIS_PASSWORD / NATS_TOKEN / NATS_SYS_PASSWORD 为随机长字符串
docker run --rm natsio/nats-box nk -gen account -pubout   # 第一行填 NATS_CALLOUT_SEED,第二行填 NATS_CALLOUT_ISSUER
docker compose up -d --build  # 本地构建 nextassets-platform / nextassets-scanner 镜像
docker compose logs backend | grep -i password   # ADMIN_PASSWORD 留空时,查看首次生成的管理员密码
```

浏览器打开 `http://localhost:18080`,用管理员账号登录(首次登录后可在右上角修改密码)。首次启动会自动完成数据库迁移。

> 平台由 4 个服务组成:PostgreSQL 16、Redis 7(带口令)、NATS 2(JetStream + 节点级认证,默认只绑定本机 `127.0.0.1:14222`)、平台后端(Web 端口 `18080`,所有接口均需登录)。

**业务配置存放在数据库 `system_settings` 表,在「系统设置」页面修改**:默认扫描参数、扫描节点镜像与接入地址(`platform.public_nats_url`)、腾讯云凭证、AI 助手接口。云凭证和 AI Key 只写不读,设置 `SECRET_KEY` 后在数据库中加密存储。

### 添加扫描节点

1. 在「分布式节点」页点击「添加节点」,平台生成节点 Token 与启动命令(Token 只显示一次,平台只保存哈希)。
2. 在扫描机器上执行该命令,节点通过 NATS 回连平台,心跳和结果均带签名校验。每个节点使用独立的 NATS 凭据(用户 `node-<ID>`,密码即节点 Token),由平台通过 NATS auth callout 校验后只授权该节点自己的任务 / 结果 / 心跳 / 取消主题;删除节点或重置 Token 会立即断开其连接(配置见 `deploy/nats/nats.conf`)。远程节点接入前,把 `.env` 中 `NATS_BIND` 改为 `0.0.0.0` 并在防火墙中只放行扫描节点 IP。
3. 本机节点:把生成的 Token 填入 `.env` 的 `SCANNER_NODE_TOKEN`(`SCANNER_NODE_ID` 填节点 ID),再执行 `docker compose --profile agent up -d scanner`。

**GeoLite2 说明**:受 MaxMind EULA 限制,GeoLite2-City.mmdb / GeoLite2-ASN.mmdb 不随仓库分发,请自行下载后放到 `./scanner/mmdb/` 目录(scanner 容器以只读方式挂载到 `/app/mmdb`),用于 ASN 与地理位置识别。

![image-20250713155509753](./docs/image-20250713155509753.png)

### 架构说明

系统分为两大部分：**平台**（Go 后端 + 内嵌前端的单体服务，态势聚合与任务调度）和**扫描器**（分布式探针 Agent）。

![image-20250709001409876](./docs/image-20250709001409876.png)

- 平台：Web UI、资产管理、语法搜索、系统设置，全部业务配置存于数据库；通过 NATS（JetStream）向扫描节点分发任务并回收结果。
- 扫描器：`nextassets_scanner agent` 模式启动，连接 NATS 接收任务，双引擎设计 —— `nextassets` 自研引擎（端口扫描 / HTTP 探测 / 截图 / GeoIP）+ `fscan` 嵌入式 SDK 引擎（弱口令 / POC / 服务识别）。
- 节点管理：在 Web 界面统一管理扫描节点，并支持腾讯云 CVM 弹性节点一键拉起 / 销毁。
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
