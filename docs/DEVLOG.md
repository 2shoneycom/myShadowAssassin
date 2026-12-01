# DEVLOG.md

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
