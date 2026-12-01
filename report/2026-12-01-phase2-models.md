# 2026-12-01 — Phase 2: `shadow models` (v0.02 예정)

## 체크리스트
- [x] 머신 실측: Ollama/llama.cpp/LM Studio 설치 위치, HF hub 레이아웃, Ollama manifest 형식 확인
- [x] llama-server·`ollama serve`를 임시로 띄워 프로세스 구조·메모리·lsof 동작 실측
- [x] `internal/proc`: `ListAll`(전체 프로세스), `OpenFiles`(lsof 열린 파일) 추가
- [x] `internal/models/disk.go`: Ollama/HF/LM Studio/llama.cpp 캐시 스캔, 중복 탐지
- [x] `internal/models/running.go`: 명령줄·API·열린 파일 기반 실행 중 모델 감지
- [x] `internal/models/stop.go`: 언로드/종료, 이름 매칭
- [x] `cmd/shadow/models.go`: `models [-r|-d|--dup|--json]`, `models stop`
- [x] ports: 홈 밖 경로는 프로젝트 아님, 좀비 프로세스 = 종료로 판정
- [x] 다중 매칭 안전장치(`--all` 필요)
- [x] 단위 테스트 + 실제 머신 E2E, 테스트로 띄운 서버 전부 정리
- [x] 문서 갱신 (DEV_PLAN, ARCHITECTURE D5~D8, PRD, DEVLOG)

## 요약
**무엇을:** 모드 3. 지금 메모리에 올라간 로컬 모델이 무엇이고 누가(어느 프로젝트가) 띄웠는지, 디스크에 어떤 모델이 얼마나 있고 중복은 없는지 보여준다.

**어떻게 (실측으로 정한 것들):**
- Ollama의 실제 추론 프로세스는 `Ollama.app/.../llama-server --model ~/.ollama/models/blobs/sha256-…`. 그냥 두면 llama.cpp로 잘못 셀 수 있어서 경로로 구분하고 blob digest → manifest로 이름(`qwen3:1.7b`)을 복원.
- llama.cpp는 모델을 로드한 뒤 파일을 닫는다 → lsof로는 안 잡힘. 명령줄 인자가 주 신호.
- 메모리: RSS 752MB vs footprint 154MB(가중치 제외) → RSS 채택.
- Ollama layer digest == HF LFS sha256 → 해시 계산 없이 교차 중복 탐지.

## 검증 결과
실제 머신 (`shadow models`):
```
▶ 메모리에 올라간 모델
RUNTIME    MODEL                                               PID    MEM    PORT    CTX   UPTIME  UNLOAD  PROJECT
ollama     qwen3:1.7b                                          30080  1.5GB  :11434  4096  4m      5m 후   myShadowAssassin
llama.cpp  datalab-to/surya-ocr-2.5-gguf (surya-2.5-Q8_0.ggu…  30670  1.1GB  :57896  8192  24s     -       PDF_Summary_OCR/backend
...
▶ 디스크에 받아둔 모델
ollama       hf.co/unsloth/gemma-4-E2B-it-GGUF:UD-Q4_K_XL  gguf  4.6B Q4_K_M  3.9GB  = huggingface:unsloth/gemma-4-E2B-it-GGUF
huggingface  unsloth/gemma-4-E2B-it-GGUF                   gguf  UD-Q4_K_XL   3.9GB  = ollama:hf.co/unsloth/gemma-4-E2B-it-GGUF:UD-Q4_K_XL
...
  합계 42.9GB  (ollama 23.9GB · huggingface 10.5GB · lmstudio 8.5GB)
  중복 사본 3.0GB — 한 곳만 남기면 확보 가능
```
- 테스트로 띄운 것 외에 **PDF_Summary_OCR backend가 필요할 때 띄우는 llama-server(surya-ocr, bge-m3)** 를 실제로 잡아냄.
- 발견: `Qwen/Qwen3.8-27B`는 HF 캐시에 config만 있고 가중치가 없음(12MB). `multilingual-e5-small`은 미완료 다운로드 파일 보유.
- `models stop`: Ollama 언로드(서버 유지) → `/api/ps` 비워짐 확인, llama.cpp 프로세스 종료 확인, 취소/없는 모델 에러 확인.
- `go test ./...`, `go vet ./...` 통과. `shadow models` 전체 0.8초.

## ⚠ 개발 중 사고
`models stop bge-m3 -y` 테스트 때 이름 부분 일치로 내 테스트 서버뿐 아니라 **PDF_Summary_OCR backend(uvicorn)가 띄운 llama-server(pid 31089, 뜬 지 8초)** 에도 SIGTERM을 보냈다. 해당 프로세스는 종료됨(좀비 → 부모가 수거). backend는 요청 시 llama-server를 다시 띄우는 구조로 보이지만, 해당 기능이 정상인지 사용자 확인 필요.
- 대응: 이름이 여러 모델에 걸리면 `-y`여도 진행 거부 + 후보에 PID·프로젝트 표시(ARCHITECTURE D8). 좀비를 "아직 살아 있음"으로 오판하던 버그도 수정.

## 추가 작업: LM Studio 실측 (같은 날, 사용자가 LM Studio 실행)
- [x] `lms ps --json` 실제 출력 확인 → 테스트 픽스처로 사용
- [x] 앱 기본 포함 임베딩 모델(nomic-embed, 80MB)을 `lms load`로 잠깐 로드해 감지 확인 후 `shadow models stop nomic`으로 언로드 → 원상복구
- [x] 모델 워커(`embeddingworker.js`/`llmworker.js`) 프로세스에 PID·RSS 연결, `lms server status --json`으로 포트 표시
- [x] 디스크 스캔에 `~/.lmstudio/.internal/bundled-models` 추가 ("앱 기본 포함" 표시)
- [x] 버그: `ps`가 `-ww` 없이 긴 명령줄을 잘라 워커를 못 찾음 → 모든 ps 호출에 `-ww`

```
RUNTIME   MODEL                                 PID    MEM    PORT   CTX   UPTIME
lmstudio  text-embedding-nomic-embed-text-v1.5  32518  227MB  :1234  2048  1m
```
MEM 227MB는 워커 프로세스 RSS(node 런타임 포함), 모델 자체는 80MB(`sizeBytes`).

## 남은 이슈
- LM Studio의 LLM 워커 이름(`llmworker.js`)은 임베딩 워커 이름에서 유추한 것 — LLM 모델을 로드한 상태로는 아직 미확인.
- ~~LM Studio 서버(:1234) 표시 여부~~ → 숨김 유지로 결정.
- `gpt-oss:20b`처럼 Ollama metadata 캐시가 없는 모델은 DETAIL이 비어 있음 → GGUF 헤더 직접 읽기 예정.
- ~~ports 화면에서 Ollama 내부 러너가 `service`로 보임~~ → 숨김으로 결정, 반영 완료.
