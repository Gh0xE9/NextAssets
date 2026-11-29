# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.1-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> 차세대 전 인터넷 공격 표면 분석 플랫폼으로, 전 세계 분산 지역 측량, API 인터페이스 분석, 민감 정보 분석, 자동화 취약점 공격 등을 제공합니다.


---

- [简体中文](README.md)
- [繁體中文](README-zh-TW.md)
- [English](README-en-US.md)
- [조선어](README-ko-KP.md)

## 소개

NextAssets는 네트워크 보안 실무자와 인터넷 정보 분석가를 위한 자동화된 자산 탐지 및 관리 플랫폼입니다. 도메인, IP, 포트 등 핵심 정보를 아우르는 다차원 사이버 공간 측량과 자산 관리를 지원합니다.
플랫폼은 HTTP/HTTPS 스캔, 보안 스캔, 취약점 스캔, 구성 요소 및 지문 식별, 자동화 Fuzzing, JavaScript 보안 분석, SSL 인증서 분석 등의 기능을 제공하여 효율적인 사이버 공간 측량과 위협 연관 분석을 수행합니다.

수집된 스캔 결과는 자동으로 데이터 정제 및 중복 제거되며, SRC(보안 대응 센터) 프로젝트에 대한 자동 모니터링을 지원합니다.

> PS: 이 프로젝트가 익숙하게 보인다면 맞습니다! 유사점은 순전히 우연입니다.

이전에 Python으로 매우 형편없는 버전을 작성했습니다: https://github.com/Gh0xE9/NextAssets

버전은 SaaS 버전으로 진화했습니다. 승인된 자산 측량을 제공하며, 자세한 내용은 `contact@nextassets.example`으로 **[测绘申请] XXX单位外部攻击面测绘** 메모를 남겨 문의해 주세요. 아래는 일부 스크린샷입니다.

![](./docs/images/screen.jpg)

![](./docs/images/index.jpg)

![](./docs/images/assets.jpg)

## 기능

- [x] 주요 보안 업체들의 흔한 취약점 스캐너를 떠올려 보세요 —— ~~거의 비슷하지만 PoC 라이브러리가 없을 뿐 🫠~~, SaaS 버전은 이미 자동화 POC 공격을 지원합니다
- [x] 전 세계 자산 측량 진행 상황(재미용): <img src="https://img.shields.io/badge/%E8%BF%9B%E5%BA%A6-0.86%25(32000000/3706585103)-brightgreen)"/> 2025년 7월 9일부터 2026년 11월 27일까지, 저장 공간 제약으로 현재까지 총 **1억** 개 자산을 측량했으며, 향후 기관 단위 자산 측량을 진행할 예정입니다
- [x] ~~여러분, 자산이 너무 많아서 백엔드 조회가 이미 터졌고 조회 로직을 다시 작성 중입니다~~, 자세한 내용은 SaaS 버전을 참조하세요

> 자산 폴링 사용법 —— 내장 버전보다 명령줄 버전을 먼저 사용하는 것이 더 좋습니다

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d example.com,blog.example.com --brute -t 64 -g "演示站点"
```

![](./docs/images/muzumi.png)

**⚠ 중요: 아래는 저장소 오프라인 버전 배포 가이드입니다**

## 빠른 시작

Docker(Compose 플러그인 포함)만 있으면 됩니다. .env도, 설정 파일도 없습니다:

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
docker compose up -d
```

그런 다음 브라우저에서 `http://localhost:18080`을 열면 됩니다. 첫 시작 시 PostgreSQL에 자동으로 연결해 데이터베이스 마이그레이션을 완료하므로, 수동으로 데이터베이스를 만들거나 스키마를 가져올 필요가 없습니다.

> 플랫폼 스택은 5개의 인프라 서비스로 구성됩니다: PostgreSQL 16, Redis 7, NATS 2(JetStream, 클라우드 스캔 노드의 역접속을 위해 호스트 포트 `14222` 매핑), 그리고 플랫폼 백엔드(웹 UI는 호스트 포트 `18080`에 매핑).

**모든 비즈니스 설정은 데이터베이스의 `system_settings` 테이블에 저장되며, 웹 UI의「시스템 설정」페이지에서 수정합니다**:

- 텐센트 클라우드 AK/SK(`cloud.secret_id` / `cloud.secret_key`, 클라우드 자산 동기화 및 CVM 탄력적 노드에 사용)
- 공개 NATS 주소(`platform.public_nats_url`, 외부 스캔 노드의 역접속용)
- 스캐너 이미지, 기본 스캔 매개변수 등

## 스캔 노드 추가

1. 웹 UI의 노드 관리 페이지에서 노드를 생성하면, 플랫폼이 `NEXTASSETS_NODE_ID` / `NEXTASSETS_NODE_TOKEN`이 포함된 `docker run` 명령을 생성합니다.
2. 이 명령을 스캔 머신에 복사해 실행하면, 스캐너(`gh0xe9/nextassets-scanner` 이미지)가 NATS를 통해 플랫폼에 역접속해 작업 dispatch를 자동으로 받습니다.
3. 또는 로컬에서 내장 노드를 바로 실행할 수 있습니다: `docker compose --profile agent up -d`(노드 ID, 토큰, NATS 주소는 compose 환경 변수 `NEXTASSETS_NODE_ID`, `NEXTASSETS_NODE_TOKEN`, `NEXTASSETS_NATS_URL`로 주입됩니다. 자세한 내용은 `docker-compose.yml` 참조).

**GeoLite2 안내**: MaxMind EULA에 따라 GeoLite2-City.mmdb / GeoLite2-ASN.mmdb는 저장소에 함께 배포되지 않습니다. MaxMind에서 직접 다운로드해 `./nextassets_scanner/mmdb/` 디렉터리에 넣으세요(agent 컨테이너가 해당 디렉터리를 읽기 전용으로 `/app/mmdb`에 마운트합니다). ASN 및 지리 위치 식별에 사용됩니다.

![image-20250713155509753](./docs/images/image-20250713155509753.png)

## 로컬 개발

- 백엔드: Go 1.26, `go run .`(접근 가능한 PostgreSQL / Redis / NATS 필요).
- 프런트엔드: pnpm 12 + Node 22, `pnpm install && pnpm dev`; `pnpm build` 결과물은 패키징 시 Go 바이너리(`dict/`)에 내장됩니다.

## 아키텍처

시스템은 크게 두 부분으로 나뉩니다: **플랫폼**(상황 집계와 작업 dispatch를 담당하는, 프런트엔드가 내장된 Go 백엔드 단일 서비스)과 **스캐너**(분산형 프로브 에이전트).

![image-20250709001409876](./docs/images/image-20250709001409876.png)

- 플랫폼: 웹 UI, 자산 관리, 구문 검색, 시스템 설정. 모든 비즈니스 설정은 데이터베이스에 저장되며, NATS(JetStream)를 통해 스캔 노드에 작업을 dispatch하고 결과를 회수합니다.
- 스캐너: `nextassets_scanner agent` 모드로 시작해 NATS에 연결해 작업을 수신하며, 듀얼 엔진 설계 — `nextassets` 자체 엔진(포트 스캔 / HTTP 프로브 / 스크린샷 / GeoIP) + `fscan` 임베디드 SDK 엔진(약한 비밀번호 / POC / 서비스 식별).
- 노드 관리: 스캔 노드를 웹 UI에서 통합 관리하며, 텐센트 클라우드 CVM 탄력적 노드를 원클릭으로 생성 / 삭제할 수 있습니다.
- 작업 모델: 프로젝트 → 작업 계층 구조, 자산은 작업 간 자동 중복 제거되며 출처 작업 태그가 유지됩니다.

스캐너는 독립적으로 실행되며, 플랫폼의 NATS 주소에 접속할 수만 있으면 서로 다른 머신에 분산 배포할 수 있습니다.

제가 사용한 스캔 구성: Amazon, Vultr 같은 업체에서 각각 VPS 3대를 마련했고, 노드는 일본, 미국, 싱가포르, 그리고 중국 홍콩, 중국 타이완 등 지역에 분포합니다. 이 노드들에서 스캔 작업을 시작하고, 데이터는 최종적으로 한 대의 서버로 집계됩니다.

## 구문 가이드

홈페이지에 검색창이 있으며, 해당 구문을 입력하면 자산을 검색할 수 있습니다.

> 검색

![image-20250713162049187](./docs/images/image-20250713162049187.png)

- 구문 상세

```bash
ip	자산 IP 조회	ip="116.62.191.10"
ip.port	포트 (context.ports)	IN, =, != 지원
domain	도메인	domain="example.com"
hash	자산 hash	hash="c4ca4238a0b923820dcc509a6f75849b"
country	국가	country="cn"
province	성(省)	province="福建"
create_time	생성 시간	create_time>="1989-01-01"
update_time	갱신 시간	update_time>="1989-01-01"
```

## 데이터 표시

> 상황 대시보드

![image-20250713164642611](./docs/images/image-20250713164642611.png)

> 데이터 표시

![image-20250714132631395](./docs/images/image-20250714132631395.png)

![image-20250714132617620](./docs/images/image-20250714132617620.png)

![image-20250714132525069](./docs/images/image-20250714132525069.png)

![image-20250714131828920](./docs/images/image-20250714131828920.png)

![image-20250713160959980](./docs/images/image-20250713160959980.png)

> 민감 정보 식별

![image-20250713164757443](./docs/images/image-20250713164757443.png)

> 사이트 스크린샷

![image-20250713164829394](./docs/images/image-20250713164829394.png)

> 자산 정리 및 요약

![image-20250713164940913](./docs/images/image-20250713164940913.png)

> 위험 경로 식별

![image-20250713164838437](./docs/images/image-20250713164838437.png)

이미지는 더 이상 올리지 않겠습니다. 마스킹하기가 너무 귀찮네요.

## 논문 참고문헌

> 논문을 제공해 주신 여러 전문가분들께 감사드립니다. 읽어본 뒤 아무것도 이해하지 못했다는 걸 알았지만, 그래도 억지로 써냈기 때문에 버그가 많습니다

- CHEN Qing, LI Han, DU Yuejin, ZHANG Yirong, . Practice and thinking of cyberspace surveying and mapping technology[J]. Information and Communications Technology and Policy, 2021, 47(8): 30-38.
- 周杨,徐青,罗向阳,刘粉林,张龙,胡校飞.网络空间测绘的概念及其技术体系的研究[J].计算机科学,2018,45(5):1-7.
- 王宸东,郭渊博,甄帅辉,杨威超.网络资产探测技术研究[J].计算机科学,2018,45(12):24-31.
- 绿盟科技《网络空间地图测绘理论体系白皮书》https://www.shujiaowang.cn/uploads/20230702/db8df40f3c9a663ddd9ff1e203489940.pdf
- [ 全球网络空间测绘地图研究综述](https://jcs.iie.ac.cn/ch/reader/view_reference.aspx?pcid=5B3AB970F71A803DEACDC0559115BFCF0A068CD97DD29835&cid=8240383F08CE46C8B05036380D75B607&jid=09F0A586465924BAA255CE91FDD7C7DF&aid=E21E6737789C2A772C2343BD4521F616&yid=B6351343F4791CA3&vid=2B25C5E62F83A049&iid=94C357A881DFC066&sid=CA4FD0336C81A37A&eid=B31275AF3241DB2D)[J].微型机与应用

## 법률 && 면책 조항

본 도구 및 관련 코드를 다운로드, 설치, 사용, 수정하는 경우 본 도구를 신뢰한다는 뜻으로 간주됩니다. 본 도구 사용 중 귀하 자신 또는 타인에게 발생한 모든 형태의 손실과 피해에 대해 당사는 어떠한 책임도 지지 않습니다. 사용 과정에서 불법 행위가 있는 경우 그에 따른 결과는 귀하가 직접 부담하며, 당사는 어떠한 법적·연대 책임도 지지 않습니다. 특히 책임을 면제하거나 제한하는 조항을 포함하여 각 조항을 반드시 신중히 읽고 충분히 이해한 뒤 수용 여부를 선택해 주세요. 본 협의의 모든 조항을 읽고 수용하지 않았다면 본 도구를 다운로드, 설치, 사용할 권한이 없으며, 다운로드·설치·사용 등의 행위는 위 조항을 읽고 동의한 것으로 간주됩니다. 본 글은 논쟁 유발, 홍보성 게시, 반어적 표현이 아니며 순수한 개인적 소감으로, 적법하고 합헌적이며 어떤 파생적 의미도 없고 다른 어떤 단체나 개인도 대표하지 않으며, 은유, 암시, 반어, 시비 걸기, 화제 편승 등의 의도가 전혀 없습니다. 본인의 가정은 화목하고 건강하며, 어떠한 심리·정신 질환도 없고, 지능은 정상이며 9년 의무교육을 온전히 이수했습니다. 본인의 견해와 발언은 개인의 얕은 소견에 불과하며, 전문 학술 내용이 아닌 개인적 이해이고, 일부 내용은 추측에 불과해 실제 상황을 대변하지 않으며, 본인이 속한 집단, 부모와 친지, 소재 국가·성·시·지역과는 무관합니다. 다른 의견은 정중한 토론과 지적으로 환영합니다. 본 발언은 어떤 집단에 대한 차별도, 대립을 조장하려는 의미도 담고 있지 않습니다. 본인의 인식 범위는 얕고 전문 팀도 없으며 내용은 개인적 생각에 치우쳐 있으니, 오해나 모호함이 있으면 지적해 주세요. 의문이 있으면 개인 메시지로 질문해 주시면 가능한 한 하나하나 답변하겠으며, 답변이 없다면 단순히 놓친 것일 수 있습니다. 사용한 글꼴은 무료 오픈소스 글꼴로 악의적 저작권 침해는 없으며, 댓글에서 타인의 견해를 인용·변용했다면 출처를 밝히도록 하겠고, 권리 침해를 주장하실 경우 연관성을 입증해 주시면 신속히 처리하겠습니다. 본인의 표현력은 보통 수준이며, 문장이 다소 거칠더라도 특정 개인·단체·조직·집단을 악의적으로 폄하하려는 의도는 결코 아닙니다. 댓글란의 다른 누리꾼 의견은 본인의 생각이나 의사를 대변하지 않으며, 동의하지 않는 내용에 좋아요가 눌려 있다면 손이 미끄러진 것일 뿐 귀하 개인 또는 귀하가 속한 집단·단체·조직을 겨냥한 것이 결코 아닙니다. 본인은 생각이 자유분방해 종종 상식을 벗어나니, 모호함이 있으면 지적해 주세요. 본인은 지구인으로 지구의 문화와 문명을 사랑하며, 소재 지역의 법령을 엄격히 준수하고 반인류적 성향은 전혀 없으며, 삼체 문명에 지구 좌표를 보낸 적이 없고 어떤 외계인, 이차원 문명, 평행우주, 기타 우주, 평행우주에도 지구 정보를 누설한 적이 없음을 약속합니다. 본인의 성별은 남성이며, 남성·여성 및 기타 성소수자를 존중하고 남녀평등을 굳게 지지하며, '남녀' 두 글자의 순서에는 앞뒤 구분이 없습니다. 인권을 존중하고 인종차별도 지역 비하도 하지 않습니다. 본인의 어휘는 인터넷 구어체에 가깝고, 어떠한 악의도, 진지한 화제를 오락화하려는 의도도 전혀 없습니다. 본인은 인체와 자연환경에 유익하거나 무해한 동물, 식물, 미생물을 사랑할 것을 약속하며, 사람을 어떤 동물·식물·미생물에 빗대더라도 통속적 농담일 뿐 인격, 존엄, 인권을 짓밟으려는 의도도, 해당 동물·식물·미생물을 차별하려는 의도도 전혀 없습니다. 본인의 소양은 평균 수준이며 게시한 발언은 어떠한 전문성도 갖추지 않았으니 참고용으로만 보시기 바랍니다. 본인은 자신이 게시한 내용에 대해 모든 책임을 집니다. 마음에 들지 않으면 차단하셔도 됩니다.
.
