# DEVLOG.md

## v0.18 — 2026-12-03 (커밋 예정)
- 루트에 `PATCH_NOTE.md` 추가(사용자 요청): 릴리스 v0.5.0 ~ v0.9.0의 사용자용 변경 내역(새 기능/수정), 최신이 위. 태그별 커밋 범위(`git log <이전 태그>..<태그>`)와 태그 날짜로 정리.
- README: 라이선스 위에 "패치 내역" 섹션과 `PATCH_NOTE.md` 바로가기 링크.
- CLAUDE.md: 릴리스 태그를 제안할 때 PATCH_NOTE.md에 항목을 추가하는 규칙.
- 보고서: `report/2026-12-03-patch-note.md`

## v0.17 — 2026-12-03 (커밋 예정)
- 모드 4 기능 추가(사용자 요청): **실행 중이 아닌 디스크 모델 삭제** — `shadow models rm <ID|이름> [-y]`, TUI 모델 탭 디스크 보기(`v`)에서 `x`. `shadow models -d`에 ID 열, TUI 상세에 ID.
- 소스별(사용자 결정): Ollama는 API `DELETE /api/delete`(= `ollama rm`, 공유 blob 유지), 서버가 꺼져 있으면 안내만. HF·LM Studio·llama.cpp는 영구 삭제(HF `.locks` 짝 폴더, llama.cpp `.json`/`.etag`까지).
- 안전장치: 저장소 밖·루트 경로 거부, LM Studio 기본 포함 모델 거부, 로드된 모델·열린 파일(삭제 직전 lsof) 거부, 이름이 여러 모델에 맞으면 거부(ID 후보 표시).
- 확인 창: 확보 공간, 남는 중복 사본, 이 파일을 심링크로 쓰는 다른 모델(LM Studio → HF blob이면 함께 깨짐) 경고.
- 실측(삭제는 하지 않음): 디스크 모델 14개 ID 표시, HF 모델 확인 창 → `n` 취소, 중복 모델은 "다른 사본은 남습니다", LM Studio 기본 포함 모델 거부, 이름 `gguf`는 7개 후보로 거부.
- 테스트: 거부 조건(기본 포함·로드됨·실행 중 파일·저장소 밖·루트), ID/이름 매칭, 심링크 경고·확보 공간, 소스별 실제 삭제(임시 저장소, Ollama는 httptest), Ollama 꺼짐 시 아무것도 지우지 않음, TUI 확인 창.
- 보고서: `report/2026-12-03-models-rm.md`

## v0.16 — 2026-12-02 (커밋 예정)
- TUI 버그 수정(사용자 제보, 스크린샷): 한글 입력 상태에서 단축키를 누르면(r → ㄱ, q → ㅂ) 동작하지 않고 화면이 깨짐(탭 줄 사라짐, 상태 줄 중복). 줄을 화면 폭까지 공백으로 채우므로 숨긴 커서가 맨 아래 줄 끝에 남고, IME가 그 자리에 조합 중인 글자를 그리면 줄이 넘쳐 화면이 한 줄 스크롤됨(렌더러는 모름).
- 수정: 맨 아래 한 줄을 비워 둠(`fitScreen`에 높이-1, 목록 높이 -1) → 조합 글자가 넘쳐도 스크롤되지 않음.
- 한글 키는 실행하지 않고 빨간 경고 `한글 입력 상태입니다 — 한/영 키로 영문으로 바꾼 뒤 다시 눌러 주세요 (ㄱ → r)`, 다음 영문 키에서 해제. 두벌식 자모로 원래 키를 알 수 있어도 실행하지 않음(IME가 키를 붙잡거나 합쳐 보내고, 확인 창에서 ㅛ가 "y"가 되면 안 됨). 필터 입력에서는 한글 허용.
- 사용자 테스트 중 Terminal.app 크래시(SIGBUS, Terminal 프로세스 자체): 처음 수정은 한글 키마다 화면 전체 지우기(`tea.ClearScreen`)를 했는데, 조합 중 화면 지우기가 Terminal.app 버그를 건드린 것으로 보고 제거. 터미널 앱 버그라 앱 쪽에서 완전히 막을 수는 없음.
- 테스트: 한글 키 경고·미실행(ㄱ·ㅂ), 확인 창 ㅛ 무시, 영문 복귀 시 경고 해제, 필터 한글, 프레임이 맨 아래 줄을 비움.
- 보고서: `report/2026-12-02-tui-hangul-input.md`

## v0.15 — 2026-12-02 (커밋 예정)
- TUI 개선(사용자 제보): `r` 새로고침이 "새로고침…"에서 멈춘 것처럼 보여 끝났는지 알 수 없음 → 진행 중엔 상태 줄에 `⠋ 패키지 새로고침 중… 1.2초`, 끝나면 `✓ 패키지 새로고침 완료 · 1.3초 · 15:04:05`, 실패하면 빨간 `✗ … 실패: 이유`. `R`(전체 재측정)·프로세스 탭 `a`도 같은 방식.
- TUI 버그 수정(사용자 제보): 새로고침 후 위쪽 줄(탭)이 잘림. 첫 줄(탭 + 상태 설명)을 화면 폭으로 자르지 않아, 새로고침 중 "⠋ 갱신 중"과 패키지 합계가 붙으면 줄이 넘쳐 화면보다 높아지고 맨 위가 밀려 올라감(60칸 화면에서 161칸). ←→로 탭을 바꾸면 설명이 짧아져 돌아오던 것. 모든 줄을 폭으로 자르고 화면 높이를 넘지 않게(`fitScreen`), 여러 줄 오류 메시지는 한 줄로.
- 테스트: 새로고침 상태 진행→완료/실패, 프레임이 화면 크기를 넘지 않음(수정 전 코드에서 실패 확인).
- 보고서: `report/2026-12-02-tui-refresh-status.md`

## v0.14 — 2026-12-02 (커밋 예정)
- Phase 7-6 배포 준비(사용자 결정: Scoop 버킷, 7-5b 전 릴리스, PR로 CI 확인 후 main 병합).
- GoReleaser: Windows amd64·arm64 zip + Scoop 매니페스트(`2shoneycom/scoop-bucket`), 채널별 `ids` 분리, release.yml에 `SCOOP_BUCKET_GITHUB_TOKEN`.
- `shadow update`: Scoop 설치 감지(`scoop\apps\myshadowassassin`, `$SCOOP`) → `scoop update`, 그 외 Windows는 Scoop 설치 안내.
- 로컬 검증: goreleaser 2.20.3(winget 설치) check·스냅샷 빌드 성공, 매니페스트/cask가 각자 OS 파일만 가리킴.
- PR CI 결과: macOS 통과(Windows 작업의 첫 macOS 검증), windows-latest에서 `TestDetect` 실패 — Caskroom 판정이 `/`로만 비교해 Windows 경로(`\`)에서 실패. 로컬 Windows는 개발자 모드가 꺼져 심링크를 못 만들어 이 케이스가 늘 건너뛰어졌고, CI 러너(관리자)에서 처음 실행됨. `filepath.ToSlash`로 비교하도록 수정.
- 보고서: `report/2026-12-02-windows-7-6-release.md`

## v0.13 — 2026-12-02 (커밋 예정)
- Phase 7-5a 완료: **Windows에서 패키지 모드 동작** (`shadow pkg`, `pkg rm`, `pkg clean`, TUI 1번 탭) — 이제 Windows에서 4개 모드 모두 실행 가능(Windows 전용 매니저는 7-5b).
- 디스크 스캐너 Windows 가속(디렉터리 목록 메타데이터 사용, 약 5배), 크기는 4KiB 클러스터 올림·클라우드 자리표시자 0·압축/sparse 실제 할당.
- 휴지통(사용자 결정): Windows 휴지통, 영구 삭제될 상황엔 경고 창. E2E로 휴지통의 원래 위치까지 확인.
- node·python Windows판, go·rust·java·ruby·docker 경로 OS별, 수집기 목록·도움말 대상 OS별, pkgs docker가 `DockerExe()` 공유.
- 버그(테스트로 발견): Windows ruby gem 경로에서 루트를 한 단계 덜 올라감.
- 실측: 합계 43.3GB(프로젝트 venv 26.3GB, uv 캐시 16.1GB …), 첫 실행 16.5초·이후 0.6초.
- CLAUDE.md: Windows 경로를 Python 일반 문자열로 편집하지 않는다는 규칙 추가.
- TUI 버그 수정(사용자 제보, 스크린샷): 선택된 줄의 크기 막대가 반전되어 구멍처럼 보임 — 반전된 "█"는 배경색 블록이 된다(macOS에도 있던 버그). 선택 줄에서 막대 구간만 반전하지 않음. 작은 값 표시 "▏"는 Windows 콘솔 글꼴에 없어 "?" 상자로 보임 → Windows는 `|`(`ui.BarTick`).
- 보고서: `report/2026-12-02-windows-7-5a-pkg.md`

## v0.12 — 2026-12-02 (커밋 예정)
- Phase 7-4 완료: **Windows에서 모델 모드 동작** (`shadow models [-r|-d|--dup]`, `models stop`, TUI 4번 탭) — 이제 Windows에서 패키지 외 3개 모드 지원.
- 엔진 무관 감지(사용자 결정): 개발 프로세스의 전용 GPU 메모리(PDH, ≥256MB) 또는 매핑된 모델 파일 → 엔진은 DLL로(PyTorch 등), 모델은 매핑 파일/`--model`로. 모든 행에 프로세스별 VRAM.
- `proc` Windows: `ListAll`, `OpenFiles`(매핑 뷰 + NT 장치 경로 변환), `GPUMemory`, `Modules`.
- 명령줄·경로 처리 Windows판(따옴표, 대소문자, `\`), Ollama·LM Studio Windows 경로, llama.cpp 캐시 `%LOCALAPPDATA%\llama.cpp`.
- 수정: 디스크 합계 줄의 빈 괄호(`합계 0B  ()`).
- 실측: GPU 4.2GB의 정체였던 TTS 서버를 `pytorch · Qwen/Qwen3-TTS-12Hz-0.6B-Base · 3.5GB`로 표시. mmap 테스트 프로세스로 매핑 파일 신호와 `models stop` 확인.
- 보고서: `report/2026-12-02-windows-7-4-models.md`

## v0.11 — 2026-12-02 (커밋 예정)
- Phase 7-3 완료: **Windows에서 프로세스 모드 동작** (`shadow procs [--tree] [--all]`, `procs kill`, TUI 2번 탭).
- `proc.ListUser` Windows판: 토큰 SID로 내 프로세스, CPU 500ms 샘플, 부모 종료(PID 재사용 포함) 감지.
- 상태 3가지(사용자 결정): 실행(터미널) / 터미널 없음 / 고아. 시작한 곳: VS Code·Windows Terminal·Claude Code·탐색기·셸 이름 등.
- 셸·래퍼·콘솔 호스트 Windows판, 앱 번들 런타임 판정을 `ports.BundledRuntime`으로 이동(OS별).
- 분류 보강: AppData의 패키지 매니저 CLI 폴더(WinGet·Python·npm…)는 앱이 아님 — 처음 dev로 했다가 winget syncthing이 잡혀 Homebrew식(홈 규칙)으로 수정.
- 확인 창 종료 방식 문구 OS별(`proc.StopDesc`), 도움말에 Windows 상태 표기.
- 테스트: macOS procs 테스트를 `procs_unix_test.go`로, Windows 프로세스 표 테스트 추가(실제 트리 기반 9가지 경우), `TestListUserSelf` Windows 활성화.
- 실측: TTS 서버가 고아(실행한 스크립트 종료), 스케줄러가 `uv run … (+3)` 한 작업으로. E2E로 작업(자식 포함)·고아 종료 확인.
- 보고서: `report/2026-12-02-windows-7-3-procs.md`

## v0.10 — 2026-12-02 (커밋 예정)
- 7-2 후속: **Docker Desktop(WSL2) 포트 실측** — 이 PC에 WSL 3.0.5(가상 머신 플랫폼 활성화, 재부팅)와 Docker Desktop 29.10.1 설치(사용자 결정). nginx 테스트 컨테이너 2개(전체/loopback 바인드)로 컨테이너 이름·이미지·BIND 표시, `ports kill <포트>` → `docker stop` 확인 후 컨테이너·이미지 삭제.
- 발견: 호스트 포트는 `com.docker.backend.exe`가 점유하고, `wslrelay.exe`가 loopback을 따로 중계한다(D17-1).
- 수정: 명령줄에 프로그램 이름이 없는 프로세스(wslrelay `--mode 1 …`)의 요약에 실행 파일 이름 보충(Windows만).
- 수정: PATH에 docker가 없을 때(설치 전부터 열린 터미널) 컨테이너가 사라지고 종료도 실패하던 문제 → Docker Desktop 기본 위치 사용(`dockerExe()`).
- 보고서: `report/2026-12-02-windows-docker.md`

## v0.09 — 2026-12-01 (커밋 예정)
- Phase 7-2 완료: **Windows에서 포트 모드 동작** (`shadow ports`, `ports kill`, TUI 3번 탭).
- 소켓 `GetExtendedTcpTable`, 프로세스 정보 Toolhelp32 + PEB(명령줄·작업 디렉터리) + 작업 집합 메모리 + 시작 시각.
- 분류 규칙 Windows판(시스템 폴더·보호 프로세스 → system, Program Files·AppData → app, 홈 → dev), 경로·이름 대소문자 무시, Windows 명령줄 따옴표 파서.
- 종료는 `TerminateProcess` 즉시 종료 (사용자 결정). 도움말에 "Windows는 항상 즉시 종료" 표기.
- `golang.org/x/sys`를 직접 의존성으로 (원래 간접 의존성).
- `proc.go`를 OS 무관 파서 + `proc_unix.go`(ps/lsof)로 분리, ports의 lsof 호출을 `collect_unix.go`로.
- 실측: 이 PC 기본 화면에 python 개발 서버 2개만 표시 — 앞서 GPU 4.2GB를 쓰던 프로세스는 `AI_Streamer/services/tts`의 TTS 서버(`server.py --model Qwen/Qwen3-TTS…`)로 확인.
- 보고서: `report/2026-12-01-windows-7-2-ports.md`

## v0.08 — 2026-12-01 (커밋 예정)
- Phase 7(Windows 지원) 시작, 7-1 기반 완료 — 브랜치 `feat/windows`. 사용자 결정: Windows 지원, 패키지 범위(winget·scoop·chocolatey·VS/NuGet), 배포 방식은 나중에.
- Windows 빌드 통과: 종료 신호(`proc/signal_*`), 디스크 스캐너 stat(`du/stat_*`), 모델 파일 식별자(`models/fileid_*`, NTFS 볼륨+파일 인덱스)를 OS별 파일로 분리. ports·procs의 `syscall.Kill`을 `proc.Terminate/Kill/Alive`로 교체.
- `internal/platform`: 미이식 모드는 CLI·TUI에서 안내. 현재 Windows에서 4개 모드 모두 미지원 표시.
- 버그 수정: `ports.ResolveProject`가 Windows 루트(`\`)에서 무한 루프 — Windows 테스트가 10분간 멈추며 발견.
- `.gitattributes`(LF 고정): Windows `autocrlf=true` 체크아웃이 모든 파일을 CRLF로 바꿔 gofmt 검사가 실패하던 문제. CI에 windows-latest 추가.
- macOS 전제 테스트 9개는 Windows에서 skip(이식 단계 표기), 심링크 테스트는 생성 실패 시 skip.
- 이 PC에 Go 1.27.4 설치(winget).
- 보고서: `report/2026-12-01-windows-7-1-foundation.md`

## v0.07 — 2026-12-01 (커밋 예정)
- `shadow update [--check]`: 최신 릴리스 확인 → Homebrew 설치면 `brew update` + `brew upgrade --cask myshadowassassin` 실행, go install/소스 빌드는 방법 안내. 도움말·README 반영.
- 발단: 0.6.0 배포 후에도 터미널의 shadow가 0.5.0(로컬 brew tap 사본이 오래됨)이라 도움말에 procs가 없어 보였음 — 소스 도움말 문제가 아니었음.
- 규칙 변경(CLAUDE.md): 커밋은 두 자리 `vX.XX`, 릴리스 태그는 변경 성격에 따른 세 자리 semver(수정 → 패치, 기능 → 마이너). 다음 릴리스 제안: 새 기능이므로 `v0.7.0`.
- 보고서: `report/2026-12-01-update-command.md`

## v0.06 — 2026-12-01 (커밋 예정)
- 첫 릴리스(v0.5.0) 실패 대응: GitHub Release 업로드는 성공, tap 갱신 단계에서 실패(tap 저장소가 빈 상태) → 재실행 시 `422 already_exists`.
- `.goreleaser.yaml`에 `release.replace_existing_artifacts: true` (재실행 안전).
- GitHub Actions 메이저 업그레이드: checkout@v7, setup-go@v7, goreleaser-action@v7 (Node 20 deprecated 경고).
- 새 모드 2 `shadow procs`: 개발 중에 실행한 프로세스(포트 없는 것 포함)를 작업 단위로 — 상태(정지됨·고아 등), 시작한 곳, 프로젝트, CPU·메모리·포트. `procs kill <PID>`(SIGTERM+SIGCONT).
- 모드 번호·TUI 탭 순서 변경: 1 패키지 · 2 프로세스 · 3 포트 · 4 모델 (사용자 요청). `shadow tui procs`, 도움말 순서도 동일.
- 포트 분류 보강: `~/.lmstudio/`, `~/Library/Application Support/` 아래 런타임은 앱 도구로 분류.
- 보고서: `report/2026-12-01-procs.md`

## v0.05 — 2026-12-01 (커밋 예정)
- Phase 5(배포) 로컬 준비 완료: 모듈 경로를 `github.com/2shoneycom/myShadowAssassin`로 변경, MIT LICENSE, README.
- GoReleaser 설정(유니버설 바이너리, Homebrew cask `myshadowassassin`, quarantine 제거 install_steps), GitHub Actions(ci, release).
- 버전 주입(`shadow version`: 버전·커밋·날짜), Makefile `install`/`release-check`.
- 검증: 스냅샷 빌드 → 생성 cask를 임시 로컬 tap으로 실제 설치·실행 후 제거. 유니버설 바이너리 이름 버그(설치 실패 원인) 사전 발견·수정.
- 로컬에 goreleaser 2.20.3 설치(brew).
- 남은 일(사용자): GitHub/tap 저장소 생성, PAT 시크릿, 태그 `v0.5.0` 푸시.
- 보고서: `report/2026-12-01-phase5-release.md`

## v0.04 — 2026-12-01 (커밋 예정)
- Phase 4 완료: `shadow`(터미널) / `shadow tui [탭]` — 포트·모델·패키지 3탭 TUI (Bubble Tea v2, Lip Gloss v2).
- 필터·정렬·새로고침, 선택 행 액션(포트 종료, 모델 언로드, 패키지 삭제·캐시 정리)은 항상 확인 창.
- 패키지 탭 드릴다운(요약 → 매니저 항목), 전체 목록, 하단 상세(경로·명령·삭제 방법·선행 단계 경고).
- 파이프 실행 시 기존 `ports` 텍스트 출력 유지.
- 보고서: `report/2026-12-01-phase4-tui.md`

## v0.03 — 2026-12-01 (커밋 예정)
- Phase 3 완료: `shadow pkg` — 11개 생태계 수집기, 매니저별 요약/상세/`--flat`, `pkg rm`, `pkg clean`, `--json`.
- `internal/du`: 병렬 용량 스캐너 (시스템 du 대비 2.4배, 하드링크 중복 제거, 마운트 경계 미횡단).
- 프로젝트 의존성 크기 캐시(`~/Library/Caches/shadow/sizes.json`, `--refresh`): 12초 → 4.6초.
- 실측 결과(이 머신): 115GB · 542개 항목. Docker 46GB, Xcode 38GB(실행 불가한 고아 시뮬레이터 1.6GB 포함), 프로젝트 의존성 20GB.
- `pkg rm docker <이미지>`: 이미지를 쓰는 컨테이너를 미리 찾아 실패 전에 안내, `--with-containers`로 멈춘 컨테이너 먼저 삭제(볼륨 유지). 실행 중 컨테이너가 쓰면 거부. (사용자 피드백: oracle-free 이미지 삭제가 docker 오류로 실패)
- `pkg rm`: 상세 목록에 ID 열 추가, `pkg rm <ID>...` 지원. 공백 있는 이름을 따옴표 없이 입력해도 합쳐서 매칭, 못 찾으면 후보 제안. 시뮬레이터 런타임 삭제(`simctl runtime delete <빌드>`) 지원 + 영향받는 시뮬레이터 수 경고. (사용자 피드백: `pkg rm xcode 시뮬레이터 iOS 18.5` 실패)
- ⚠ `xcrun simctl list` 1회 실행으로 CoreSimulator 구성요소가 설치됨 → 조회에서 simctl 사용 금지 (ARCHITECTURE D11, CLAUDE.md).
- 보고서: `report/2026-12-01-phase3-pkg.md`

## v0.02 — 2026-12-01 (커밋 예정)
- Phase 2 완료: `shadow models` — 실행 중 모델(Ollama/llama.cpp/LM Studio/MLX/vLLM + 모델 파일 연 프로세스)과 디스크 모델(Ollama/HF/LM Studio/llama.cpp 캐시), sha256·inode 기반 중복 탐지.
- `shadow models stop`: Ollama 언로드, LM Studio `lms unload`, 그 외 프로세스 종료. 이름이 여러 모델에 걸리면 진행 거부.
- ports: 홈 밖 디렉터리는 프로젝트로 표시하지 않음, 종료 대기 시 좀비 프로세스를 종료로 판정.
- LM Studio 실측 검증: 워커 프로세스 PID·메모리 연결, 서버 포트, 앱 기본 포함 모델(bundled-models) 스캔, `lms unload` 동작 확인.
- ports: Ollama 내부 러너(Ollama.app 안의 llama-server, 임의 포트)와 LM Studio 서버는 숨김으로 결정 (사용자 결정).
- 버그 수정: `ps`에 `-ww`가 없어 긴 명령줄이 잘리던 문제 (워커 감지 실패, 긴 경로 뒤 인자 누락 가능).
- 보고서: `report/2026-12-01-phase2-models.md`

## v0.01 — 2026-12-01 (커밋 예정)
- 프로젝트 문서 정리: PRD 신설, ARCHITECTURE 기술 스펙·설계 결정(D1~D4), DEV_PLAN Phase 0~5, CLAUDE.md 개발 컨벤션 추가.
- Go 1.27.4 설치(Homebrew), Go 모듈·Makefile·.gitignore 구성.
- Phase 1 완료: `shadow ports` (분류 필터, docker 포트 매핑, `--all`, `--json`), `shadow ports kill` (`--pid`, `-f`, `-y`).
- 단위 테스트: 분류 규칙, lsof/ps/docker 파서, 명령 요약, 프로젝트 판별, 표 폭 계산.
- 보고서: `report/2026-12-01-phase1-ports.md`
