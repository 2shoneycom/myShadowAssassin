# 2026-12-01 — Windows 지원 7-2: 포트 모드 (v0.09 예정)

## 요청
"다음 작업 진행하자" → DEV_PLAN Phase 7-2(포트).

사용자 결정: Windows 종료 방식은 **즉시 종료**(`TerminateProcess`). Ctrl+C 주입 방식은 채택하지 않음.

## 체크리스트
- [x] 실측: 이 PC의 LISTEN 소켓 41개와 소유 프로세스 확인 → 분류 규칙과 테스트 케이스의 근거
- [x] `proc` 분리: OS 무관 파서(`proc.go`) / ps·lsof(`proc_unix.go`) / Win32(`proc_windows.go`)
- [x] `proc.Lookup`, `proc.Cwds` Windows판 (Toolhelp32, 이미지 경로, 작업 집합, 시작 시각, PEB 명령줄·작업 디렉터리)
- [x] `proc.Terminate/Kill/Alive` Windows판 (`TerminateProcess`, `WaitForSingleObject`)
- [x] 소켓: `listenSockets()`를 OS별로 (`collect_unix.go` lsof / `collect_windows.go` GetExtendedTcpTable), TCP 테이블 바이트 파서
- [x] 분류: OS별 판정 함수(`classify_*.go`), 경로 헬퍼(`paths.go`: 정규화·대소문자 무시·홈/AppData), `.exe` 제거
- [x] 명령 요약: Windows 명령줄 파서, `Scripts\` 처리, 상대 경로 표시
- [x] `platform`: Windows에서 포트 모드 활성화
- [x] `golang.org/x/sys` 직접 의존성 (`go mod tidy`)
- [x] 테스트: Windows 분류 17케이스·요약·AppData 프로젝트 제외(Windows 전용), TCP 테이블·명령줄 파서(모든 OS), macOS 분류 테스트는 `classify_unix_test.go`로 이동, `TestLookupSelf`·`TestResolveProject` Windows skip 해제
- [x] 도움말: `-f` 설명에 "Windows는 항상 즉시 종료"
- [x] 문서: ARCHITECTURE(의존성, D17-1), DEV_PLAN(7-2 ✅), DEVLOG

## 요약
**구조:** 수집·분류·표시의 공통 흐름(`Collect`, v4/v6 합치기, Docker 치환, 정렬, BIND 표기)은 그대로 두고, OS마다 다른 것만 갈아 끼웠다. 소켓 목록(`listenSockets`), 프로세스 정보(`proc.Lookup`), 경로 판정(`isApp`/`isSystem`/`isBundledRunner`), 명령줄 분리(`splitArgs`), 대소문자 정책(`foldCase`)이 그 대상이다. Windows 소켓 주소를 lsof 표기(`*`, `[::1]`)로 맞춰서 이후 로직은 한 줄도 분기하지 않는다.

**PEB 읽기:** 명령줄과 작업 디렉터리는 Windows에 공개 API가 없어서 대상 프로세스의 PEB → `RTL_USER_PROCESS_PARAMETERS`를 `ReadProcessMemory`로 읽는다(작업 관리자, Process Explorer와 같은 방식). `x/sys/windows`의 PEB 타입은 필드가 Go 포인터라서, 다른 프로세스의 주소를 담으면 GC가 잘못된 포인터로 볼 위험이 있다. 그래서 필요한 앞부분만 `uintptr` 필드로 직접 정의했다(오프셋: ProcessParameters 0x20, CurrentDirectory 0x38, CommandLine 0x70 — 64비트는 실제 실행으로 명령줄·작업 디렉터리가 맞게 나오는 것을 확인했고, 32비트 빌드 레이아웃은 계산만 했다).

**분류 결과(이 PC):** 기본 화면에 python 두 개만 보인다. 나머지는 System/svchost/lsass/sshd/tailscaled → system, VS Code/Steam/OBS/syncthing → app, Riot → other로 숨겨진다.

## 검증
- `go vet ./...`(Windows), `GOOS=darwin go vet ./...`, `go test ./...`(Windows) 통과, `gofmt` 깨끗함. 새 Windows 테스트는 `-v`로 skip 없이 실행된 것을 확인.
- 실제 실행: `shadow ports` → `:8880 python server.py --port 8880 --model Qwen/Qwen3-TTS…`(AI_Streamer/services/tts, 3h49m, 48.8MB) · `:8890 python hezzi-scheduler`, "25개 숨김". `--all`로 전체 분류 확인.
- 종료 E2E: scratchpad에 표식(`shadow_e2e_listener`)을 넣은 python 리스너를 임의 포트에 띄움 → `--json`에서 표식으로 PID 확인 → `ports kill --pid <PID>` 확인 창에서 `n` 취소 → `-y`로 종료, 목록에서 사라짐 확인. 없는 PID는 "프로세스가 없습니다" + exit 1.
- **macOS 실제 테스트는 이번에도 못 함** — CI(macos-latest)나 Mac에서 `make test` 필요. macOS 쪽 변경은 코드 이동(ps/lsof 호출을 `_unix.go`로)과 경로 헬퍼 교체다. `underHome`은 이제 `~/Library` 폴더 자체도 제외한다(이전에는 그 하위만). `shortenArg`의 상대 경로 계산은 `filepath.Rel`로 바뀌었다.

## 남은 이슈
- Docker Desktop(WSL2) 포트: 이 PC에 Docker가 없어 실측하지 못했다. `com.docker.backend.exe`는 docker로 분류되지만 실제 포트를 누가 점유하는지는 확인이 필요하다.
- WSL 안의 개발 서버는 Windows 쪽에서 `wslrelay.exe`가 포트를 점유한다 → 지금은 app/system으로 숨겨진다. 표시 방법은 후속으로 검토한다.
- 32비트(WOW64) 프로세스의 작업 디렉터리는 64비트 PEB 값이라 정확하지 않을 수 있다(개발 서버는 대부분 64비트).
- 다음 단계: 7-3 프로세스 모드(`proc.ListUser`, 제외 규칙, 시작한 곳, Ctrl+Z가 없는 Windows에서의 상태 정의).
