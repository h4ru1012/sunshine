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

**아직 안 한 것**
1. 실제 끄기 → WoL 켜기 시험 (사용자가 BIOS 에서 ErP/Deep Sleep 끄고 Wake on LAN/PCI-E 켰는지 먼저 확인).
2. 절전 → WoL 깨우기 시험.
3. 안드로이드 앱 (상태·켜기·끄기·재시작·절전·예약). 클라이언트 인증서는 앱이 p12 를 KeyStore 로 읽어 OkHttp 에 넣기.
4. **집 와이파이에서 도메인 접속 안 됨**: 공유기가 NAT 루프백(헤어핀)을 안 해서 PC 에서 `sunshine.h4ru.xyz`(공인 IP) 접속이 시간 초과. 앱은 집 랜이면 `192.168.219.199` 로 붙되 SNI/Host 는 `sunshine.h4ru.xyz` 로 (OkHttp 커스텀 Dns 로 두 주소 시도).
5. PC IP `192.168.219.100` 이 바뀌면 relay.env 의 AGENT_URL 이 깨짐 → 공유기 DHCP 고정 권장.
6. 집 IP 가 바뀌면 Cloudflare A 레코드 갱신 필요(다른 레코드와 같은 방식으로).
