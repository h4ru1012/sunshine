# Sunshine

폰에서 집 PC 를 켜고(Wake-on-LAN), 끄고, 재시작·절전·끄기 예약을 하는 도구예요.

```
폰 앱 ──HTTPS + 클라이언트 인증서 + 토큰──▶ nginx (라즈베리파이)
                                              │
                                     sunshine-relay (127.0.0.1:8765)
                                       ├─ 켜기: 매직 패킷 브로드캐스트
                                       └─ 나머지: PC 에이전트로 전달
                                              │  (랜, 토큰, 허용 IP)
                                     sunshine-agent (PC :8766)
                                       └─ shutdown.exe / SetSuspendState
```

- `cmd/relay` — 라즈베리파이에서 도는 중계 서비스 (Go, 표준 라이브러리만)
- `cmd/agent` — 윈도우 PC 에이전트 (SYSTEM 예약 작업으로 부팅 때 시작)
- `internal/wol` — 매직 패킷
- `android` — 안드로이드 앱 (Kotlin, Compose). 화면, 빠른 설정 타일, 홈 위젯, 아이콘 메뉴
- `tools/make-setup.py` — 앱이 한 번 가져오는 설정 파일 만들기
- `deploy/pi` — systemd 유닛, nginx 사이트, 설치·클라이언트 인증서(만들기·막기) 스크립트
- `deploy/pc` — 에이전트 설치 스크립트 (관리자 PowerShell)

토큰·인증서·MAC 같은 값은 이 공개 리포에 넣지 않아요. 라즈베리파이 `/etc/sunshine/`, PC `C:\ProgramData\Sunshine\` 에만 있어요.

## API (relay, 모두 `Authorization: Bearer <API 토큰>` 필요)

| 요청 | 설명 |
|---|---|
| `GET /api/status` | `state`: `on` / `off` / `waking`(켜기 보낸 뒤 최대 3분) / `stopping`(끄기 보낸 뒤 꺼질 때까지, 최대 2분), `agent`: 호스트 이름·가동 시간·예약, `agent_error`: `auth` 면 PC 는 켜져 있지만 에이전트가 relay 를 거절함 |
| `POST /api/wake` | 매직 패킷 보내기 (PC 가 켜질 때까지 최대 3분 동안 5초마다 다시) |
| `POST /api/power` `{"action":"shutdown"\|"restart"\|"sleep"}` | 5초 뒤 강제 종료/재시작, 2초 뒤 절전 |
| `POST /api/schedule` `{"minutes":1..1440,"action":"shutdown"\|"restart"}` | 예약 (윈도우가 자체 경고를 띄움) |
| `DELETE /api/schedule` | 예약 취소 |

## 빌드

```powershell
go test ./...
$env:GOOS='linux'; $env:GOARCH='arm64'; $env:CGO_ENABLED='0'; go build -trimpath -ldflags "-s -w -X main.version=X.Y.Z" -o dist/sunshine-relay ./cmd/relay
$env:GOOS='windows'; $env:GOARCH='amd64'; go build -trimpath -ldflags "-s -w -X main.version=X.Y.Z" -o dist/sunshine-agent.exe ./cmd/agent
```

## 설치

- 라즈베리파이: `deploy/pi/*` 와 `dist/sunshine-relay` 를 한 폴더에 복사 → `sudo sh install.sh <PC MAC> <PC IP>`
- 폰 인증서: `sudo sh new-client.sh <이름>` → `/root/sunshine-clients/<이름>.p12` 와 `.p12.password`. 이 둘과 토큰을 PC 비밀 폴더에 두고 `tools/make-setup.py` 로 앱에 넣을 설정 파일을 만들어요
- 폰을 잃어버렸을 때: `sudo sh revoke-client.sh <이름>` 으로 그 인증서만 막고, `/etc/sunshine/relay.env` 의 `SUNSHINE_API_TOKEN` 도 바꿔요 (다른 폰은 설정 파일을 다시 가져와야 해요)
- PC: 관리자 PowerShell 에서 `deploy\pc\install-agent.ps1 -Exe dist\sunshine-agent.exe -Token <에이전트 토큰> -RelayIP <라즈베리파이 집 안 주소>` (업데이트 때는 `-Exe` 만)
- 안드로이드 앱: `cd android` → `gradlew.bat assembleDebug`
