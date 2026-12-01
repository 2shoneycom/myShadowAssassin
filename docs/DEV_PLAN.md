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
- ⏳ 후속: 디스크 모델 삭제(Ollama `ollama rm`, HF/LM Studio 폴더)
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
