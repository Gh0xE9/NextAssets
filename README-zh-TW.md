# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.1-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> 下一代全網攻擊面分析平臺，全球分佈式地區測繪、API介面分析、敏感資訊分析、自動化漏洞攻擊等平臺


---

- [简体中文](README.md)
- [繁體中文](README-zh-TW.md)
- [English](README-en-US.md)
- [조선어](README-ko-KP.md)

## 項目簡介

NextAssets 是一個面向網絡安全從業者與互聯網情報分析人員的自動化資產發現與管理平臺，支持多維度的網絡空間測繪與資產管理，覆蓋域名、IP、端口等核心信息。
平臺提供 HTTP/HTTPS 掃描、安全掃描、漏洞掃描、組件與指紋識別、自動化 Fuzzing、JavaScript 安全分析、SSL 證書分析等能力，用於高效完成網絡空間測繪與威脅關聯分析。

系統會對採集到的掃描結果自動進行數據清洗與去重，並支持對 SRC（安全應急響應中心）項目的自動化監控。

> PS：如果你覺得這個項目眼熟，那就對了！如有雷同，純屬巧合。

之前我用 Python 寫過一個非常拉胯的版本：https://github.com/Gh0xE9/NextAssets

版本已進化為 SaaS 版，我們提供授權用的資產測繪，詳情請發送郵件 `contact@nextassets.example` 備註 **[测绘申请] XXX单位外部攻击面测绘**，下面為部分截圖

![](./docs/images/screen.jpg)

![](./docs/images/index.jpg)

![](./docs/images/assets.jpg)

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
- **漏洞庫**:弱口令、未授權存取、POC 命中自動入庫,風險分級,來源任務可追溯
- **DSL 檢索**:`ip` / `domain` / `port` / `hash` / `country` 等語法精確與組合查詢
- **視覺化**:站點關聯圖譜(任務-資產關係力導向圖)、每日新增趨勢、資產分佈統計
- **全量日誌**:掃描過程日誌逐行持久化到資料庫,任務詳情隨時完整回看

### 部署與運維

- **開箱即用**:`docker compose up -d` 一鍵拉起 PostgreSQL / Redis / NATS / 平台,資料庫自動遷移,零配置檔案
- **配置視覺化**:騰訊雲憑證、公網 NATS 位址、掃描器映像、預設掃描參數等全部入庫,Web 介面線上修改
- **截圖取證**:Web 資產自動截圖存檔

> 資產輪詢的用法 —— 先用命令行版本，比內置的那個好使

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d example.com,blog.example.com --brute -t 64 -g "演示站点"
```

![](./docs/images/muzumi.png)

**⚠重要：以下為倉庫離線版本部署教程**

## 快速開始

只需要 Docker（含 Compose 外掛），沒有 .env，沒有配置文件：

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
docker compose up -d
```

然後瀏覽器打開 `http://localhost:18080` 即可。首次啟動會自動連接 PostgreSQL 並完成數據庫遷移，不需要手動建庫導表。

> 平臺內建 5 個基礎設施服務：PostgreSQL 16、Redis 7、NATS 2（JetStream，宿主機映射端口 `14222` 供雲端掃描節點回連）、以及平臺後端（Web 界面映射在宿主機 `18080` 端口）。

**所有業務配置都存在數據庫 `system_settings` 表裏，直接在前端「系統設置」頁面修改**，包括：

- 騰訊雲 AK/SK（`cloud.secret_id` / `cloud.secret_key`，用於雲端資產同步與 CVM 彈性節點）
- 公網 NATS 地址（`platform.public_nats_url`，供外部掃描節點回連）
- 掃描器鏡像、默認掃描參數等

## 添加掃描節點

1. 在 Web 界面的節點管理頁面創建一個節點，平臺會生成一條帶 `NEXTASSETS_NODE_ID` / `NEXTASSETS_NODE_TOKEN` 的 `docker run` 命令。
2. 把這條命令複製到你的掃描機器上執行，掃描器（`gh0xe9/nextassets-scanner` 鏡像）會通過 NATS 回連平臺並自動接管任務分發。
3. 也可以在本機直接跑一個內置節點：`docker compose --profile agent up -d`（節點 ID、Token、NATS 地址通過 compose 環境變量 `NEXTASSETS_NODE_ID`、`NEXTASSETS_NODE_TOKEN`、`NEXTASSETS_NATS_URL` 注入，詳見 `docker-compose.yml`）。

**GeoLite2 說明**：受 MaxMind EULA 限制，GeoLite2-City.mmdb / GeoLite2-ASN.mmdb 不隨倉庫分發，請自行從 MaxMind 下載後放到 `./nextassets_scanner/mmdb/` 目錄（agent 容器會以只讀方式掛載到 `/app/mmdb`），用於 ASN 與地理位置識別。

![image-20250713155509753](./docs/images/image-20250713155509753.png)

## 本地開發

- 後端：Go 1.26，`go run .`（需要可用的 PostgreSQL / Redis / NATS）。
- 前端：pnpm 12 + Node 22，`pnpm install && pnpm dev`；`pnpm build` 產物會嵌入 Go 二進制（`dict/`）一起打包。

## 架構說明

系統分為兩大部分：**平臺**（Go 後端 + 內嵌前端的單體服務，態勢聚合與任務調度）和**掃描器**（分佈式探針 Agent）。

![image-20250709001409876](./docs/images/image-20250709001409876.png)

- 平臺：Web UI、資產管理、語法搜索、系統設置，全部業務配置存於數據庫；通過 NATS（JetStream）向掃描節點分發任務並回收結果。
- 掃描器：`nextassets_scanner agent` 模式啟動，連接 NATS 接收任務，雙引擎設計 —— `nextassets` 自研引擎（端口掃描 / HTTP 探測 / 截圖 / GeoIP）+ `fscan` 嵌入式 SDK 引擎（弱口令 / POC / 服務識別）。
- 節點管理：在 Web 界面統一管理掃描節點，並支持騰訊雲 CVM 彈性節點一鍵拉起 / 銷毀。
- 任務模型：項目 → 任務的層級結構，資產跨任務自動去重，並保留來源任務標記。

掃描器獨立運行，可以分佈式部署到不同機器上，只要能回連平臺的 NATS 地址即可。

我自己的掃描配置：從 Amazon、Vultr 之類的廠商各弄了三台 VPS，節點分佈在日本、美國、新加坡，以及中國香港、中國台灣等地區。掃描任務從這些節點發起，數據最終彙總回一台服務器。

## 語法指南

首頁有一個搜索框，輸入對應語法即可檢索資產。

> 搜索

![image-20250713162049187](./docs/images/image-20250713162049187.png)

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

![image-20250713164642611](./docs/images/image-20250713164642611.png)

> 數據展示

![image-20250714132631395](./docs/images/image-20250714132631395.png)

![image-20250714132617620](./docs/images/image-20250714132617620.png)

![image-20250714132525069](./docs/images/image-20250714132525069.png)

![image-20250714131828920](./docs/images/image-20250714131828920.png)

![image-20250713160959980](./docs/images/image-20250713160959980.png)

> 敏感信息識別

![image-20250713164757443](./docs/images/image-20250713164757443.png)

> 站點截圖

![image-20250713164829394](./docs/images/image-20250713164829394.png)

> 資產歸納整理

![image-20250713164940913](./docs/images/image-20250713164940913.png)

> 風險路徑識別

![image-20250713164838437](./docs/images/image-20250713164838437.png)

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
