# DEV_PLAN.md

상태 표기: ✅ 완료 · 🔄 진행 중 · ⏳ 예정

모드 번호(= TUI 탭 순서): 1 패키지 · 2 프로세스 · 3 포트 · 4 모델. Phase 번호는 개발한 순서.

## Phase 0 — 기반 ✅
- ✅ 문서 정리 (PRD, ARCHITECTURE, DEV_PLAN)
- ✅ Go 모듈, `cmd/shadow` 진입점, Makefile

## Phase 1 — 모드 3: `shadow ports` ✅
1. ✅ `lsof`로 LISTEN 소켓 수집 (IPv4/IPv6 중복 합치기)
2. ✅ `ps`/`lsof cwd`로 프로세스 정보 보강
3. ✅ "내가 띄운 것" 분류 규칙 (ARCHITECTURE D3)
4. ✅ Docker 컨테이너 포트 매핑
5. ✅ 표 출력 / `--json` / `--all`
6. ✅ `shadow ports kill <port>` (`--pid`, `--force`, `-y`)

## Phase 2 — 모드 4: `shadow models` ✅
1. ✅ Ollama: `/api/ps`(실행 중) + manifests 직접 파싱(설치됨, 서버 꺼져 있어도 동작)
2. ✅ llama.cpp: `llama-*` 프로세스의 `-m`/`-hf` 인자에서 모델 추출, Ollama 내부 러너와 구분
3. ✅ LM Studio: 디스크(`downloadsFolder`) 스캔, 실행 중이면 `lms ps --json` (앱이 꺼져 있으면 호출 안 함)
4. ✅ MLX / vLLM / SGLang 프로세스 감지 + 모델 파일을 열고 있는 개발 프로세스(lsof) 감지
5. ✅ 메모리 측정 방식 결정: 프로세스 RSS (ARCHITECTURE D6)
6. ✅ 디스크 모델 스캔(Ollama, HF hub, LM Studio, llama.cpp 캐시) + sha256/inode 기반 중복 탐지
7. ✅ `shadow models stop` (Ollama keep_alive=0 언로드, LM Studio `lms unload`, 그 외 프로세스 종료)
- ✅ LM Studio 실제 로드 상태 검증 (모델 워커 PID·메모리, 서버 포트, 앱 기본 포함 모델 스캔, `lms unload`)
- ⏳ 후속: Ollama metadata가 없는 모델(gpt-oss 등)은 GGUF 헤더를 직접 읽어 파라미터/양자화 표시
- ⏳ 후속: 홈 폴더 곳곳에 흩어진 `.gguf` 탐색 (Phase 3 디스크 스캐너 재사용)

## Phase 3 — 모드 1: `shadow pkg` ✅
1. ✅ 병렬 디스크 용량 스캐너 `internal/du` (하드링크 inode 중복 제거, 마운트 경계 미횡단, 할당 블록 기준)
2. ✅ 매니저별 수집기: npm(nvm/fnm/volta 버전별 전역)/pnpm/yarn/bun/deno, pip(인터프리터별 site-packages)/uv/pipx/conda/pyenv, brew(formula+cask 앱), go, gem, cargo/rustup
3. ✅ Xcode: DerivedData, Archives, DeviceSupport, 시뮬레이터 런타임·기기(런타임 없는 고아 기기 표시), 각종 캐시
4. ✅ Docker 이미지(고유 크기)/공유 레이어/컨테이너/볼륨/빌드 캐시, Maven/Gradle/Android/CocoaPods/SwiftPM/Playwright
5. ✅ 프로젝트별 의존성 폴더 탐색 (node_modules, venv, target, Pods, .next, .turbo, .gradle, .dart_tool) + 크기 캐시
6. ✅ `pkg rm`(매니저 공식 명령, 재생성 가능 폴더는 휴지통) / `pkg clean`(캐시 정리)
- ⏳ 후속: `getattrlistbulk`로 스캐너 가속 (현재 초당 약 15만 파일, 첫 실행 약 12초)
- ⏳ 후속: 오래된 프로젝트 의존성 필터 (`--older 90d`)
- ⏳ 후속: 흩어진 `.gguf` 탐색을 이 스캐너로 (Phase 2 후속)

## Phase 4 — TUI ✅
- ✅ Bubble Tea v2로 3개 탭(포트 / 모델 / 패키지), `shadow` 단독 실행 또는 `shadow tui [탭]`
- ✅ 이동·필터(`/`)·정렬 순환(`s`)·새로고침(`r`, 패키지 `R`=캐시 무시)·도움말(`?`)
- ✅ 선택 행 액션 + 확인 창: 포트 종료(`x`/`X`), 모델 언로드(`x`), 패키지 삭제(`x`)·캐시 정리(`c`)
- ✅ 패키지 탭 드릴다운(요약 → 항목), 전체 목록(`f`), 하단 상세 정보(경로·명령·삭제 방법)
- ⏳ 후속: 여러 행 선택(마크) 후 일괄 삭제
- ✅ 디스크 모델 삭제(`models rm <ID>`, TUI 디스크 보기 `x`) — v0.17 (D13)
- ⏳ 후속: 포트/모델 탭 자동 새로고침 주기

## Phase 5 — 배포 ✅
- ✅ 모듈 경로 `github.com/2shoneycom/myShadowAssassin`, MIT LICENSE, README
- ✅ 버전 주입(ldflags + VCS 정보 대체), `make install` / `make release-check`
- ✅ `.goreleaser.yaml`: macOS 유니버설 바이너리, tar.gz + checksums, Homebrew cask(`myshadowassassin`, quarantine 제거 install_steps)
- ✅ GitHub Actions: `ci.yml`(vet/test/gofmt), `release.yml`(태그 푸시 → GoReleaser)
- ✅ 로컬 검증: `goreleaser check`, 스냅샷 빌드, 생성된 cask를 임시 tap으로 실제 설치·실행·제거
- ✅ (사용자) GitHub 저장소·`homebrew-tap` 생성, PAT 시크릿 등록 — 절차는 `report/2026-12-01-phase5-release.md`
- ✅ 첫 릴리스 v0.5.0(재시도 끝에 성공), v0.6.0 배포 — `brew install 2shoneycom/tap/myshadowassassin` 동작
- ✅ `shadow update [--check]` (Homebrew 설치면 brew update && brew upgrade, 그 외는 방법 안내)
- ⏳ 후속: Apple 코드서명·공증 (Developer ID 필요)

## Phase 6 — 모드 2: `shadow procs` ✅
1. ✅ 내 프로세스 전체 수집 (`proc.ListUser`: 상태·TTY·CPU·작업 디렉터리)
2. ✅ 개발 프로세스 분류 (셸·에디터·git·에이전트 CLI·앱 내부 런타임·시스템 유틸리티 제외, `--all`)
3. ✅ 작업 묶기(래퍼 `sh -c` 통과), 상태(실행·백그라운드·정지됨·터미널 없음·고아), 시작한 곳, 프로젝트, 열린 포트
4. ✅ `shadow procs [--tree] [--all] [--json]`, `shadow procs kill <PID>` (SIGTERM+SIGCONT, `-f`)
5. ✅ TUI 2번 탭, 탭 순서 변경(1 패키지 · 2 프로세스 · 3 포트 · 4 모델)
- ⏳ 후속: 정지된 작업 재개(`fg` 대신 SIGCONT로 백그라운드 재개) 지원 여부 검토

## Phase 7 — Windows 지원 🔄
브랜치 `feat/windows`. 한 단계씩 검수 후 다음 단계로. 모드를 이식하면 `internal/platform`의 Windows 지원 목록에 추가하고, 해당 단계의 Windows skip 테스트를 다시 켠다. (ARCHITECTURE D17)

### 7-1 — 기반 ✅
- ✅ Windows 빌드 통과: OS별 파일 분리(`proc/signal_*`, `du/stat_*`, `models/fileid_*`)
- ✅ `internal/platform`: 미이식 모드는 CLI·TUI에서 "Windows에서 아직 지원하지 않습니다" 안내
- ✅ `.gitattributes`(LF 고정), CI에 windows-latest 추가
- ✅ 버그 수정: `ports.ResolveProject` 루트 경로 무한 루프

### 7-2 — 모드 3 포트 ✅
- ✅ LISTEN 소켓: `GetExtendedTcpTable`(TCP4/6, 소유 PID), 바이트 파서는 모든 OS에서 테스트
- ✅ 프로세스 정보(`proc.Lookup`): Toolhelp32(PID·부모·이름) + `QueryFullProcessImageName` + 작업 집합 메모리 + 시작 시각 + PEB(명령줄·작업 디렉터리)
- ✅ 분류 규칙 Windows판: `C:\Windows`·보호 프로세스 → system, `Program Files`·`ProgramData`·`AppData` → app, `%USERPROFILE%`(AppData 제외) → dev. 이름·경로 대소문자 무시 (D3, D17)
- ✅ 명령 요약: Windows 명령줄 따옴표 규칙 파서, venv `Scripts\`, `.exe` 제거
- ✅ 종료: `TerminateProcess` 즉시 종료 (사용자 결정 — Windows에는 SIGTERM이 없음)
- ✅ Docker Desktop(WSL2) 포트 매핑 실측 (2026-12-02): WSL 3.0.5 + Docker Desktop 29.10.1 설치(사용자 결정), nginx 테스트 컨테이너 2개로 표시·BIND·`docker stop` 확인 후 삭제. 호스트 포트 점유자는 `com.docker.backend.exe`(+ `wslrelay.exe`가 loopback 중계). D17-1
- ✅ 수정: 명령줄에 프로그램 이름이 없는 프로세스(wslrelay) 요약, PATH에 docker가 없을 때 Docker Desktop 기본 위치 사용(조회·종료 모두)
- ⏳ 후속: WSL 안에서 띄운 개발 서버(`wslrelay.exe`가 포트를 대신 점유) 표시 방법

### 7-3 — 모드 2 프로세스 ✅
- ✅ 내 프로세스 전체(`proc.ListUser`): 토큰 사용자 SID 일치, CPU는 500ms 샘플(1코어 기준 %), 부모 종료 여부(`ParentGone`, PID 재사용 포함)
- ✅ 상태 3가지(사용자 결정): 실행(터미널) = 조상에 셸 / 터미널 없음 / 고아 = 실행한 부모가 종료됨. 백그라운드·정지됨은 Windows에 없음
- ✅ 셸·래퍼 Windows판(cmd·powershell·pwsh, `cmd /d /s /c`), 콘솔 호스트(conhost·OpenConsole) 제외, 앱에 번들된 런타임 제외(`ports.BundledRuntime`)
- ✅ 시작한 곳: VS Code·Cursor·Windows Terminal·Claude Code·JetBrains·Visual Studio·탐색기, 시작 메뉴에서 연 셸은 셸 이름(PowerShell)
- ✅ 분류 보강(포트에도 적용): AppData 안 패키지 매니저 CLI 폴더(WinGet·Python·npm·pnpm·nvm)는 앱이 아님 → 홈 규칙(작업 폴더)으로 판정
- ✅ 확인 창의 종료 방식 문구를 OS별로(`proc.StopDesc`: Windows "즉시 종료")
- ✅ `proc.ListAll` Windows판 — 7-4에서 완료

### 7-4 — 모드 4 모델 ✅
- ✅ `proc.ListAll` Windows판, 명령줄 감지(llama-server·ollama runner·mlx·vllm)를 Windows 명령줄·경로(따옴표, 대소문자, `\`)에 맞춤
- ✅ Ollama Windows 설치 폴더(`AppData\Local\Programs\Ollama`) 인식, LM Studio Windows 경로(`\LM Studio\`, `~\.lmstudio\`)
- ✅ llama.cpp 캐시 기본 경로 `%LOCALAPPDATA%\llama.cpp` (Ollama·HF·LM Studio 경로는 macOS와 같음)
- ✅ 엔진 무관 감지(사용자 결정): 개발 프로세스 중 전용 GPU 메모리 256MB 이상(PDH `GPU Process Memory`) 또는 모델 파일 매핑(`VirtualQueryEx`+`GetMappedFileName`, lsof 대응) → 엔진은 로드된 DLL(PyTorch·llama.cpp·ONNX Runtime·CTranslate2·TensorFlow), 모델은 매핑 파일 → `--model` 계열 플래그
- ✅ 모든 실행 중 모델 행에 프로세스별 VRAM 표시(Windows)
- ✅ 수정: 디스크 합계 줄 빈 괄호 `합계 0B  ()` (모든 OS)
- ⏳ 후속: Ollama·LM Studio 실측 — 사용자 결정으로 설치하지 않음, 단위 테스트로만 확인
- ⏳ 후속: 표준 캐시 밖에 받은 모델(이 PC의 Qwen3-TTS) — "흩어진 모델 파일 탐색"(Phase 2·3 후속)과 함께

### 7-5 — 모드 1 패키지 🔄
두 단계로 나눔: 7-5a 기반(언어별 매니저까지, 패키지 모드 활성화) → 7-5b Windows 매니저.

#### 7-5a — 기반 ✅
- ✅ `du` Windows: 디렉터리 목록의 메타데이터 사용(`ReadDir`, 파일별 시스템 콜 없음 → 초당 약 6만 → 28~83만 파일), 4KiB 클러스터 올림, 클라우드 자리표시자 0, 압축·sparse는 실제 할당량
- ✅ 휴지통(사용자 결정): Windows 휴지통(`SHFileOperation` + 영구 삭제될 상황엔 경고 창), macOS `~/.Trash`는 `trash_unix.go`로
- ✅ 수집기 목록 OS별: Windows는 brew·Xcode·CocoaPods 제외(빌드 태그), 도움말·안내 문구의 대상 목록도 OS별
- ✅ node Windows판(설치판·nvm-windows·fnm·volta, `%APPDATA%\npm` 전역, `%LOCALAPPDATA%` 캐시), python Windows판(python.org·uv·pyenv-win·conda, `Lib\site-packages`, `pip --user`), 공통 부분(`interpItems`, `pythonToolItems`) 분리
- ✅ go·rust·java·ruby 기본 경로 OS별, `.exe` 이름 처리, Docker WSL 디스크 경로
- ✅ pkgs의 docker 호출이 ports `DockerExe()` 공유(조회·삭제 모두), 크기 캐시는 원래 `os.UserCacheDir`(= `%LOCALAPPDATA%`)라 변경 없음
- ✅ 프로젝트 탐색: 홈의 AppData·scoop 제외, 정션 미진입
- ⏳ 후속: 하드링크 검출(pnpm store) — 파일마다 열어야 해서 보류, 이중 계산 가능(D17-4)
- ⏳ 후속: 휴지통에 못 들어가는 크기일 때의 경고 창 흐름 실측

#### 7-5b — Windows 매니저 ⏳
- ⏳ winget(사용자 결정 범위): 포터블 패키지(`WinGet\Packages`) + 다운로드 캐시, `winget uninstall --id`. 설치 프로그램(MSI/EXE)으로 깐 앱은 제외, `winget list` 호출 안 함(D11)
- ⏳ scoop: `~\scoop\apps`, 캐시, `scoop uninstall`·`scoop cache rm`
- ⏳ chocolatey: `C:\ProgramData\chocolatey\lib`, 관리자 권한 필요 표시
- ⏳ Visual Studio·Windows SDK·.NET SDK(목록·크기, 삭제는 설치 관리자 안내), NuGet 캐시(`dotnet nuget locals all --clear`)

### 7-6 — 배포 🔄
사용자 결정: Scoop 버킷, 7-5b 전에 먼저 릴리스, feat/windows → main은 PR로 CI(macOS·Windows) 확인 후 병합.
- ✅ GoReleaser: `shadow-windows` 빌드(amd64·arm64) → zip, `scoops` → `2shoneycom/scoop-bucket`, 채널별 `ids` 분리, release.yml에 `SCOOP_BUCKET_GITHUB_TOKEN`
- ✅ `shadow update`: Scoop 설치 감지 → `scoop update myshadowassassin`, 그 외 Windows는 Scoop 설치 안내
- ✅ 로컬 검증: goreleaser 2.20.3(winget) `check` + 스냅샷 빌드(zip·tar.gz·cask·scoop 매니페스트)
- ✅ (사용자) `SCOOP_BUCKET_GITHUB_TOKEN` 시크릿 등록. ⏳ `2shoneycom/scoop-bucket`에 커밋 1개 이상 있는지 확인(빈 저장소면 v0.5.0 tap 때처럼 실패)
- ✅ PR CI 1차: macOS 통과, Windows `TestDetect` 실패 → 수정(Caskroom 경로를 `/`로 정규화)
- ✅ (사용자) `git merge origin/main` → README에 Windows 설치·차이점 추가
- ⏳ (사용자) 커밋·push → PR CI 통과 → main 병합
- ⏳ (사용자) 태그 `v0.8.0` 푸시 → 릴리스 → `scoop install`로 실제 설치·`shadow update` 확인
