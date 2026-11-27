# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.1-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> A next-generation full-network attack surface analysis platform, providing globally distributed regional mapping, API interface analysis, sensitive information analysis, and automated vulnerability exploitation.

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

## Introduction

NextAssets is an automated asset discovery and management platform for cybersecurity practitioners and internet intelligence analysts. It supports multi-dimensional cyberspace mapping and asset management, covering core information such as domains, IPs, and ports.
The platform provides HTTP/HTTPS scanning, security scanning, vulnerability scanning, component and fingerprint identification, automated Fuzzing, JavaScript security analysis, and SSL certificate analysis, enabling efficient cyberspace mapping and threat correlation analysis.

Collected scan results are automatically cleaned and deduplicated, and the system supports automated monitoring of SRC (Security Response Center) programs.

> PS: If this project looks familiar, you are right — any resemblance is purely coincidental.

An earlier version was written in Python, and it was pretty rough: http://github.com/icecliffs/Cliffscan

The project has since evolved into a SaaS edition. We provide authorized asset mapping; for details, email `contact@gh0xe9.top` with the note **[测绘申请] XXX单位外部攻击面测绘**. Some screenshots are shown below.

![](./assets/screen.jpg)

![](./assets/index.jpg)

![](./assets/assets.jpg)

## Features

- [x] Think of the common vulnerability scanners from the major security vendors — ~~more or less the same, just without a PoC library 🫠~~; the SaaS edition now supports automated POC attacks
- [x] Global asset mapping progress (just for fun): <img src="https://img.shields.io/badge/%E8%BF%9B%E5%BA%A6-0.86%25(32000000/3706585103)-brightgreen)"/> From July 9, 2025 to November 27, 2026, constrained by storage, a total of **100 million** assets have been mapped so far; future work will focus on per-organization asset mapping
- [x] ~~Guys, there are too many assets, the backend query has collapsed, and the query logic is being rewritten~~ — see the SaaS edition

> Asset polling usage — use the command-line version first, it works better than the built-in one

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d blog.iloli.moe,iloli.moe --brute -t 64 -g "iloli站点"
```

![](./assets/muzumi.png)

**⚠ Important: the following is the deployment guide for the offline / self-hosted version of this repository**

## Installation

1. It is recommended to run the database services in Docker; I take no responsibility if something goes wrong on the host. Only Redis and MySQL are needed.
2. Then run the scanner: `nextassets_scanner-v0.0.1-macos-arm64`
4. Next, configure `config.yaml` in the NextAssets scanner. Previously you had to take the machine code to the NextAssets authorization center for authentication and paste the license into the config file; that is no longer required — once MySQL is configured, you can start scanning right away.
3. Download the NextAssets analysis platform: `nextassets_platform-v0.0.1-macos-arm64`
4. Then configure `config.yaml` in the NextAssets analysis platform.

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

5. Start the scanner to scan assets. It is recommended to download GeoLite2-City.mmdb and GeoLite2-ASN.mmdb for ASN and geolocation data (especially when scanning the whole network). As for the parameters, check them yourself — too lazy to write them out.

```
./nextassets_scanner-v0.0.1-macos-arm64 -t 64 -h 1.0.0.0/8,2.0.0.0/8 -p 198,2003
```

![image-20250713155509753](./assets/image-20250713155509753.png)

6. View the corresponding scan results on the analysis platform. (Because the author scanned the whole network, the platform cache is set to 12 hours 🧐; it is recommended to use syntax search for the network segments you scanned early on, e.g. `ip="192.168.50.0/24"`.) The analysis platform initializes the database automatically — naming it `nextassets` is recommended. Query results are cached as well and refresh every 12 minutes, so it is best to wait until the scan finishes before querying.

```
./nextassets_platform-v0.0.1-macos-arm64
```

![image-20250713155517716](./assets/image-20250713155517716.png)

7. Finally, take a look at what you have scanned on the analysis platform. Have fun :)

## Technical Implementation

The system currently consists of three parts: the probe (scanner, initially complete), the analysis platform (situation aggregation, complete), and the assessment platform (basically implemented; capable of security analysis across all assets and integrating fscan for security risk detection).

![image-20250709001409876](./assets/image-20250709001409876.png)

The probe only needs to handle scanning, while components such as trend and hunter have far more to consider. The probe simply collects asset information and pushes it to the analysis platform, which classifies and further analyzes the probe data and visualizes the results.

The scanner runs independently and can be deployed in a distributed fashion across different machines, as long as the database and platform message queue are configured correctly.

My own scanning setup: three VPS each from providers such as Amazon and Vultr, with nodes in Japan, the United States, Singapore, as well as Hong Kong, China and Taiwan, China. Scan tasks are launched from these nodes and the data is aggregated back to a single server.

## Syntax Guide

There is a search box on the homepage; enter the corresponding syntax to search for assets.

> Search

![image-20250713162049187](./assets/image-20250713162049187.png)

- Syntax details

```bash
ip	Query asset IP	ip="116.62.191.10"
ip.port	Port (context.ports)	Supports IN, =, !=
domain	Domain name	domain="iloli.moe"
hash	Asset hash	hash="c4ca4238a0b923820dcc509a6f75849b"
country	Country	country="cn"
province	Province	province="福建"
create_time	Creation time	create_time>="1989-01-01"
update_time	Update time	update_time>="1989-01-01"
```

## Data Display

> Situation dashboard

![image-20250713164642611](./assets/image-20250713164642611.png)

> Data display

![image-20250714132631395](./assets/image-20250714132631395.png)

![image-20250714132617620](./assets/image-20250714132617620.png)

![image-20250714132525069](./assets/image-20250714132525069.png)

![image-20250714131828920](./assets/image-20250714131828920.png)

![image-20250713160959980](./assets/image-20250713160959980.png)

> Sensitive information identification

![image-20250713164757443](./assets/image-20250713164757443.png)

> Site screenshots

![image-20250713164829394](./assets/image-20250713164829394.png)

> Asset summary and organization

![image-20250713164940913](./assets/image-20250713164940913.png)

> Risk path identification

![image-20250713164838437](./assets/image-20250713164838437.png)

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
