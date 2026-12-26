# Sunshine 인계 문서

> 사용자는 "하루"(GitHub h4ru1012). 한국어, 쉬운 말, "~해요" 말투. 이 리포는 **공개** — 토큰·인증서·MAC·집 IP 를 커밋하지 말 것.

## 한눈에 (2026-12-26 갱신)

- **다 됨, 실기기 확인**: 폰 앱(갤럭시 SM-S948N)으로 상태·예약/취소·재시작·끄기→켜기(WoL) — 모바일 데이터로 밖에서(12-09). **집 와이파이 경로도 됨**: 12-20 19:14 앱(okhttp)이 집 랜 주소로 붙어 켜기 → 7번째 보낸 뒤 PC 응답.
- **남은 것(급하지 않음)**: 릴리스 서명 키(서명이 바뀌면 앱을 지우고 다시 깔고 설정도 다시 가져와야 함 — 사용자에게 먼저 말하기), 절전→WoL 시험(사용자가 할 때만), 폰 다운로드 폴더 `sunshine-setup.json` 은 12-20 에 보니 없음(다른 폴더·휴지통은 안 봄).
- **여러 기기 + 나스(12-23, relay 0.3.0·agent·앱 0.2.0 모두 설치함)**
  - relay: 첫 PC 는 `relay.env`, 나머지는 `/etc/sunshine/devices.json`(`deploy/pi/add-device.sh`). 옛 앱은 `/api/status` 같은 주소로 첫 PC 를 계속 씀. 새 앱은 옛 relay(404)면 기기 하나로 동작. 파이에 **0.3.0 배포함(12-23 15:02)**, 이전 판은 `/usr/local/bin/sunshine-relay.0.2.1`. 나스(id `nas`)도 등록함: 파이에서 본 MAC 이 DSM 값과 같음, 토큰은 `sunshine_secrets/nas-agent.txt`.
  - 나스 = 헤놀로지 SA6400(실제 기계 ThinkStation P510). `deploy/nas` → `tools/build-spk.py` → `dist/sunshine-agent-0.2.0-1.spk`. DSM 7 은 서명 없는 패키지에 root 를 안 줘서 sudoers(`allow-power.sh`, 작업 스케줄러에서 한 번)로 poweroff·reboot 만 허용.
  - **나스에서 확인함**: 패키지 설치, SSH 로 `allow-power.sh` 실행(`sudo -l` 에 poweroff·reboot 만 나옴), 앱에서 예약·취소(12-23 15:08), 나스가 다시 켜진 뒤(12-23 18:52) 에이전트가 저절로 시작됨 — 12-26 까지 계속 켜짐, agent 0.2.0. BIOS 는 Wake on LAN=Automatic, Enhanced Power Saving Mode=Disabled, After Power Loss=Power On(화면 사진으로 확인).
  - **아직 안 해 본 것**: 앱에서 나스 **재시작·종료·켜기**. 12-26 에 파이 기록을 보니 나스로 간 전원 명령과 켜기 신호가 하나도 없음(18:52 의 재부팅은 앱으로 한 것이 아님). 사용자가 할 때만.
  - 켜기 전에 볼 것: P510 BIOS 의 Wake on LAN 켜기·절전(ErP) 끄기, 로더의 MAC 과 실제 랜카드 MAC 이 다르면 `add-device.sh` 에 둘 다 쉼표로. 처음 끄는 시험은 집에서.
  - 앱: 기기가 둘 이상이면 카드 목록 → 누르면 기기 화면. 하나면 예전 화면 그대로. 설정의 "기본 기기" = 타일·아이콘 메뉴.
  - 위젯: 기기는 **위젯 자체의 설정**(`WidgetConfigActivity`: 놓을 때, 또는 길게 눌러 설정)에서 고름 — 사용자가 앱 설정에 넣지 말라고 함. 2x2 는 2대, 4x2 는 3대까지. 예전에 놓은 위젯은 기본 기기를 따라감.
  - 에뮬레이터에서 가짜 기기 2대로 확인: 목록·기기별 명령·예약·나스 확인창·권한/RAID 안내·기본 기기 타일·옛 relay·위젯 설정·다크, 튕김 0.
- 지금 돌고 있는 판: relay **0.3.0**(파이, 12-23), agent **0.1.1**(PC, 12-23 설치·확인), agent **0.2.0**(나스, 12-23), 앱 **0.2.0**(12-23 사용자가 설치했다고 함). 그 전 앱: **0.1.2**(debug 서명, 12-23 사용자가 갤럭시에 `adb install -r` 로 설치했다고 함. 타일·위젯 4×1·아이콘 메뉴 갤럭시 확인 끝). **0.1.5**(위젯 5가지 크기 + 사용자가 정한 문구: 취소·삭제, "끄기"→**종료**, 상태는 켜짐/꺼짐/종료 중, **업타임**, **LAN 주소**·**WireGuard 주소** — 새 문구도 이 말로)는 0.2.0 에 들어 있음.
- setup 파일: `python -I tools/make-setup.py --secrets E:/claude/sunshine_secrets --lan <파이 LAN IP> --vpn <파이 wg IP>` → `sunshine_secrets/sunshine-setup.json` (리포 안·비밀 폴더 밖에는 안 씀, 값은 출력 안 함). 12-16 지금 쓰는 파일과 8칸 모두 같은 것 확인.
- 디자인 캔버스: https://claude.ai/artifact/TSxQvGg3GtUcBgMtt3zFTX (B 채택).
- **앱 아이콘(0.1.1, 12-20)**: 일출 "A2 붉은 새벽" — 사용자가 고름. 하늘=`ic_launcher_bg`, 해·바다=`ic_launcher_fg`(한 층이라 수평선이 안 어긋남), 테마 아이콘=`ic_launcher_mono`. 갤럭시 앱 정보 화면에서 확인. 후보 캔버스: https://claude.ai/artifact/XkpzSZrB6C5P1aCwGULDw9
- **전체 코드 리뷰(12-23) → 모두 고침.** relay 0.2.1 · agent 0.1.1 · 앱 0.1.2. 요점:
  - 앱: 명령(예약·취소·켜기·끄기)은 밖에 안 열린 `CommandEntry`(activity-alias)로만 받음 → 다른 앱이 못 보냄. 화면 회전·최근앱으로 다시 열 때 재실행 안 함.
  - 앱: 타일·위젯의 통신은 `RelayJob`(JobService)로 함. **최신 안드로이드는 화면이 없는 앱의 인터넷을 막아서**(netpolicy `APP_BACKGROUND`) 서비스·리시버에서 바로 요청하면 시간 초과됨. 타일에 `ACTIVE_TILE`·`requestListeningState` 를 다시 넣지 말 것(무한 반복했음).
  - relay: 꺼지는 중인 PC 의 응답을 "켜짐"으로 안 봄(`goingDown`), 에이전트 401/403 은 `agent_error: auth`.
  - agent: 예약을 `schedule.json` 에 적어 재시작해도 기억, 새 명령 전에 항상 `shutdown /a`.
  - 폰 분실: `deploy/pi/revoke-client.sh`. 집 안 주소는 `sunshine_secrets/addresses.txt` 에만.
  - 앱 시험은 에뮬레이터를 `-port 5590` + `ANDROID_ADB_SERVER_PORT=5038` 로 켜면 다른 세션과 안 부딪힘.

### 다시 배포하는 법
- relay: `GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X main.version=X.Y.Z" -o dist/sunshine-relay ./cmd/relay` → `scp dist/sunshine-relay deploy/pi/* haru@<파이 집 안 주소>:sunshine-install/` → 파이에서 `cd ~/sunshine-install && sudo sh install.sh <PC MAC> <PC 집 안 주소>` (토큰·CA 는 그대로 둠). MAC 은 `/etc/sunshine/relay.env` 에 있음.
- agent: `GOOS=windows go build ... -o dist/sunshine-agent.exe ./cmd/agent` → 관리자 PowerShell 에서 `deploy\pc\install-agent.ps1 -Exe dist\sunshine-agent.exe` (토큰 생략하면 기존 것 씀). 사용자가 UAC 예를 눌러야 함.
- 앱: `android\gradlew.bat assembleDebug` → `adb install -r android\app\build\outputs\apk\debug\app-debug.apk` (폰은 무선 adb, 집 와이파이일 때만).
- 확인 스크립트가 필요하면: `phone.p12` 에서 PEM 을 뽑아 python ssl 로 `--resolve` 처럼 파이 LAN IP 에 SNI `sunshine.h4ru.xyz` 로 붙음 (PC 에서는 헤어핀이 안 돼서 공인 IP 로는 안 붙음). Windows curl(schannel)은 EC p12 를 못 읽음.

## 처음 만들 때 상태 (2026-12-08)

**동작 확인됨**
- 라즈베리파이 `haru@<파이 집 안 주소>` (RPi4B1, Debian 13 arm64, 이 PC 키로 SSH, sudo 비번 없음)
  - `sunshine-relay` 0.1.0 — systemd `sunshine-relay.service`, 사용자 `sunshine`, 설정 `/etc/sunshine/relay.env`
  - 클라이언트 인증서 CA `/etc/sunshine/ca/` (ca.key 는 파이에만)
  - nginx `/etc/nginx/sites-available/sunshine.h4ru.xyz` (와일드카드 인증서 + `ssl_verify_client on`)
- DNS: `sunshine.h4ru.xyz` A → 집 IP, Cloudflare 프록시 **끔**(회색). 켜면 클라이언트 인증서가 nginx 까지 안 옴.
- PC 에이전트 0.1.1 — `C:\Program Files\Sunshine\sunshine-agent.exe`, 설정·로그 `C:\ProgramData\Sunshine\` (SYSTEM·Administrators 만), 예약 작업 "Sunshine Agent"(부팅 시 SYSTEM), 방화벽 "Sunshine Agent"(TCP 8766, 파이 IP 만)
- 시험: 인증서 없음 400, 인증서만 401, 둘 다 200. status `on`, 예약 120분 → status 에 남은 시간 → 취소 → 윈도우에 남은 종료 없음 확인.

**비밀값(리포 밖)**: `E:\claude\sunshine_secrets\` — `phone.p12`(+ `.password`), `tokens.env`(API·에이전트 토큰).

## 안드로이드 앱 (2026-12-08~09, `android/`, com.h4ru.sunshine 0.1.0)

- 디자인: Claude 디자인 캔버스 "Sunshine 앱 디자인 후보" 에서 사용자가 **B. 카드 대시보드** 고름 (라이트/다크 둘 다, `Theme.kt` Palette).
- Kotlin + Compose, AGP 9.2.1 / Gradle 9.8.1 / compose-bom 2025.10.01 (atlas 앱과 같은 판), OkHttp 4.12.
- 설정: 한 번 가져오는 `sunshine-setup.json` {host, lan, vpn, token, name, cert(DER b64), key(PKCS#8 DER b64)} → 앱 전용 저장소 `files/config.json`. p12 는 안드로이드 판마다 PBES2 지원이 달라서 안 씀. 만드는 법: `E:\claude\sunshine_secrets\phone.p12` 에서 openssl 로 cert/key DER 뽑아 python 으로 JSON (이 대화 기록 참고, 스크립트화는 아직).
- 통신(`Api.kt`): OkHttp 커스텀 Dns — 와이파이면 lan(<파이 집 안 주소>) 먼저, VPN 이면 vpn(<파이 WireGuard 주소>) 먼저, 그다음 공인 DNS. TLS 는 늘 host 이름으로 검증.
- 화면(`MainActivity.kt`): 상태 카드, 예약 배너+취소, 켜짐=끄기·재시작·절전·예약(2×2), 꺼짐=큰 켜기, 켜는/끄는 중 표시, 확인 대화상자, 예약 시트(끄기/재시작, 15·30·60·120분, 직접 1~1440), 설정 화면(정보·다시 가져오기·지우기). 화면 보일 때 5초(전환 중 2초)마다 상태.
- 빠른 설정 타일(`PowerTileService`), 홈 위젯 5종(`PowerWidget.kt`, RemoteViews: 4×1 `PowerWidget` + `PowerWidget1x1/2x1/2x2/4x2`; 고르는 목록이 provider 단위라 크기마다 클래스가 하나씩. `PowerWidget` 이름은 바꾸면 이미 놓은 위젯이 사라짐. 4×2 에 절전은 일부러 안 넣음 — 절전→WoL 미확인), 아이콘 길게 누르기(`res/xml/shortcuts.xml`: 켜기·끄기·30분 뒤 끄기·예약 취소). 끄기는 늘 앱의 확인 대화상자로.
- **실기기 확인(갤럭시 SM-S948N, 12-09 학교 모바일 데이터)**: 상태, 예약→취소, 재시작 → PC 재부팅 → 에이전트 자동 시작까지 됨.

## relay 0.2.0 (2026-12-09) — 켜기 안 되던 것

- 증상: 학교에서 앱으로 끄기(13:17:23) → 33초 뒤 켜기(13:17:56) → 안 켜짐. 공유기 WOL 페이지로는 켜짐(BIOS·랜카드 정상).
- 확인: 파이 eth0 를 잡아 보니 매직 패킷은 정상으로 나감 → 원인은 **윈도우가 아직 꺼지는 중일 때 보낸 것**(에이전트가 먼저 죽어서 앱이 바로 '꺼짐'으로 보임).
- 고침: 켜기 받으면 3분 동안 5초마다 다시 보냄(PC 가 답하면 멈춤) + 공유기처럼 raw 이더넷 프레임(EtherType 0x0842, PC MAC·브로드캐스트)도 보냄(서비스에 CAP_NET_RAW, AF_PACKET·AF_NETLINK 허용) + 끄기/절전 뒤 1분은 에이전트가 없어도 'stopping', 재시작 뒤 3분은 'waking'.
- 확인: 파이에서 UDP·raw 둘 다 나가는 것 잡음, PC 켜져 있으면 1번 보내고 멈춤.
- **실기기 확인(12-09 18시, 집, 폰은 모바일 데이터)**: 앱 끄기 18:05:25 → 켜기 18:06:30 → PC 부팅 18:06:45 → 6번째 보낸 뒤 에이전트 응답(약 36초). 끄기→켜기 성공.

**아직 안 한 것**
1. ~~끄기 → WoL 켜기~~ 됨(12-09).
2. 절전 → WoL 깨우기 시험.
3. ~~타일·위젯·아이콘 메뉴~~ 갤럭시 확인됨(12-23). ~~집 와이파이 경로~~ 됨(12-20).
4. ~~폰 다운로드 폴더의 `sunshine-setup.json`~~ 12-20 확인, 없음.
- 참고: 12-20 바깥 스캐너(Palo Alto Cortex Xpanse)가 `/` 를 두드렸지만 인증서가 없어서 nginx 에서 막힘 — 정상.
- 12-20 에는 갤럭시가 무선 adb 로 붙어 있었음(V50 은 USB, 승인 안 됨). `adb install -r` 로 덮어 깔면 설정이 남음.
5. PC IP `<PC 집 안 주소>` 이 바뀌면 relay.env 의 AGENT_URL 이 깨짐 → 공유기 DHCP 고정 권장.
6. 집 IP 가 바뀌면 Cloudflare A 레코드 갱신 필요(다른 레코드와 같은 방식으로).
7. 릴리스 서명 키(지금은 debug 키). ~~setup 파일 스크립트~~ 됨(tools/make-setup.py).
