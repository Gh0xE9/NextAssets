# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.3-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> 下一代全網攻擊面分析平臺，全球分佈式地區測繪、API介面分析、敏感資訊分析、自動化漏洞攻擊等平臺


---

- [简体中文](README-zh-CN.md)
- [繁體中文](README-zh-TW.md)
- [English](README.md)
- [조선어](README-ko-KP.md)

> 2026 年 12 月 1 日後的操作說明（首次部署自動生成 `.env`、被動測繪、掃描策略、資產變更、暴露監測、通知與多用戶權限）以 [簡體中文 README](README-zh-CN.md) 和 [English README](README.md) 為準。 MCP 介面說明見這兩份文件。本文件的 Lite 部署步驟仍然有效。全新主機可執行 `./scripts/up.sh -d` 或 `make env`：僅在缺少 `.env` 時生成隨機密鑰和 NATS 密鑰，已有檔案不會被覆蓋；直接執行 `docker compose up` 仍需事先準備好 `.env`。


## 項目簡介

NextAssets 是一個面向網絡安全從業者與互聯網情報分析人員的自動化資產發現與管理平臺，支持多維度的網絡空間測繪與資產管理，覆蓋域名、IP、端口等核心信息。
平臺提供 HTTP/HTTPS 掃描、安全掃描、漏洞掃描、組件與指紋識別、自動化 Fuzzing、JavaScript 安全分析、SSL 證書分析等能力，用於高效完成網絡空間測繪與威脅關聯分析。

系統會對採集到的掃描結果自動進行數據清洗與去重，並支持對 SRC（安全應急響應中心）項目的自動化監控。

> PS：如果你覺得這個項目眼熟，那就對了！如有雷同，純屬巧合。

之前我用 Python 寫過一個非常拉胯的版本：https://github.com/Gh0xE9/NextAssets

版本已進化為 SaaS 版，我們提供授權用的資產測繪，詳情請發送郵件 `contact@nextassets.example` 備註 **[测绘申请] XXX单位外部攻击面测绘**，下面為部分截圖

![](./docs/screen.jpg)

![](./docs/index.jpg)

![](./docs/assets.jpg)

## 介面截圖(開源版)

以下截圖來自本倉庫目前版本,執行在本機示範環境中:掃描目標都是本機啟動的服務,AWS 資料來自本機的 moto 模擬端點,不涉及真實雲端帳號。介面語言預設跟隨瀏覽器,也可以在右上角切換中文 / English(目前提供簡體中文與英文介面)。

| | |
| --- | --- |
| ![登入頁](./docs/images/zh/ui/01-login.png) | ![首頁](./docs/images/zh/ui/02-dashboard.png) |
| 登入頁 | 首頁 |
| ![資產中心](./docs/images/zh/ui/03-assets.png) | ![資產詳情](./docs/images/zh/ui/04-asset-detail.png) |
| 資產中心 | 資產詳情 |
| ![任務詳情與漏洞](./docs/images/zh/ui/05-task-detail.png) | ![定時複掃與變更記錄](./docs/images/zh/ui/06-project-monitor.png) |
| 任務詳情與漏洞 | 定時複掃與變更記錄 |
| ![分散式節點](./docs/images/zh/ui/07-nodes.png) | ![通知設定(含通知語言)](./docs/images/zh/ui/08-notify-settings.png) |
| 分散式節點 | 通知設定(含通知語言) |
| ![AWS 資產同步](./docs/images/zh/ui/09-aws-settings.png) | ![同步後的 AWS 資產](./docs/images/zh/ui/10-aws-assets.png) |
| AWS 資產同步 | 同步後的 AWS 資產 |
| ![切換介面語言](./docs/images/zh/ui/11-language-switch.png) |  |
| 切換介面語言 |  |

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



全部命中進入漏洞中心，並自動關聯到資產。

![漏洞中心](./docs/images/capabilities/zh-vuln-center.png)

第三方掃描結果透過「匯入結果」對話方塊進入資產中心。

![匯入掃描結果](./docs/images/capabilities/zh-import.png)

ICP 備案與股權穿透在獨立的「企業情報」頁。

![企業情報](./docs/images/capabilities/zh-intel.png)

任務詳情逐條回傳即時掃描日誌。

![即時掃描日誌](./docs/images/capabilities/zh-task-logs.png)


## 功能特性

### 掃描引擎

- **雙引擎分散式掃描**:自研 NextAssets 測繪引擎(埠掃描 / 服務識別 / Web 探測 / 網站截圖 / GeoIP-ASN 歸屬)+ 內嵌 fscan 引擎(POC 掃描 / 弱口令爆破 / 指紋識別 / API 路由提取 / 站點敏感資訊提取與爬蟲),按任務自由選擇
- **目標切片分發**:大網段(/24+)與多目標列表自動展開並輪詢切分,平均下發給所有在線節點,多引擎多任務並行掃描
- **不限時任務**:任務預設無時間上限,直至完成或手動取消;實時進度百分比與逐條過程日誌(開放埠 / 服務識別 / 弱口令 / POC 命中)全程回傳

### 分散式架構

- **多雲彈性節點**:基於騰訊雲 / 阿里雲 / AWS 等多個雲進行全球分散式彈性計算節點下發,cloud-init 自動安裝掃描器,節點開機即自動註冊上線
- **訊息驅動**:NATS JetStream 持久化任務佇列,節點註冊 / 心跳 / Token 認證,斷線自動重連,任務中斷自動重投遞
- **節點並發可調**:單節點並發任務數可配置,多任務多引擎同時執行互不阻塞

### 資料與視覺化

- **資產管理**:專案 → 任務 → 資產全鏈路;跨任務資產自動去重(hash 聚合),來源任務聚合標籤,完整增刪改查
- **漏洞中心**:獨立的「漏洞中心」頁面匯總所有資產上已證實的命中（例如 SSH 弱口令和內建 POC 名稱），可篩選、匯出並跳轉到對應資產。弱口令和未授權類命中需有服務指紋或可識別回應支持；純 HTTP 200 不會記為預設密碼，重複命中會合併
- **節點啟用與停用**:分散式節點可停用而不必刪除。停用後不再分配新任務，進行中的任務會跑完，尚未開始的任務回到佇列。啟用後重新加入節點池
- **DSL 檢索**:`ip` / `domain` / `port` / `hash` / `country` 等語法精確與組合查詢
- **視覺化**:站點關聯圖譜(任務-資產關係力導向圖)、每日新增趨勢、資產分佈統計
- **全量日誌**:掃描過程日誌逐行持久化到資料庫,任務詳情隨時完整回看

### 部署與運維

- **開箱即用**:`docker compose up -d` 一鍵拉起 PostgreSQL / Redis / NATS / 平台,資料庫自動遷移,零配置檔案
- **配置視覺化**:騰訊雲憑證、公網 NATS 位址、掃描器映像、預設掃描參數等全部入庫,Web 介面線上修改
- **截圖取證**:Web 資產自動截圖存檔
- **中英文介面**:前端完整支援簡體中文 / English,預設跟隨瀏覽器語言,右上角或登入頁可切換;後端、掃描器與啟動日誌統一為英文;報告匯出跟隨介面語言,變化通知語言在「系統設定 → 通知」中選擇
- **AWS 資產來源**:透過官方 AWS SDK for Go v2 唯讀同步 EC2 執行個體與彈性 IP 到資產中心,憑證加密儲存,見下文「AWS 資產來源」

> 資產輪詢的用法 —— 先用命令行版本，比內置的那個好使

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d example.com,blog.example.com --brute -t 64 -g "演示站点"
```


### 檢測規則

- **使用者指紋庫**（`/rules`）:自訂 Web 指紋規則（回應標頭 / 回應體 / 標題 / favicon 雜湊按 AND 組合，支援版本擷取正則），隨每次掃描任務下發到節點，與內建規則並存；支援 YAML / JSON 批次匯入和離線測試
- **Nuclei 引擎**:維護 Nuclei YAML 範本庫（多文件匯入、按內容去重、啟停）。任務勾選 Nuclei 引擎後，啟用的範本打包下發到節點執行，命中寫入漏洞中心並關聯資產；節點映像內建 nuclei
- **子網域爆破**:任務精靈開關，內建約 10 萬級字典，支援取消、泛解析過濾、自訂字典與條數上限；發現的子網域直接併入本次掃描
- **結果入庫掃描**:資產中心一鍵匯入第三方掃描結果（純文字 / fscan 輸出 / Nuclei JSONL / Nmap XML 自動識別），歸檔到專案並支援一鍵複掃

## Lite 版本部署

下面是當前版本(平臺 + 分散式掃描節點,全部本地構建映象)從零部署的完整步驟。每一步的截圖都來自一次真實部署:Debian 13 + Docker 26.1 + Compose 2.26,終端和瀏覽器都在同一臺桌面上操作。截圖中的口令、Token 和賬戶種子已打碼。

### 0. 準備環境

- 一臺 Linux 主機,已安裝 Docker 和 Compose v2 外掛(`docker compose version` 能輸出版本)、`git`、`openssl`。
- 需要用到的埠:Web `18080`(所有介面都需要登入);NATS `14222`(預設只繫結 `127.0.0.1`,遠端節點接入時才需要對外開放)。
- 構建映象時需要訪問 npm 與 Go 模組代理;國內網路可在 `.env` 中設定 `NPM_REGISTRY` / `GOPROXY`(見 `.env.example` 末尾)。

![準備環境](./docs/images/zh/lite-deploy/01-prerequisites.png)

### 1. 拉取程式碼

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
```

![拉取程式碼](./docs/images/zh/lite-deploy/02-clone.png)

> 截圖環境是從內網映象倉庫克隆的,內容與 GitHub 倉庫同步後一致。

### 2. 配置 `.env`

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

| 變數 | 說明 |
| --- | --- |
| `POSTGRES_PASSWORD` / `REDIS_PASSWORD` | 資料庫與 Redis 口令,必填 |
| `NATS_TOKEN` | 平臺自身連線 NATS 的口令(NATS 使用者 `platform`),必填 |
| `NATS_SYS_PASSWORD` | NATS 系統賬戶口令,平臺用它在刪除節點或重置 Token 時斷開該節點的連線,必填 |
| `NATS_CALLOUT_SEED` / `NATS_CALLOUT_ISSUER` | 節點級憑據的簽發金鑰,必填。有 Go 環境也可用 `cd backend && go run . gen-nats-key` 生成 |
| `ADMIN_USER` / `ADMIN_PASSWORD` | 管理員賬號。`ADMIN_PASSWORD` 留空時首次啟動隨機生成,並強制首次登入後修改 |
| `SECRET_KEY` | 敏感配置的加密主金鑰,建議設定 |
| `WEB_BIND` / `WEB_PORT` | Web 監聽,預設 `0.0.0.0:18080`;只給本機用可改為 `127.0.0.1` |
| `NATS_BIND` / `NATS_PORT` | NATS 監聽,預設 `127.0.0.1:14222` |
| `SCANNER_NODE_ID` / `SCANNER_NODE_TOKEN` | 本機掃描節點的憑據,第 6 步再填 |

### 3. 構建本地映象

映象全部從原始碼本地構建(`nextassets-platform` 含前端與後端,`nextassets-scanner` 是掃描節點),不依賴 Docker Hub 上的預構建映象。

```bash
docker compose --profile agent build
docker images | grep nextassets
```

![構建映象](./docs/images/zh/lite-deploy/04-build-images.png)

### 4. 啟動

```bash
docker compose up -d
docker compose ps
```

平臺由 4 個服務組成:PostgreSQL 16、Redis 7、NATS 2(JetStream + 節點級認證)、平臺後端。首次啟動會自動建表與遷移。

![啟動服務](./docs/images/zh/lite-deploy/05-compose-up.png)

### 5. 首次登入並修改密碼

`ADMIN_PASSWORD` 留空時,初始密碼只列印在後端首次啟動的日誌裡:

```bash
docker compose logs backend | grep -A2 "admin account initialized"
```

![初始密碼日誌](./docs/images/zh/lite-deploy/06-admin-password-log.png)

瀏覽器開啟 `http://<服务器 IP>:18080`,用 `admin` 和初始密碼登入:

![登入頁](./docs/images/zh/lite-deploy/07-login.png)

使用初始密碼登入後會強制彈出「修改管理員密碼」,改完才能繼續使用:

![強制修改密碼](./docs/images/zh/lite-deploy/08-force-change-password.png)

![首頁](./docs/images/zh/lite-deploy/09-dashboard.png)

### 6. 新增掃描節點並接入

1. 「分散式節點」頁點選「新增節點」,填寫節點名稱後點「建立並生成接入命令」:

   ![新增節點](./docs/images/zh/lite-deploy/10-node-create.png)

2. 彈窗裡給出節點 ID、節點 Token 和啟動命令。**Token 只顯示這一次**,平臺只儲存雜湊;遺失後可在節點操作裡「重置 Token」。每個節點使用獨立的 NATS 憑據(使用者 `node-<ID>`,密碼即節點 Token),只能訪問自己的任務、結果、心跳和取消通道;刪除節點或重置 Token 後平臺會立即斷開它的連線。

   ![接入資訊](./docs/images/zh/lite-deploy/11-node-connect-info.png)

3. **本機節點**(和平臺同一臺機器,走 compose 內網):把節點 ID 和 Token 寫進 `.env` 後啟動 `scanner` 服務。

   ```bash
   # .env
   SCANNER_NODE_ID=<弹窗中的节点 ID>
   SCANNER_NODE_TOKEN=<弹窗中的 Token>

   docker compose --profile agent up -d scanner
   docker compose logs scanner | tail
   ```

   日誌出現 `connected to NATS` 和 `subscribed to task subject: scan.tasks.<ID>` 即接入成功:

   ![啟動本機節點](./docs/images/zh/lite-deploy/12-scanner-up.png)

   回到「分散式節點」頁,節點狀態變為「線上」:

   ![節點線上](./docs/images/zh/lite-deploy/13-node-online.png)

4. **遠端節點**(其他機器):先在「系統設定 → 掃描節點」填寫節點接入地址(例如 `nats://<平台公网 IP>:14222`),把 `.env` 中 `NATS_BIND` 改為 `0.0.0.0` 後執行 `docker compose up -d nats`,並在防火牆中只放行掃描節點 IP;然後在掃描機器上執行彈窗中的「Docker」或「二進位制」啟動命令。

**GeoLite2 說明**:受 MaxMind EULA 限制,GeoLite2-City.mmdb / GeoLite2-ASN.mmdb 不隨倉庫分發。需要 ASN 與地理位置識別時請自行下載,放到 `./scanner/mmdb/`(scanner 容器以只讀方式掛載到 `/app/mmdb`);不放也能正常掃描。

### 7. 建立第一個專案並掃描

> 只掃描你擁有或已獲授權的目標。下面的演示目標是在 compose 內網裡臨時起的一個 nginx 容器。

```bash
docker run -d --name demo-web --network nextassets_default nginx:alpine
docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' demo-web
```

![演示目標](./docs/images/zh/lite-deploy/14-demo-target.png)

1. 「專案管理」→「新建專案」:

   ![新建專案](./docs/images/zh/lite-deploy/15-project-create.png)

2. 進入專案,點「建立任務」。第一步貼上目標(IP、網段、域名、URL 混合貼上,自動識別):

   ![填寫目標](./docs/images/zh/lite-deploy/16-task-targets.png)

3. 第二步選擇引擎和引數:埠預設、併發、超時;NextAssets 引擎還可以開啟網站截圖、目錄探測(內建小字典,限速)和同源爬蟲:

   ![掃描引數](./docs/images/zh/lite-deploy/17-task-params.png)

4. 第三步確認後「確認下發」:

   ![確認下發](./docs/images/zh/lite-deploy/18-task-confirm.png)

5. 任務完成後可以在專案、任務詳情和資產詳情中檢視結果;任務支援暫停、恢復、斷點續掃和失敗自動重試,專案頁右上角可匯出 Excel / PDF 報告,「監控與變更」頁可開啟定時復掃與釘釘 / 飛書 / 企業微信 / Webhook 通知。

   ![專案任務](./docs/images/zh/lite-deploy/19-project-tasks.png)

   ![任務詳情](./docs/images/zh/lite-deploy/20-task-detail.png)

   ![資產詳情](./docs/images/zh/lite-deploy/21-asset-detail.png)

### 8. 常見問題排查

```bash
docker compose --profile agent ps -a                      # 各服务状态
docker compose exec -T backend wget -qO- http://nats:8222/healthz
docker compose logs --tail 50 backend                     # 平台日志
docker compose logs --tail 50 scanner                     # 节点日志
```

![排查命令](./docs/images/zh/lite-deploy/22-troubleshooting.png)

- **`docker compose` 提示「請在 .env 中設定 …」**:對應變數為空,回到第 2 步補齊。
- **`backend` 反覆重啟,日誌裡是 `Redis connection failed: … i/o timeout`(或 NATS 連線超時)**:容器之間網路不通,通常是宿主機防火牆攔截了 Docker 網橋的轉發。用 `iptables -S FORWARD`(以及 `iptables-legacy -S FORWARD`)檢查是否預設 DROP,放行 Docker 網橋(`br-*`)的轉發後重啟。
- **構建在 `pnpm install` 階段報 `ERR_PNPM_LOCKFILE_CONFIG_MISMATCH`**:程式碼過舊,`git pull` 到最新版本後重新構建。
- **節點一直「未接入」**:看 `docker compose logs scanner`。出現 `Authorization Violation` 說明 ID 或 Token 不對(Token 只顯示一次,可在節點操作中重置後更新 `.env` 再 `docker compose --profile agent up -d scanner`);遠端節點還要檢查節點接入地址、`NATS_BIND` 和防火牆。
- **找不到初始密碼**:初始密碼只在首次初始化的日誌裡出現一次。還沒有資料時,可以 `docker compose down -v` 清空資料卷後重新 `up -d`(會刪除全部資料)。
- **PDF 報告無法生成**:平臺映象已內建中文字型;自行編譯執行時請安裝 `wqy-zenhei` 等 TrueType 中文字型,或設定 `NEXTASSETS_PDF_FONT` 指向 `.ttf` / `.ttc` 檔案。
- **升級**:`git pull && docker compose --profile agent build && docker compose --profile agent up -d`。

**業務配置存放在資料庫 `system_settings` 表,在「系統設定」頁面修改**:預設掃描引數、失敗重試與中斷續掃、變化通知渠道、掃描節點映象與接入地址(`platform.public_nats_url`)、騰訊雲憑證、AWS 憑證、AI 助手介面、通知語言。金鑰類配置只寫不讀,設定 `SECRET_KEY` 後加密儲存。

### AWS 資產來源(EC2 / 彈性 IP)

平台可以把 AWS 帳號裡的 EC2 執行個體和彈性 IP 同步為資產,使用官方 AWS SDK for Go v2,只呼叫唯讀介面 `ec2:DescribeInstances`、`ec2:DescribeAddresses`、`ec2:DescribeRegions`。

1. 在 IAM 中單獨建立一個使用者,只授予下面的最小權限策略(這幾個 Describe 操作不支援資源層級權限,`Resource` 只能是 `*`):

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

2. 「系統設定 → AWS」填寫 Access Key ID、Secret Access Key 和同步區域(逗號分隔,例如 `us-east-1,ap-northeast-1`)。兩個金鑰只寫不讀,設定 `SECRET_KEY` 後以 AES-GCM 加密入庫;平台只使用這裡儲存的金鑰,不讀取主機的環境變數或 `~/.aws`。
3. 點「測試連線」,可選一個專案,再點「立即同步」。執行中的執行個體和已綁定的彈性 IP 記為線上,已停止的執行個體和未綁定的彈性 IP 記為離線;同一 IP 與掃描結果合併為同一筆資產,標籤為 `aws`、`ec2`/`eip` 和區域。

![AWS 資產同步](./docs/images/zh/ui/09-aws-settings.png)

匯入本身不發起掃描,只掃描你擁有或已獲授權的位址。介面、匯入規則和測試方法見 [docs/aws.zh-CN.md](docs/aws.zh-CN.md)(簡體中文)。

## 本地開發

- 後端：Go 1.27.4+，`go run .`（需要可用的 PostgreSQL / Redis / NATS）。
- 前端：pnpm 12 + Node 22，`pnpm install && pnpm dev`；`pnpm build` 產物會嵌入 Go 二進制（`dict/`）一起打包。

## 架構說明

系統分為兩大部分：**平臺**（Go 後端 + 內嵌前端的單體服務，態勢聚合與任務調度）和**掃描器**（分佈式探針 Agent）。

![image-20250709001409876](./docs/image-20250709001409876.png)

- 平臺：Web UI、資產管理、語法搜索、系統設置，全部業務配置存於數據庫；通過 NATS（JetStream）向掃描節點分發任務並回收結果。
- 掃描器：`nextassets_scanner agent` 模式啟動，連接 NATS 接收任務，雙引擎設計 —— `nextassets` 自研引擎（端口掃描 / HTTP 探測 / 截圖 / GeoIP）+ `fscan` 嵌入式 SDK 引擎（弱口令 / POC / 服務識別）。
- 節點管理：在 Web 界面統一管理掃描節點，並支持騰訊雲 CVM 彈性節點一鍵拉起 / 銷毀。
- 任務模型：項目 → 任務的層級結構，資產跨任務自動去重，並保留來源任務標記。

掃描器獨立運行，可以分佈式部署到不同機器上，只要能回連平臺的 NATS 地址即可。

我自己的掃描配置：從 Amazon、Vultr 之類的廠商各弄了三台 VPS，節點分佈在日本、美國、新加坡，以及中國香港、中國台灣等地區。掃描任務從這些節點發起，數據最終彙總回一台服務器。

## 語法指南

首頁有一個搜索框，輸入對應語法即可檢索資產。

> 搜索

![image-20250713162049187](./docs/image-20250713162049187.png)

- 語法明細

```bash
ip	查詢資產IP	ip="116.62.191.10"
ip.port	端口 (context.ports)	支持 IN、=、!=
domain	域名	domain="example.com"
hash	資產hash	hash="c4ca4238a0b923820dcc509a6f75849b"
country	國家	country="cn"
province	省份	province="福建"
create_time	創建時間	create_time>="1989-01-01"
update_time	更新時間	update_time>="1989-01-01"
```

## 數據展示

> 態勢大屏

![image-20250713164642611](./docs/image-20250713164642611.png)

> 數據展示

![image-20250714132631395](./docs/image-20250714132631395.png)

![image-20250714132617620](./docs/image-20250714132617620.png)

![image-20250714132525069](./docs/image-20250714132525069.png)

![image-20250714131828920](./docs/image-20250714131828920.png)

![image-20250713160959980](./docs/image-20250713160959980.png)

> 敏感信息識別

![image-20250713164757443](./docs/image-20250713164757443.png)

> 站點截圖

![image-20250713164829394](./docs/image-20250713164829394.png)

> 資產歸納整理

![image-20250713164940913](./docs/image-20250713164940913.png)

> 風險路徑識別

![image-20250713164838437](./docs/image-20250713164838437.png)

圖不傳了，打碼好累的說

## 論文參考

> 感謝各位專家提供的論文，本人在閱讀完後發現什麼都不懂，但還是硬著頭皮寫了出來，所以才會有很多bug

- CHEN Qing, LI Han, DU Yuejin, ZHANG Yirong, . Practice and thinking of cyberspace surveying and mapping technology[J]. Information and Communications Technology and Policy, 2021, 47(8): 30-38.
- 周杨,徐青,罗向阳,刘粉林,张龙,胡校飞.网络空间测绘的概念及其技术体系的研究[J].计算机科学,2018,45(5):1-7.
- 王宸东,郭渊博,甄帅辉,杨威超.网络资产探测技术研究[J].计算机科学,2018,45(12):24-31.
- 绿盟科技《网络空间地图测绘理论体系白皮书》https://www.shujiaowang.cn/uploads/20230702/db8df40f3c9a663ddd9ff1e203489940.pdf
- [ 全球网络空间测绘地图研究综述](https://jcs.iie.ac.cn/ch/reader/view_reference.aspx?pcid=5B3AB970F71A803DEACDC0559115BFCF0A068CD97DD29835&cid=8240383F08CE46C8B05036380D75B607&jid=09F0A586465924BAA255CE91FDD7C7DF&aid=E21E6737789C2A772C2343BD4521F616&yid=B6351343F4791CA3&vid=2B25C5E62F83A049&iid=94C357A881DFC066&sid=CA4FD0336C81A37A&eid=B31275AF3241DB2D)[J].微型机与应用

## 法律 && 免責聲明

如果您下載、安裝、使用、修改本工具及相關代碼，即表明您信任本工具，在使用本工具時造成對您自己或他人任何形式的損失和傷害，我們不承擔任何責任，如您在使用本工具的過程中存在任何非法行為，您需自行承擔相應後果，我們將不承擔任何法律及連帶責任，請您務必審慎閱讀、充分理解各條款內容，特別是免除或者限制責任的條款，並選擇接受或不接受，除非您已閱讀並接受本協議所有條款，否則您無權下載、安裝或使用本工具，您的下載、安裝、使用等行為即視為您已閱讀並同意上述協議的約束，非引戰，非水軍，非反串，僅為個人感想，合法合憲，無任何衍生含義內容，不代表任何其他團體、個人，無任何隱喻，暗示，反串，碰瓷，蹭熱度等想法。本人家庭和睦安康、無任何心理或精神疾病，智力正常完整接受了九年義務教育。本人觀點及言論僅代表我個人一點淺薄的看法，非專業學術內容僅為個人理解，部分內容僅為猜測，不代表實際情況，與本人所在群體、父母親朋、所在國家、省、市、地區無關，如有不同觀點歡迎禮貌討論、指正。本言論不含有對任何群體的歧視，不含有任何挑起對立的含義。本人認知範圍淺薄，無專業團隊，內容偏個人想法，如有誤會歧義歡迎指正。如有疑惑歡迎私信質疑，本人會盡量——回覆，未回覆也可能是手滑沒看到。本人使用字體為免費開源字體，無任何惡意侵權行為，評論中如果引用、化用了他人觀點我會盡量表明出處，如有侵權請證明關聯性，本人會盡快處理。本人的表達能力一般，如果文字過於欠揍絕非惡意鄙視某個人、團體、組織、群體。評論區其他網友的意見不代表本人想法，不代表本人意思，如有按讚到您不認可的內容純屬手滑，絕非故意針對你個人或你所在群體、團體、組織。本人神經天馬行空，常常脫離常識，如有歧義歡迎指正。本人為地球人，熱愛地球文化文明，嚴格遵守所在地區的法律法規，絕無任何反人類傾向，本人承諾未向三體發送過地球座標，未向任何外星人、異次元文明、平行宇宙、其它宇宙、平行宇宙透露過地球信息。本人個人性別為男性，尊重男性、女性和其他性少數群體，堅定支持男女平等，男女兩字的排序不分前後。尊重人權，不種族歧視，不地域黑。本人用詞較為偏向網絡口語，絕無任何惡意，絕無任何將嚴肅話題娛樂話的意圖。本人承諾熱愛動物、植物、對人體和自然環境有益的、無害的微生物，如若把人比喻成某種動物、植物或微生物僅為通俗調侃，絕無任何踐踏人類人格、尊嚴、人權等意圖，也絕無歧視該動物、植物、微生物的意圖。本人素質為平均素質，發表言論不具備任何專業性，僅供參考。本人對自己發表內容會負所有責任。如看不慣可以拉黑處理。
。

## Star History

[![Star History Chart](https://api.star-history.com/svg?repos=Gh0xE9/NextAssets&type=Date)](https://www.star-history.com/#Gh0xE9/NextAssets&Date)
