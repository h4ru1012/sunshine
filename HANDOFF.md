# Sunshine 인계 문서

> 사용자는 "하루"(GitHub h4ru1012). 한국어, 쉬운 말, "~해요" 말투. 이 리포는 **공개** — 토큰·인증서·MAC·집 IP 를 커밋하지 말 것.

## 현재 상태 (2026-12-08)

**동작 확인됨**
- 라즈베리파이 `haru@192.168.219.199` (RPi4B1, Debian 13 arm64, 이 PC 키로 SSH, sudo 비번 없음)
  - `sunshine-relay` 0.1.0 — systemd `sunshine-relay.service`, 사용자 `sunshine`, 설정 `/etc/sunshine/relay.env`
  - 클라이언트 인증서 CA `/etc/sunshine/ca/` (ca.key 는 파이에만)
  - nginx `/etc/nginx/sites-available/sunshine.h4ru.xyz` (와일드카드 인증서 + `ssl_verify_client on`)
- DNS: `sunshine.h4ru.xyz` A → 집 IP, Cloudflare 프록시 **끔**(회색). 켜면 클라이언트 인증서가 nginx 까지 안 옴.
- PC 에이전트 0.1.0 — `C:\Program Files\Sunshine\sunshine-agent.exe`, 설정·로그 `C:\ProgramData\Sunshine\` (SYSTEM·Administrators 만), 예약 작업 "Sunshine Agent"(부팅 시 SYSTEM), 방화벽 "Sunshine Agent"(TCP 8766, 파이 IP 만)
- 시험: 인증서 없음 400, 인증서만 401, 둘 다 200. status `on`, 예약 120분 → status 에 남은 시간 → 취소 → 윈도우에 남은 종료 없음 확인.

**비밀값(리포 밖)**: `E:\claude\sunshine_secrets\` — `phone.p12`(+ `.password`), `tokens.env`(API·에이전트 토큰).

## 안드로이드 앱 (2026-12-08~09, `android/`, com.h4ru.sunshine 0.1.0)

- 디자인: Claude 디자인 캔버스 "Sunshine 앱 디자인 후보" 에서 사용자가 **B. 카드 대시보드** 고름 (라이트/다크 둘 다, `Theme.kt` Palette).
- Kotlin + Compose, AGP 9.2.1 / Gradle 9.8.1 / compose-bom 2025.10.01 (atlas 앱과 같은 판), OkHttp 4.12.
- 설정: 한 번 가져오는 `sunshine-setup.json` {host, lan, vpn, token, name, cert(DER b64), key(PKCS#8 DER b64)} → 앱 전용 저장소 `files/config.json`. p12 는 안드로이드 판마다 PBES2 지원이 달라서 안 씀. 만드는 법: `E:\claude\sunshine_secrets\phone.p12` 에서 openssl 로 cert/key DER 뽑아 python 으로 JSON (이 대화 기록 참고, 스크립트화는 아직).
- 통신(`Api.kt`): OkHttp 커스텀 Dns — 와이파이면 lan(192.168.219.199) 먼저, VPN 이면 vpn(10.224.68.1) 먼저, 그다음 공인 DNS. TLS 는 늘 host 이름으로 검증.
- 화면(`MainActivity.kt`): 상태 카드, 예약 배너+취소, 켜짐=끄기·재시작·절전·예약(2×2), 꺼짐=큰 켜기, 켜는/끄는 중 표시, 확인 대화상자, 예약 시트(끄기/재시작, 15·30·60·120분, 직접 1~1440), 설정 화면(정보·다시 가져오기·지우기). 화면 보일 때 5초(전환 중 2초)마다 상태.
- 빠른 설정 타일(`PowerTileService`), 홈 위젯 4×1(`PowerWidget`, RemoteViews), 아이콘 길게 누르기(`res/xml/shortcuts.xml`: 켜기·끄기·30분 뒤 끄기·예약 취소). 끄기는 늘 앱의 확인 대화상자로.
- **실기기 확인(갤럭시 SM-S948N, 12-09 학교 모바일 데이터)**: 상태, 예약→취소, 재시작 → PC 재부팅 → 에이전트 자동 시작까지 됨.

## relay 0.2.0 (2026-12-09) — 켜기 안 되던 것

- 증상: 학교에서 앱으로 끄기(13:17:23) → 33초 뒤 켜기(13:17:56) → 안 켜짐. 공유기 WOL 페이지로는 켜짐(BIOS·랜카드 정상).
- 확인: 파이 eth0 를 잡아 보니 매직 패킷은 정상으로 나감 → 원인은 **윈도우가 아직 꺼지는 중일 때 보낸 것**(에이전트가 먼저 죽어서 앱이 바로 '꺼짐'으로 보임).
- 고침: 켜기 받으면 3분 동안 5초마다 다시 보냄(PC 가 답하면 멈춤) + 공유기처럼 raw 이더넷 프레임(EtherType 0x0842, PC MAC·브로드캐스트)도 보냄(서비스에 CAP_NET_RAW, AF_PACKET·AF_NETLINK 허용) + 끄기/절전 뒤 1분은 에이전트가 없어도 'stopping', 재시작 뒤 3분은 'waking'.
- 확인: 파이에서 UDP·raw 둘 다 나가는 것 잡음, PC 켜져 있으면 1번 보내고 멈춤. **꺼진 PC 를 실제로 켜는 건 아직 미확인.**

**아직 안 한 것**
1. 실제 끄기 → WoL 켜기 시험 (relay 0.2.0 으로 다시) (사용자가 BIOS 에서 ErP/Deep Sleep 끄고 Wake on LAN/PCI-E 켰는지 먼저 확인). 실패하면 PC 가 집에 갈 때까지 꺼져 있음.
2. 절전 → WoL 깨우기 시험.
3. 타일·위젯·아이콘 메뉴는 실기기 미확인. 집 와이파이 경로(lan 주소)도 앱으로는 미확인.
4. 폰 다운로드 폴더의 `sunshine-setup.json` 지웠는지 확인.
5. PC IP `192.168.219.100` 이 바뀌면 relay.env 의 AGENT_URL 이 깨짐 → 공유기 DHCP 고정 권장.
6. 집 IP 가 바뀌면 Cloudflare A 레코드 갱신 필요(다른 레코드와 같은 방식으로).
7. 릴리스 서명 키(지금은 debug 키), setup 파일 만드는 스크립트.
