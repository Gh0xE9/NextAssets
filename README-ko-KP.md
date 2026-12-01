# NextAssets

![Version](https://img.shields.io/badge/version-v0.0.3-2f6f9f?style=flat-square) ![Deployment](https://img.shields.io/badge/deployment-SaaS%20%7C%20On--Premise-2f6f9f?style=flat-square) ![Usage](https://img.shields.io/badge/usage-Authorized%20Testing%20Only-critical?style=flat-square) [![Stars](https://img.shields.io/github/stars/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/stargazers) [![Issues](https://img.shields.io/github/issues/Gh0xE9/NextAssets?style=flat-square&logo=github)](https://github.com/Gh0xE9/NextAssets/issues)

> 차세대 전 인터넷 공격 표면 분석 플랫폼으로, 전 세계 분산 지역 측량, API 인터페이스 분석, 민감 정보 분석, 자동화 취약점 공격 등을 제공합니다.


---

- [简体中文](README-zh-CN.md)
- [繁體中文](README-zh-TW.md)
- [English](README.md)
- [조선어](README-ko-KP.md)

> Operator documentation added on 1 December 2026 (first-run `.env` generation, passive mapping, scan strategies, asset changes, exposure monitoring, notifications and multi-user access) is maintained in the [Simplified Chinese README](README-zh-CN.md) and the [English README](README.md). The Lite deploy steps in this file remain valid. On a fresh host, run `./scripts/up.sh -d` or `make env`: secrets and NATS keys are generated only when `.env` is missing, and an existing file is never overwritten. Plain `docker compose up` still requires a prepared `.env`.


## 소개

NextAssets는 네트워크 보안 실무자와 인터넷 정보 분석가를 위한 자동화된 자산 탐지 및 관리 플랫폼입니다. 도메인, IP, 포트 등 핵심 정보를 아우르는 다차원 사이버 공간 측량과 자산 관리를 지원합니다.
플랫폼은 HTTP/HTTPS 스캔, 보안 스캔, 취약점 스캔, 구성 요소 및 지문 식별, 자동화 Fuzzing, JavaScript 보안 분석, SSL 인증서 분석 등의 기능을 제공하여 효율적인 사이버 공간 측량과 위협 연관 분석을 수행합니다.

수집된 스캔 결과는 자동으로 데이터 정제 및 중복 제거되며, SRC(보안 대응 센터) 프로젝트에 대한 자동 모니터링을 지원합니다.

> PS: 이 프로젝트가 익숙하게 보인다면 맞습니다! 유사점은 순전히 우연입니다.

이전에 Python으로 매우 형편없는 버전을 작성했습니다: https://github.com/Gh0xE9/NextAssets

버전은 SaaS 버전으로 진화했습니다. 승인된 자산 측량을 제공하며, 자세한 내용은 `contact@nextassets.example`으로 **[测绘申请] XXX单位外部攻击面测绘** 메모를 남겨 문의해 주세요. 아래는 일부 스크린샷입니다.

![](./docs/screen.jpg)

![](./docs/index.jpg)

![](./docs/assets.jpg)

## 화면 스크린샷

아래 스크린샷은 이 저장소의 현재 버전을 로컬 데모 환경에서 실행해 찍은 것입니다. 스캔 대상은 모두 같은 머신에서 띄운 서비스이고, AWS 데이터는 실제 클라우드 계정이 아니라 로컬 moto 모의 엔드포인트에서 가져왔습니다. UI는 현재 영어와 중국어 간체를 제공하므로 이 문서에는 영어 UI 스크린샷을 사용합니다. 언어는 기본적으로 브라우저 설정을 따르며 오른쪽 위에서 바꿀 수 있습니다.

| | |
| --- | --- |
| ![로그인 페이지](./docs/images/en/ui/01-login.png) | ![대시보드](./docs/images/en/ui/02-dashboard.png) |
| 로그인 페이지 | 대시보드 |
| ![자산 센터](./docs/images/en/ui/03-assets.png) | ![자산 상세](./docs/images/en/ui/04-asset-detail.png) |
| 자산 센터 | 자산 상세 |
| ![작업 상세와 취약점](./docs/images/en/ui/05-task-detail.png) | ![정기 재스캔과 변경 기록](./docs/images/en/ui/06-project-monitor.png) |
| 작업 상세와 취약점 | 정기 재스캔과 변경 기록 |
| ![스캔 노드](./docs/images/en/ui/07-nodes.png) | ![알림 설정(알림 언어 포함)](./docs/images/en/ui/08-notify-settings.png) |
| 스캔 노드 | 알림 설정(알림 언어 포함) |
| ![AWS 자산 동기화](./docs/images/en/ui/09-aws-settings.png) | ![동기화된 AWS 자산](./docs/images/en/ui/10-aws-assets.png) |
| AWS 자산 동기화 | 동기화된 AWS 자산 |
| ![UI 언어 전환](./docs/images/en/ui/11-language-switch.png) |  |
| UI 언어 전환 |  |

### AI-assisted dispatch and detection rules (December 2026)

Describe a job in one sentence; the assistant creates the project, dispatches the dual-engine scan and reports back the task number.

![AI assistant dispatching a scan](./docs/images/capabilities/zh-ai-dispatch.png)

When the scan finishes, ask for the outcome and the assistant summarizes every host and finding, including the captured weak-credential evidence.

![AI assistant summarizing findings](./docs/images/capabilities/zh-ai-summary.png)

The new Detection rules page keeps the user fingerprint library and the Nuclei template library; whatever is enabled ships with every scan task.

![Fingerprint library](./docs/images/capabilities/zh-rules-fingerprint.png)

![Nuclei template library](./docs/images/capabilities/zh-rules-nuclei.png)

The task wizard gains a Nuclei engine checkbox and a subdomain brute-force switch.

![Task wizard with Nuclei and subdomain options](./docs/images/capabilities/zh-task-wizard.png)



모든 탐지 결과는 취약점 센터에 기록되어 자산과 자동으로 연동됩니다.

![취약점 센터](./docs/images/capabilities/zh-vuln-center.png)

타사 스캔 결과는 가져오기 대화상자를 통해 자산 센터에 입력됩니다.

![스캔 결과 가져오기](./docs/images/capabilities/zh-import.png)

ICP 등록과 지분 구조는 별도의 엔터프라이즈 인텔리전스 페이지에서 제공됩니다.

![엔터프라이즈 인텔리전스](./docs/images/capabilities/zh-intel.png)

작업 상세에서 실시간 스캔 로그를 한 줄씩 확인할 수 있습니다.

![실시간 스캔 로그](./docs/images/capabilities/zh-task-logs.png)


## 기능

### 스캔 엔진

- **듀얼 엔진 분산 스캐닝**: 자체 개발 NextAssets 매핑 엔진(포트 스캔 / 서비스 식별 / 웹 프로브 / 웹사이트 스크린샷 / GeoIP-ASN 귀속) + 내장 fscan 엔진(POC 스캔 / 취약한 자격 증명 브루트포싱 / 핑거프린팅 / API 라우트 추출 / 민감 정보 추출 및 크롤링), 작업별로 자유롭게 선택
- **대상 슬라이싱**: 대형 CIDR(/24+)과 다중 대상 목록은 자동으로 확장되어 모든 온라인 노드에 라운드로빈 분배 — 멀티 엔진, 멀티 태스크 병렬 스캐닝
- **무제한 작업 시간**: 작업은 기본적으로 시간 제한 없이 완료 또는 수동 취소 시까지 실행되며, 실시간 진행률과 이벤트별 로그(열린 포트 / 서비스 / 취약한 자격 증명 / POC 히트)가 실시간으로 스트리밍됩니다

### 분산 아키텍처

- **멀티클라우드 탄력적 노드**: Tencent Cloud / Alibaba Cloud / AWS 등의 클라우드에서 글로벌 탄력적 컴퓨트 노드를 프로비저닝, cloud-init이 스캐너를 자동 설치하고 노드는 부팅 시 자동 등록
- **메시지 기반**: NATS JetStream 영구 작업 대기열, 노드 등록 / 하트비트 / 토큰 인증, 자동 재연결 및 중단 시 작업 재전달
- **조절 가능한 동시성**: 노드별 동시 작업 수 구성 가능 — 여러 작업과 엔진이 서로 차단 없이 실행

### 데이터 및 시각화

- **자산 관리**: 프로젝트 → 작업 → 자산 파이프라인; 자산은 작업 간 자동 중복 제거(해시 집계)되며 소스 작업 태그와 전체 CRUD 제공
- **취약점 센터**: 모든 자산의 확인된 탐지 결과(예: SSH 약한 자격 증명 및 내장 POC 이름)를 한 페이지에 모으며, 필터·내보내기·자산 이동을 지원합니다. 약한 자격 증명과 무단 액세스는 지문 또는 식별 가능한 응답이 있을 때만 저장되고, 단순 HTTP 200은 기본 비밀번호로 기록하지 않으며 중복은 병합됩니다
- **노드 사용/중지**: 분산 노드는 삭제하지 않고 중지할 수 있습니다. 중지된 노드에는 새 작업이 할당되지 않고, 진행 중인 작업은 끝까지 실행되며, 대기 중인 작업은 대기열로 돌아갑니다
- **DSL 검색**: `ip` / `domain` / `port` / `hash` / `country` 등의 정확한 및 조합 쿼리
- **시각화**: 사이트 관계 그래프(작업-자산 포스 다이렉트 그래프), 일일 발견 추세, 자산 분포 통계
- **전체 로그**: 스캔 프로세스 로그가 데이터베이스에 라인별로 저장되어 작업 세부 정보에서 완전히 검토 가능

### 배포 및 운영

- **즉시 사용 가능**: `docker compose up -d`로 PostgreSQL / Redis / NATS / 플랫폼을 부팅하고 자동 DB 마이그레이션 및 구성 파일 없음
- **시각적 구성**: Tencent Cloud 자격 증명, 공용 NATS 주소, 스캐너 이미지, 기본 스캔 매개변수 — 모두 데이터베이스에 저장되고 웹 UI에서 편집 가능
- **스크린샷 증거**: 웹 자산이 자동으로 스크린샷되어 아카이브됨
- **영어 / 중국어 UI**: 프런트엔드 전체를 영어와 중국어 간체로 제공하며, 기본값은 브라우저 언어이고 헤더나 로그인 페이지에서 바꿀 수 있음. 백엔드, 스캐너, 시작 로그는 영어로 통일. 보고서 내보내기는 UI 언어를 따르고, 알림 언어는 시스템 설정 → 알림에서 선택
- **AWS 자산 소스**: 공식 AWS SDK for Go v2로 EC2 인스턴스와 탄력적 IP를 읽기 전용으로 자산 센터에 동기화, 자격 증명은 암호화 저장(아래 "AWS 자산 소스" 참고)
- **공식 MCP 인터페이스**: AI 클라이언트가 제어판과 같은 RBAC로 플랫폼을 조작할 수 있습니다. 자세한 연결 방법은 [English README](README.md) 또는 [중국어 README](README-zh-CN.md)의 MCP 절을 참고하세요. `/mcp` 엔드포인트는 UI와 같은 포트에서 제공되며, 설정에서 한 번만 표시되는 개인 토큰으로 인증합니다. 도구 결과에는 비밀 값이 포함되지 않습니다.

> 자산 폴링 사용법 —— 내장 버전보다 명령줄 버전을 먼저 사용하는 것이 더 좋습니다

```bash
# /etc/crontab
0 3 * * 1 /tools/scanner -d example.com,blog.example.com --brute -t 64 -g "演示站点"
```


### 탐지 규칙

- **사용자 지문 라이브러리**(`/rules`):웹 지문 규칙(헤더 / 본문 / 제목 / favicon 해시를 AND로 조합, 버전 추출 정규식 지원)을 정의하면 모든 스캔 작업에 함께 전달되어 내장 규칙과 병행 적용됩니다. YAML / JSON 일괄 가져오기와 오프라인 규칙 테스트를 지원합니다
- **Nuclei 엔진**:Nuclei YAML 템플릿 라이브러리를 관리하고(다중 문서 가져오기, 내용 기준 중복 제거, 템플릿별 활성화 / 비활성화), Nuclei 엔진을 선택한 작업은 활성화된 템플릿을 노드로 패키징해 실행하며 탐지 결과는 자산과 연동되어 취약점 센터에 기록됩니다. 노드 이미지에는 nuclei 바이너리가 포함되어 있습니다
- **서브도메인 브루트포스**:작업 마법사 스위치로 제공되며 약 10만 개 내장 사전, 취소, 와일드카드 DNS 필터, 사용자 정의 사전과 개수 상한을 지원합니다. 발견된 서브도메인은 같은 작업의 스캔 대상으로 편입됩니다
- **결과 가져오기**:자산 센터에서 타사 스캔 결과(일반 텍스트 / fscan 출력 / Nuclei JSONL / Nmap XML 자동 인식)를 가져와 프로젝트에 귀속하고, 파싱된 대상에 대한 원클릭 재스캔을 지원합니다

## Lite 버전 배포

현재 버전(플랫폼 + 분산 스캔 노드, 모든 이미지를 로컬에서 빌드)을 처음부터 배포하는 전체 절차입니다. 모든 스크린샷은 Debian 13 + Docker 26.1 + Compose 2.26 환경에서 실제로 배포하면서 같은 데스크톱의 터미널과 브라우저로 찍은 것입니다. 스크린샷 속 비밀번호, 토큰, 계정 시드는 가려져 있습니다.

### 0. 사전 준비

- Docker 와 Compose v2 플러그인(`docker compose version` 이 버전을 출력), `git`, `openssl` 이 설치된 Linux 호스트.
- 사용 포트: 웹 `18080`(모든 API 는 로그인 필요), NATS `14222`(기본값은 `127.0.0.1` 에만 바인딩, 원격 노드를 연결할 때만 외부에 개방).
- 이미지 빌드 시 npm 과 Go 모듈 프록시에 접근해야 합니다. 미러를 쓰려면 `.env` 에서 `NPM_REGISTRY` / `GOPROXY` 를 설정하세요(`.env.example` 끝부분 참고).

![사전 준비](./docs/images/en/lite-deploy/01-prerequisites.png)

### 1. 코드 받기

```bash
git clone https://github.com/Gh0xE9/NextAssets.git
cd NextAssets
```

![코드 받기](./docs/images/en/lite-deploy/02-clone.png)

> 스크린샷은 내부 미러에서 클론했으며, 동기화 후 GitHub 저장소와 내용이 같습니다.

### 2. `.env` 설정

```bash
cp .env.example .env
# 인프라 비밀번호 4개를 긴 무작위 문자열로 교체
for k in POSTGRES_PASSWORD REDIS_PASSWORD NATS_TOKEN NATS_SYS_PASSWORD; do
  sed -i "s/^$k=.*/$k=$(openssl rand -hex 24)/" .env
done
# 노드별 NATS 인증(auth callout)용 계정 키: 첫 줄은 시드(SA...), 둘째 줄은 공개 키(A...)
docker run --rm natsio/nats-box nk -gen account -pubout > /tmp/nk.txt
sed -i "s/^NATS_CALLOUT_SEED=.*/NATS_CALLOUT_SEED=$(sed -n 1p /tmp/nk.txt)/; s/^NATS_CALLOUT_ISSUER=.*/NATS_CALLOUT_ISSUER=$(sed -n 2p /tmp/nk.txt)/" .env
rm -f /tmp/nk.txt
# 클라우드 자격 증명, AI 키, 알림 Webhook 을 암호화하는 마스터 키(반드시 백업, 분실 시 저장된 비밀을 복호화할 수 없음)
sed -i "s/^SECRET_KEY=.*/SECRET_KEY=$(openssl rand -hex 32)/" .env
```

![.env 설정](./docs/images/en/lite-deploy/03-env.png)

| 변수 | 설명 |
| --- | --- |
| `POSTGRES_PASSWORD` / `REDIS_PASSWORD` | 데이터베이스와 Redis 비밀번호, 필수 |
| `NATS_TOKEN` | 플랫폼 자체가 NATS 에 접속할 때 쓰는 비밀번호(NATS 사용자 `platform`), 필수 |
| `NATS_SYS_PASSWORD` | NATS 시스템 계정 비밀번호. 노드 삭제나 토큰 재설정 시 해당 노드의 연결을 끊는 데 사용, 필수 |
| `NATS_CALLOUT_SEED` / `NATS_CALLOUT_ISSUER` | 노드별 자격 증명 서명 키, 필수. Go 가 있으면 `cd backend && go run . gen-nats-key` 로도 생성 가능 |
| `ADMIN_USER` / `ADMIN_PASSWORD` | 관리자 계정. `ADMIN_PASSWORD` 를 비워 두면 최초 시작 시 무작위로 생성되며 첫 로그인 후 반드시 변경해야 함 |
| `SECRET_KEY` | 민감한 설정의 암호화 마스터 키, 설정 권장 |
| `WEB_BIND` / `WEB_PORT` | 웹 리스너, 기본값 `0.0.0.0:18080`. 로컬 전용이면 `127.0.0.1` |
| `NATS_BIND` / `NATS_PORT` | NATS 리스너, 기본값 `127.0.0.1:14222` |
| `SCANNER_NODE_ID` / `SCANNER_NODE_TOKEN` | 로컬 스캔 노드 자격 증명, 6단계에서 입력 |

### 3. 이미지 빌드

모든 이미지는 소스에서 로컬로 빌드합니다(`nextassets-platform` 은 프런트엔드와 백엔드, `nextassets-scanner` 는 스캔 노드). Docker Hub 의 사전 빌드 이미지는 필요 없습니다.

```bash
docker compose --profile agent build
docker images | grep nextassets
```

![이미지 빌드](./docs/images/en/lite-deploy/04-build-images.png)

### 4. 시작

```bash
docker compose up -d
docker compose ps
```

플랫폼은 PostgreSQL 16, Redis 7, NATS 2(JetStream + 노드별 인증), 플랫폼 백엔드의 4개 서비스로 구성됩니다. 최초 시작 시 테이블과 마이그레이션이 자동으로 생성됩니다.

![시작](./docs/images/en/lite-deploy/05-compose-up.png)

### 5. 첫 로그인과 비밀번호 변경

`ADMIN_PASSWORD` 를 비워 두면 초기 비밀번호는 백엔드 최초 시작 로그에만 출력됩니다.

```bash
docker compose logs backend | grep -A2 "admin account initialized"
```

![초기 비밀번호 로그](./docs/images/en/lite-deploy/06-admin-password-log.png)

브라우저에서 `http://<서버 IP>:18080` 을 열고 `admin` 과 초기 비밀번호로 로그인합니다.

![로그인](./docs/images/en/lite-deploy/07-login.png)

초기 비밀번호로 로그인하면 "Change admin password"(관리자 비밀번호 변경) 창이 강제로 표시되며, 변경해야 계속 사용할 수 있습니다.

![비밀번호 강제 변경](./docs/images/en/lite-deploy/08-force-change-password.png)

![대시보드](./docs/images/en/lite-deploy/09-dashboard.png)

### 6. 스캔 노드 추가 및 연결

1. "Nodes"(노드) 페이지에서 "Add node"를 누르고 이름을 입력한 뒤 "Create and generate connect command"를 누릅니다.

   ![노드 추가](./docs/images/en/lite-deploy/10-node-create.png)

2. 창에 노드 ID, 노드 토큰, 시작 명령이 표시됩니다. **토큰은 이번 한 번만 표시**되며 플랫폼은 해시만 저장합니다. 분실하면 노드 작업에서 토큰을 재설정할 수 있습니다. 각 노드는 자체 NATS 자격 증명(사용자 `node-<ID>`, 비밀번호 = 노드 토큰)을 사용하며 자신의 작업, 결과, 하트비트, 취소 주제에만 접근할 수 있습니다. 노드를 삭제하거나 토큰을 재설정하면 즉시 연결이 끊깁니다.

   ![연결 정보](./docs/images/en/lite-deploy/11-node-connect-info.png)

3. **로컬 노드**(플랫폼과 같은 머신, compose 내부 네트워크 사용): 노드 ID 와 토큰을 `.env` 에 넣고 `scanner` 서비스를 시작합니다.

   ```bash
   # .env
   SCANNER_NODE_ID=<창에 표시된 노드 ID>
   SCANNER_NODE_TOKEN=<창에 표시된 토큰>

   docker compose --profile agent up -d scanner
   docker compose logs scanner | tail
   ```

   로그에 NATS 연결과 `scan.tasks.<ID>` 구독이 나타나면 연결된 것입니다.

   ![로컬 노드 시작](./docs/images/en/lite-deploy/12-scanner-up.png)

   "Nodes" 페이지로 돌아가면 노드가 "Online" 상태입니다.

   ![노드 온라인](./docs/images/en/lite-deploy/13-node-online.png)

4. **원격 노드**(다른 머신): "System Settings → Scanner nodes"에서 노드 연결 주소(예: `nats://<플랫폼 공인 IP>:14222`)를 입력하고, `.env` 의 `NATS_BIND` 를 `0.0.0.0` 으로 바꾼 뒤 `docker compose up -d nats` 를 실행하고, 방화벽에서 스캔 노드 IP 만 허용합니다. 그런 다음 스캔 머신에서 창에 표시된 "Docker" 또는 "바이너리" 시작 명령을 실행합니다.

**GeoLite2 안내**: MaxMind EULA 때문에 GeoLite2-City.mmdb / GeoLite2-ASN.mmdb 는 저장소에 포함되지 않습니다. ASN 과 위치 정보가 필요하면 직접 내려받아 `./scanner/mmdb/` 에 두세요(scanner 컨테이너의 `/app/mmdb` 에 읽기 전용으로 마운트). 없어도 스캔은 정상 동작합니다.

### 7. 첫 프로젝트와 스캔

> 소유하고 있거나 허가받은 대상만 스캔하세요. 아래 데모 대상은 compose 내부 네트워크에 임시로 띄운 nginx 컨테이너입니다.

```bash
docker run -d --name demo-web --network nextassets_default nginx:alpine
docker inspect -f '{{range .NetworkSettings.Networks}}{{.IPAddress}}{{end}}' demo-web
```

![데모 대상](./docs/images/en/lite-deploy/14-demo-target.png)

1. "Projects"(프로젝트) → "New project":

   ![새 프로젝트](./docs/images/en/lite-deploy/15-project-create.png)

2. 프로젝트에 들어가 "Create task"를 누릅니다. 1단계에서 대상을 붙여 넣습니다(IP, 대역, 도메인, URL 을 섞어도 자동 인식).

   ![대상 입력](./docs/images/en/lite-deploy/16-task-targets.png)

3. 2단계에서 엔진과 매개변수(포트 프리셋, 동시성, 타임아웃)를 고릅니다. NextAssets 엔진은 웹 스크린샷, 디렉터리 탐색(내장 소형 사전, 속도 제한), 동일 출처 크롤러도 켤 수 있습니다.

   ![스캔 매개변수](./docs/images/en/lite-deploy/17-task-params.png)

4. 3단계에서 요약을 확인하고 "Dispatch"를 누릅니다.

   ![배포 확인](./docs/images/en/lite-deploy/18-task-confirm.png)

5. 작업이 끝나면 프로젝트, 작업 상세, 자산 상세 페이지에서 결과를 볼 수 있습니다. 작업은 일시 정지, 체크포인트 재개, 실패 시 자동 재시도를 지원하며, 프로젝트 페이지에서 Excel / PDF 보고서를 내보낼 수 있고, "모니터링 및 변경" 탭에서 정기 재스캔과 DingTalk / Feishu / WeCom / Webhook 알림을 켤 수 있습니다.

   ![프로젝트 작업](./docs/images/en/lite-deploy/19-project-tasks.png)

   ![작업 상세](./docs/images/en/lite-deploy/20-task-detail.png)

   ![자산 상세](./docs/images/en/lite-deploy/21-asset-detail.png)

### 8. 문제 해결

```bash
docker compose --profile agent ps -a                      # 서비스 상태
docker compose exec -T backend wget -qO- http://nats:8222/healthz
docker compose logs --tail 50 backend                     # 플랫폼 로그
docker compose logs --tail 50 scanner                     # 노드 로그
```

![문제 해결](./docs/images/en/lite-deploy/22-troubleshooting.png)

- **`docker compose` 가 `.env` 에 변수를 설정하라고 함**: 해당 변수가 비어 있습니다. 2단계로 돌아가 채우세요.
- **`backend` 가 계속 재시작되고 로그에 `Redis connection failed: … i/o timeout`(또는 NATS 타임아웃)**: 컨테이너끼리 통신이 안 되는 경우로, 보통 호스트 방화벽이 Docker 브리지 포워딩을 막고 있습니다. `iptables -S FORWARD`(및 `iptables-legacy -S FORWARD`)에서 기본 정책이 DROP 인지 확인하고 Docker 브리지(`br-*`) 포워딩을 허용한 뒤 재시작하세요.
- **빌드가 `pnpm install` 단계에서 `ERR_PNPM_LOCKFILE_CONFIG_MISMATCH` 로 실패**: 코드가 오래된 것입니다. `git pull` 후 다시 빌드하세요.
- **노드가 계속 "Not connected"(미연결)**: `docker compose logs scanner` 를 확인하세요. `Authorization Violation` 은 ID 나 토큰이 틀렸다는 뜻입니다(토큰은 한 번만 표시되므로 노드 작업에서 재설정한 뒤 `.env` 를 고치고 `docker compose --profile agent up -d scanner`). 원격 노드는 연결 주소, `NATS_BIND`, 방화벽도 확인하세요.
- **초기 비밀번호를 잃어버림**: 최초 초기화 로그에 한 번만 나옵니다. 아직 데이터가 없다면 `docker compose down -v` 로 볼륨을 지우고 `up -d` 로 다시 초기화할 수 있습니다(모든 데이터 삭제).
- **PDF 보고서 생성 실패**: 플랫폼 이미지에는 CJK 글꼴이 포함되어 있습니다. 직접 빌드한 바이너리로 실행할 때는 `wqy-zenhei` 같은 TrueType CJK 글꼴을 설치하거나 `NEXTASSETS_PDF_FONT` 를 `.ttf` / `.ttc` 파일로 지정하세요.
- **업그레이드**: `git pull && docker compose --profile agent build && docker compose --profile agent up -d`.

**업무 설정은 데이터베이스 `system_settings` 테이블에 저장되며 "시스템 설정" 페이지에서 수정합니다**: 기본 스캔 매개변수, 실패 재시도와 중단 작업 재개, 알림 채널, 스캐너 이미지와 노드 연결 주소(`platform.public_nats_url`), Tencent Cloud 자격 증명, AWS 자격 증명, AI 어시스턴트 엔드포인트, 알림 언어. 비밀 값은 쓰기 전용이며 `SECRET_KEY` 를 설정하면 암호화되어 저장됩니다.

### AWS 자산 소스(EC2 / 탄력적 IP)

플랫폼은 AWS 계정의 EC2 인스턴스와 탄력적 IP를 자산으로 가져올 수 있습니다. 공식 AWS SDK for Go v2를 사용하며 읽기 전용 API `ec2:DescribeInstances`, `ec2:DescribeAddresses`, `ec2:DescribeRegions` 만 호출합니다.

1. 전용 IAM 사용자를 만들고 아래 최소 권한 정책만 부여합니다(이 Describe 작업들은 리소스 수준 권한을 지원하지 않으므로 `Resource` 는 `*` 이어야 합니다):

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

2. 시스템 설정 → AWS 에서 Access Key ID, Secret Access Key, 동기화할 리전(쉼표로 구분, 예: `us-east-1,ap-northeast-1`)을 입력합니다. 두 키는 쓰기 전용이며 `SECRET_KEY` 를 설정하면 AES-GCM 으로 암호화되어 저장됩니다. 여기에 저장한 키만 사용하고 플랫폼 호스트의 환경 변수나 `~/.aws` 는 읽지 않습니다.
3. Test connection 을 누르고, 필요하면 프로젝트를 고른 뒤 Sync now 를 누릅니다. 실행 중인 인스턴스와 연결된 탄력적 IP는 온라인, 중지된 인스턴스와 연결되지 않은 탄력적 IP는 오프라인으로 기록됩니다. 스캔 결과와 같은 IP는 하나의 자산으로 합쳐지고 `aws`, `ec2`/`eip`, 리전 태그가 붙습니다.

![AWS 자산 동기화](./docs/images/en/ui/09-aws-settings.png)

가져오기 자체는 스캔을 하지 않습니다. 소유하거나 테스트 권한을 받은 주소만 스캔하세요. API, 가져오기 규칙, 테스트 방법: [docs/aws.md](docs/aws.md)(영어).

## 로컬 개발

- 백엔드: Go 1.27.4+, `go run .`(접근 가능한 PostgreSQL / Redis / NATS 필요).
- 프런트엔드: pnpm 12 + Node 22, `pnpm install && pnpm dev`; `pnpm build` 결과물은 패키징 시 Go 바이너리(`dict/`)에 내장됩니다.

## 아키텍처

시스템은 크게 두 부분으로 나뉩니다: **플랫폼**(상황 집계와 작업 dispatch를 담당하는, 프런트엔드가 내장된 Go 백엔드 단일 서비스)과 **스캐너**(분산형 프로브 에이전트).

![image-20250709001409876](./docs/image-20250709001409876.png)

- 플랫폼: 웹 UI, 자산 관리, 구문 검색, 시스템 설정. 모든 비즈니스 설정은 데이터베이스에 저장되며, NATS(JetStream)를 통해 스캔 노드에 작업을 dispatch하고 결과를 회수합니다.
- 스캐너: `nextassets_scanner agent` 모드로 시작해 NATS에 연결해 작업을 수신하며, 듀얼 엔진 설계 — `nextassets` 자체 엔진(포트 스캔 / HTTP 프로브 / 스크린샷 / GeoIP) + `fscan` 임베디드 SDK 엔진(약한 비밀번호 / POC / 서비스 식별).
- 노드 관리: 스캔 노드를 웹 UI에서 통합 관리하며, 텐센트 클라우드 CVM 탄력적 노드를 원클릭으로 생성 / 삭제할 수 있습니다.
- 작업 모델: 프로젝트 → 작업 계층 구조, 자산은 작업 간 자동 중복 제거되며 출처 작업 태그가 유지됩니다.

스캐너는 독립적으로 실행되며, 플랫폼의 NATS 주소에 접속할 수만 있으면 서로 다른 머신에 분산 배포할 수 있습니다.

제가 사용한 스캔 구성: Amazon, Vultr 같은 업체에서 각각 VPS 3대를 마련했고, 노드는 일본, 미국, 싱가포르, 그리고 중국 홍콩, 중국 타이완 등 지역에 분포합니다. 이 노드들에서 스캔 작업을 시작하고, 데이터는 최종적으로 한 대의 서버로 집계됩니다.

## 구문 가이드

홈페이지에 검색창이 있으며, 해당 구문을 입력하면 자산을 검색할 수 있습니다.

> 검색

![image-20250713162049187](./docs/image-20250713162049187.png)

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

> 이 섹션의 스크린샷은 SaaS 버전의 중국어 UI입니다. 현재 오픈 소스 버전의 영어 UI는 [화면 스크린샷](#화면-스크린샷)을 참고하세요.

> 상황 대시보드

![image-20250713164642611](./docs/image-20250713164642611.png)

> 데이터 표시

![image-20250714132631395](./docs/image-20250714132631395.png)

![image-20250714132617620](./docs/image-20250714132617620.png)

![image-20250714132525069](./docs/image-20250714132525069.png)

![image-20250714131828920](./docs/image-20250714131828920.png)

![image-20250713160959980](./docs/image-20250713160959980.png)

> 민감 정보 식별

![image-20250713164757443](./docs/image-20250713164757443.png)

> 사이트 스크린샷

![image-20250713164829394](./docs/image-20250713164829394.png)

> 자산 정리 및 요약

![image-20250713164940913](./docs/image-20250713164940913.png)

> 위험 경로 식별

![image-20250713164838437](./docs/image-20250713164838437.png)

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

## Star History

[![Star History Chart](https://api.star-history.com/svg?repos=Gh0xE9/NextAssets&type=Date)](https://www.star-history.com/#Gh0xE9/NextAssets&Date)
