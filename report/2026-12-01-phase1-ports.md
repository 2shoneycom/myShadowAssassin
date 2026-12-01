# 2026-12-01 — Phase 0~1: 문서 정리 + `shadow ports` (v0.01 예정)

## 체크리스트
- [x] PRD.md 신설 (세 모드 요구사항, 기존 도구 한계, 비목표)
- [x] ARCHITECTURE.md 기술 스펙 + 설계 결정 D1~D4
- [x] DEV_PLAN.md Phase 0~5 로드맵
- [x] CLAUDE.md에 개발 컨벤션 추가
- [x] Go 1.27.4 설치 (`brew install go`)
- [x] `internal/proc`: ps/lsof 기반 프로세스 정보 (exe, args, cwd, RSS, 실행시간)
- [x] `internal/ports`: LISTEN 소켓 수집·분류·docker 매핑·종료
- [x] `internal/ui`: 표 렌더러(한글 폭 처리), 용량/시간 포맷
- [x] `cmd/shadow`: `ports`, `ports kill`, `version`, `help`
- [x] 단위 테스트 + 실제 머신 E2E 검증

## 요약
**무엇을:** 모드 2(서버·포트)를 먼저 구현. LISTEN 중인 TCP 포트 중 "개발하다 내가 띄운 것"만 기본으로 보여주고, 포트 번호로 종료할 수 있다.

**왜 모드 2부터:** 데이터 소스가 단순(`lsof`/`ps`)하고 바로 체감되는 기능. 프로세스 정보 수집(`internal/proc`)은 모드 3(실행 중 모델 감지)에서 그대로 재사용한다.

**어떻게:**
- `lsof -F` 머신 포맷 → `ps`로 실행파일·인자·RSS·실행시간 → `lsof -d cwd`로 작업 디렉터리. PID를 모아 명령당 1회씩만 호출 (전체 0.5초 내외).
- 분류는 실행파일 경로 + cwd 기반 규칙 8단계 (ARCHITECTURE D3). 에디터 확장(VS Code의 claude, pylance 등)은 cwd가 프로젝트여도 `tool`로 숨김.
- Docker Desktop 백엔드가 잡은 포트는 `docker ps`의 포트 매핑으로 컨테이너 이름·이미지·compose 디렉터리로 치환.

## 검증 결과
실제 머신에서 LISTEN 30개 중 기본 화면에 3개만 표시:
```
PORT   PID    KIND    PROJECT                   COMMAND                                  UPTIME    MEM     BIND
:3000  18913  dev     PDF_Summary_OCR/frontend  node vite                                26m       13.8MB  local
:5434  -      docker  pdfbrief-db               docker pgvector/pgvector:pg16            30 hours  -       local
:8000  18850  dev     PDF_Summary_OCR/backend   python uvicorn app.main:app --port 8000  26m       8.0MB   local

시스템·앱·에디터 포트 27개 숨김 (--all 로 모두 보기)
```
- 숨겨진 것: ControlCenter(AirPlay 5000/7000), rapportd, VS Code Helper, Claude Code 확장, Discord, Notion, 은행 보안 프로그램(veraport/delfino/astx), syncthing.
- `ports kill`: 임시 `python3 -m http.server 48123` 띄워 확인 프롬프트 취소 → `-y` 종료 → 포트 해제 → 없는 포트 에러(exit 1)까지 확인.
- `go test ./...`, `go vet ./...` 통과.

## 발견한 이슈 / 메모
- macOS `ps -p`는 99999 초과 PID가 섞이면 전체를 거부 → 조회 전 필터링으로 해결.
- `docker stop` 경로(컨테이너 포트 종료)는 실제 실행해 보지 않았다 (사용 중인 pdfbrief-db를 멈추지 않기 위해). 파싱·대상 선택까지만 검증.
- 분류 규칙은 휴리스틱이라 오분류가 있을 수 있음. 예: 홈 밖의 brew 서비스 중 서비스 이름 목록에 없는 것은 `other`로 숨겨진다. 필요하면 사용자 설정 파일(허용/차단 목록) 도입 검토.

## 다음
Phase 2 — `shadow models` (Ollama / llama.cpp / LM Studio / MLX).
