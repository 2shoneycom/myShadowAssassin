# DEV_PLAN.md

상태 표기: ✅ 완료 · 🔄 진행 중 · ⏳ 예정

## Phase 0 — 기반 ✅
- ✅ 문서 정리 (PRD, ARCHITECTURE, DEV_PLAN)
- ✅ Go 모듈, `cmd/shadow` 진입점, Makefile

## Phase 1 — 모드 2: `shadow ports` ✅
1. ✅ `lsof`로 LISTEN 소켓 수집 (IPv4/IPv6 중복 합치기)
2. ✅ `ps`/`lsof cwd`로 프로세스 정보 보강
3. ✅ "내가 띄운 것" 분류 규칙 (ARCHITECTURE D3)
4. ✅ Docker 컨테이너 포트 매핑
5. ✅ 표 출력 / `--json` / `--all`
6. ✅ `shadow ports kill <port>` (`--pid`, `--force`, `-y`)

## Phase 2 — 모드 3: `shadow models` ⏳
1. ⏳ Ollama: `/api/ps`(실행 중), `/api/tags`(설치됨)
2. ⏳ llama.cpp: `llama-server`/`llama-cli` 프로세스의 `-m` 인자에서 모델 경로 추출
3. ⏳ LM Studio: `lms ps`, `:1234/v1/models`
4. ⏳ MLX / HF transformers python 프로세스 감지
5. ⏳ 실제 메모리 사용량(`phys_footprint`) 측정 방법 결정
6. ⏳ 디스크 모델 파일 스캔(`~/.ollama`, `~/.cache/huggingface`, `~/.lmstudio`, `*.gguf`) + 중복 탐지

## Phase 3 — 모드 1: `shadow pkg` ⏳
1. ⏳ 병렬 디스크 용량 스캐너 (하드링크 inode 중복 제거, 결과 캐시)
2. ⏳ 매니저별 수집기: npm/pnpm/yarn, pip/pipx/uv/conda, brew, cargo/go/gem
3. ⏳ Xcode: DerivedData, Archives, DeviceSupport, 시뮬레이터 런타임
4. ⏳ Docker 이미지/볼륨, Gradle/Maven/CocoaPods 캐시
5. ⏳ 프로젝트별 `node_modules`/`.venv` 탐색
6. ⏳ 매니저 공식 명령을 통한 삭제

## Phase 4 — TUI ⏳
- ⏳ Bubble Tea로 3개 탭(pkg / ports / models), 정렬·필터·삭제/종료 키 바인딩

## Phase 5 — 배포 ⏳
- ⏳ goreleaser, Homebrew tap
