# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.1-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> 下一代全網攻擊面分析平臺，全球分佈式地區測繪、API介面分析、敏感資訊分析、自動化漏洞攻擊等平臺

<!--
bugbountymasterclass.com
fakeusername: icecliffs
fakepassword: icecliffs
-->

---

<div align="center">  
    <img src="./assets/不安です.png"> 
</div> 

- [简体中文](README.md)
- [繁體中文](README-zh-TW.md)
- [English](README-en-US.md)
- [조선어](README-ko-KP.md)

## 項目簡介

NextAssets 是一個面向網絡安全從業者與互聯網情報分析人員的自動化資產發現與管理平臺，支持多維度的網絡空間測繪與資產管理，覆蓋域名、IP、端口等核心信息。
平臺提供 HTTP/HTTPS 掃描、安全掃描、漏洞掃描、組件與指紋識別、自動化 Fuzzing、JavaScript 安全分析、SSL 證書分析等能力，用於高效完成網絡空間測繪與威脅關聯分析。

系統會對採集到的掃描結果自動進行數據清洗與去重，並支持對 SRC（安全應急響應中心）項目的自動化監控。

> PS：如果你覺得這個項目眼熟，那就對了！如有雷同，純屬巧合。

之前我用 Python 寫過一個非常拉胯的版本：http://github.com/icecliffs/Cliffscan

版本已進化為 SaaS 版，我們提供授權用的資產測繪，詳情請發送郵件 `contact@gh0xe9.top` 備註 **[测绘申请] XXX单位外部攻击面测绘**，下面為部分截圖

![](./assets/screen.jpg)

![](./assets/index.jpg)

![](./assets/assets.jpg)

## 功能特性

- [x] 想想各大安全廠商那些常見的漏洞掃描器 —— ~~基本差不多，只是沒有 PoC 庫 🫠~~，SaaS 版本已支持自動化 POC 攻擊
- [x] 全球資產測繪進度（圖一樂）：<img src="https://img.shields.io/badge/%E8%BF%9B%E5%BA%A6-0.86%25(32000000/3706585103)-brightgreen)"/> 自 2025 年 7 月 9 日起至 2026 年 11 月 27 日，迫於存儲原因，目前共測繪 **1 億** 資產，後續將針對單位進行資產測繪
- [x] ~~兄弟們，資產太多了，後端查詢已經崩了，正在重寫查詢邏輯~~，詳見 SaaS 版本

> 資產輪詢的用法 —— 先用命令行版本，比內置的那個好使

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d blog.iloli.moe,iloli.moe --brute -t 64 -g "iloli站点"
```

![](./assets/muzumi.png)

**⚠重要：下圖為倉庫離線版本部署教程**

## 安裝部署

1. 建議把數據庫服務跑在 Docker 裏，宿主機上出問題本人概不負責。只需要 Redis 和 MySQL。
2. 然後運行掃描器：`nextassets_scanner-v0.0.1-macos-arm64`
4. 接著配置 NextAssets 掃描器裏的 config.yaml。以前需要先拿機器碼到 NextAssets 授權中心認證，再把許可證粘貼進配置文件；現在已經不需要授權了 —— 配好 MySQL 就能直接開掃。
3. 下載 NextAssets 分析平臺：`nextassets_platform-v0.0.1-macos-arm64`
4. 然後配置 NextAssets 分析平臺裏的 `config.yaml`。

```yaml
server:
  host: 127.0.0.1
  port: 8080

mysql:
  host: 127.0.0.1
  port: 3306
  username: nextassets
  password: 123456
  database: nextassets

redis:
  host: 127.0.0.1
  port: 6379
  password: "123456"
```

5. 啟動掃描器開始掃描資產。建議下載 GeoLite2-City.mmdb 和 GeoLite2-ASN.mmdb 來獲取 ASN 與地理位置信息（尤其是掃全網的時候）。參數自己看吧，懶得寫了。

```
./nextassets_scanner-v0.0.1-macos-arm64 -t 64 -h 1.0.0.0/8,2.0.0.0/8 -p 198,2003
```

![image-20250713155509753](./assets/image-20250713155509753.png)

6. 在分析平臺上查看對應的掃描結果。（因為作者掃了全網，平臺緩存設成了 12 小時 🧐，建議前期用語法搜索查自己掃過的網段，例如 `ip="192.168.50.0/24"`。），分析平臺會自動初始化數據庫 —— 建議庫名就叫 nextassets。查詢結果同樣帶緩存，每 12 分鐘刷新一次，所以最好等掃描跑完再查。

```
./nextassets_platform-v0.0.1-macos-arm64
```

![image-20250713155517716](./assets/image-20250713155517716.png)

7. 最後，在分析平臺上看看你都掃到了什麼。玩得開心 :)

## 技術實現

目前系統主要分為三部分：探針（掃描器，初步完成）、分析平臺（態勢聚合，已完成）、評估平臺（基本實現，能夠對全部資產做安全分析，並集成 fscan 進行安全風險檢測）。

![image-20250709001409876](./assets/image-20250709001409876.png)

探針只需要負責掃描，而趨勢、hunter 這類組件要考慮的東西就多得多了。探針只管採集資產信息並推送給分析平臺，分析平臺再對探針數據做歸類、進一步分析，並把結果可視化。

掃描器獨立運行，可以分佈式部署到不同機器上，只要數據庫和平臺消息隊列的配置正確即可。

我自己的掃描配置：從 Amazon、Vultr 之類的廠商各弄了三台 VPS，節點分佈在日本、美國、新加坡，以及中國香港、中國台灣等地區。掃描任務從這些節點發起，數據最終彙總回一台服務器。

## 語法指南

首頁有一個搜索框，輸入對應語法即可檢索資產。

> 搜索

![image-20250713162049187](./assets/image-20250713162049187.png)

- 語法明細

```bash
ip	查詢資產IP	ip="116.62.191.10"
ip.port	端口 (context.ports)	支持 IN、=、!=
domain	域名	domain="iloli.moe"
hash	資產hash	hash="c4ca4238a0b923820dcc509a6f75849b"
country	國家	country="cn"
province	省份	province="福建"
create_time	創建時間	create_time>="1989-01-01"
update_time	更新時間	update_time>="1989-01-01"
```

## 數據展示

> 態勢大屏

![image-20250713164642611](./assets/image-20250713164642611.png)

> 數據展示

![image-20250714132631395](./assets/image-20250714132631395.png)

![image-20250714132617620](./assets/image-20250714132617620.png)

![image-20250714132525069](./assets/image-20250714132525069.png)

![image-20250714131828920](./assets/image-20250714131828920.png)

![image-20250713160959980](./assets/image-20250713160959980.png)

> 敏感信息識別

![image-20250713164757443](./assets/image-20250713164757443.png)

> 站點截圖

![image-20250713164829394](./assets/image-20250713164829394.png)

> 資產歸納整理

![image-20250713164940913](./assets/image-20250713164940913.png)

> 風險路徑識別

![image-20250713164838437](./assets/image-20250713164838437.png)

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
