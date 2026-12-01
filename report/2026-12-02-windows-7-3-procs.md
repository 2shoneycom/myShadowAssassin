# 2026-12-02 — Windows 지원 7-3: 프로세스 모드 (v0.11 예정)

## 요청
"다음 작업 진행하자" → DEV_PLAN Phase 7-3(프로세스).

사용자 결정: Windows 상태는 **3가지**(실행(터미널) / 터미널 없음 / 고아).

## 체크리스트
- [x] 실측: 이 PC의 내 프로세스 트리를 이름·부모 관계만으로 확인(임시 덤프 테스트, 명령줄 미출력, 확인 후 삭제)
- [x] `proc.ListUser` Windows판: 토큰 SID, CPU 샘플, 경로·메모리·시각·명령줄·작업 디렉터리, `ParentGone`
- [x] procs 공통 로직 정리: `progName`(소문자·`.exe` 제거), `parentOf`(PID 재사용 방지), `hasShellAncestor`, 래퍼 `cmd /c`·`-Command`
- [x] OS별 분리: `os_unix.go`(macOS 상태·시작한 곳·시스템 유틸리티) / `os_windows.go`
- [x] `ports.BundledRuntime`(OS별), AppData 패키지 매니저 CLI 폴더는 앱 아님
- [x] `proc.StopDesc`: 확인 창 종료 방식 문구 OS별, 도움말 상태 표기
- [x] `platform`: Windows에서 프로세스 모드 활성화
- [x] 테스트: `procs_unix_test.go`(기존 macOS), `procs_windows_test.go`(Windows 표), `TestListUserSelf` Windows 활성화
- [x] 문서: ARCHITECTURE D17-2, DEV_PLAN 7-3 ✅, DEVLOG

## 요약
**실측에서 얻은 것:** VS Code 터미널은 `Code.exe → powershell.exe`, 작업 스케줄러가 띄운 셸은 부모가 다른 사용자(SYSTEM) 소유다. Windows venv의 `python.exe`는 실제 인터프리터를 자식으로 띄운다(두 겹). TTS 서버는 띄운 스크립트가 끝나 부모가 없다. 이 네 가지가 상태·시작한 곳·작업 묶기 설계의 근거다.

**고아 판정:** Windows는 고아를 다시 입양하지 않고 PPID를 그대로 둔다. 그 번호가 다른 프로세스에 재사용될 수도 있어서 "스냅샷에 없음 또는 부모가 자식보다 늦게 시작"을 종료로 본다. 부모를 열 수 없으면(다른 사용자) 살아 있다고 본다. 그래서 스케줄러 셸은 고아가 아니다.

**고친 판단:** AppData의 WinGet 폴더를 처음엔 dev로 분류했는데, 실제 실행해 보니 winget으로 설치한 syncthing 데몬이 개발 프로세스로 잡혔다. macOS의 Homebrew와 같이 "앱은 아님 → 작업 폴더가 홈 아래면 dev, 아니면 other"로 바꿨다. 그 결과 uv(작업 폴더가 프로젝트)는 dev, syncthing은 `--all`에서만 보인다.

**CPU:** 200ms 샘플에서 값이 0.0/7.8/31.2%로만 나왔다. Windows의 프로세스 CPU 시간이 약 15.6ms 단위로 갱신되기 때문이다. 500ms로 늘려 3.1% 단위가 됐다(전체 실행 약 0.7초).

## 검증
- Windows: `go vet`, `go test ./...` 통과, `GOOS=darwin go vet`, `GOOS=linux go build` 통과, gofmt 깨끗함. 남은 Windows skip은 7-4·7-5 항목뿐.
- 실제 실행: `shadow procs` → `고아 · AI_Streamer/services/tts · python server.py …`, `실행(터미널) · PowerShell · v1.59 · uv run --no-sync hezzi-scheduler (+3)`. `--tree`로 uv → hezzi-scheduler → python → python 확인. `--all`에 syncthing·Riot(other).
- E2E(직접 만든 표식 스크립트 `shadow_e2e_job.py`): 부모+자식 작업은 `실행(터미널)`으로 한 작업이 되고, 중간 프로세스가 끝난 자식은 `고아`로 나온다. `procs kill <루트>`에서 `n` 취소 → `-y`로 작업(프로세스 2개)과 고아 종료, 목록에서 사라짐 확인. 없는 PID는 exit 1.
- **macOS 실제 테스트는 못 함** — macOS 쪽 변경: 상태·시작한 곳 코드를 `os_unix.go`로 이동(내용 동일), 이름 비교를 소문자로, 부모 따라가기에 "부모가 자식보다 늦게 시작이면 끊기" 추가(macOS에서는 해당 없음), 번들 런타임 판정을 `ports.BundledRuntime`으로 이동(내용 동일). CI나 Mac에서 `make test` 필요.

## 남은 이슈
- 숨김 창으로 실행된 셸(작업 스케줄러의 `-WindowStyle Hidden`)의 자식도 "실행(터미널)"로 표시된다. 창이 보이는지는 구분하지 못한다.
- Claude Code처럼 명령마다 셸을 새로 띄우고 끝내는 도구 아래의 프로세스는, 체인이 끊겨 시작한 곳이 `bash`로 나올 수 있다(실측).
- TUI 2번 탭은 실제 화면으로 띄워보지 않았다(렌더 테스트만).
- 다음 단계: 7-4 모델 모드(`proc.ListAll`, 저장 경로, 엔진 무관 GPU 프로세스 감지 제안 검토).
