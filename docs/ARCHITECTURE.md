# ARCHITECTURE.md

## 기술 스펙

| 항목 | 내용 |
|---|---|
| 언어 | Go 1.27 (Homebrew 설치) |
| 대상 OS | macOS (darwin/arm64 우선) |
| 배포 형태 | 단일 바이너리 `shadow` |
| 외부 의존성 | 현재 표준 라이브러리만 사용. TUI 단계(Phase 4)에서 Bubble Tea 도입 예정 |
| 데이터 수집 | OS 명령(`lsof`, `ps`, `docker`) 호출 후 파싱. cgo 미사용 |
| 빌드 | `make build` → `bin/shadow` / 테스트 `make test` |

## 디렉터리 구조

```
cmd/shadow/        CLI 진입점, 서브커맨드 분기
internal/proc/     ps/lsof 기반 프로세스 정보(실행파일, 인자, cwd, RSS, 실행시간)
internal/ports/    모드 2: LISTEN 소켓 수집, 분류, docker 매핑, 종료
internal/models/   모드 3: 실행 중 모델 감지(running.go), 디스크 모델 스캔·중복(disk.go), 언로드(stop.go)
internal/ui/       표 렌더링(동아시아 문자 폭 처리), 색상, 사람이 읽는 포맷(용량·시간)
docs/              프로젝트 문서
report/            작업 보고서
```

## 설계 결정

### D1. 언어: Go
- 단일 바이너리 배포, 고루틴 기반 병렬 디스크 스캔(모드 1 용량 측정)에 유리.
- Python은 대량 파일 stat에서 느리고, Rust는 개발 속도 대비 이점이 작다고 판단.

### D2. 수집은 OS 명령 호출로 (cgo 없음)
- `lsof -nP -iTCP -sTCP:LISTEN -F pcn` : 리스닝 소켓 (머신 파싱용 `-F` 포맷).
- `ps -o pid=,ppid=,rss=,etime=,comm=` / `ps -o pid=,args=` : 프로세스 정보. 여러 PID를 한 번에 조회.
- `lsof -a -d cwd -p <pids> -Fpn` : 작업 디렉터리.
- `docker ps --format '{{json .}}'` : 컨테이너 포트 매핑. docker가 없거나 데몬이 꺼져 있으면 조용히 생략.
- 메모리 정밀 측정(`phys_footprint`)이 필요해지면(모드 3) 그때 cgo/libproc 도입을 재검토.

### D3. 모드 2 "내가 띄운 것" 분류 규칙 (`internal/ports/classify.go`)
실행 파일 경로(exe), 인자, cwd로 다음 순서대로 판정한다. 처음 맞는 규칙이 이긴다.

| 순서 | Kind | 조건 | 기본 표시 |
|---|---|---|---|
| 1 | `docker` | Docker/OrbStack 백엔드 프로세스 → 컨테이너 포트로 치환 | 컨테이너에 매핑된 포트만 표시 |
| 2 | `tool` | 에디터 확장 경로(`~/.vscode/extensions`, `.cursor` 등) | 숨김 |
| 2.5 | `app` | AI 앱 내부 러너(`Ollama.app/Contents/` 안의 llama-server 등) | 숨김 |
| 3 | `service` | DB·인프라·AI 서버 이름(postgres, redis-server, ollama, llama-server …) | 표시 |
| 4 | `dev` | 런타임 이름(node, python*, bun, deno, ruby, java …) 또는 `go run` 임시 바이너리 | 표시 |
| 5 | `app` | `.app/Contents/` 안의 실행 파일 | 숨김 |
| 6 | `system` | `/System`, `/usr/libexec`, `/usr/sbin`, `/sbin` | 숨김 |
| 7 | `dev` | exe 또는 cwd가 홈 디렉터리 하위(단 `~/Library` 제외) | 표시 |
| 8 | `other` | 그 외 (예: brew 서비스 syncthing) | 숨김 |

`--all` 플래그는 모든 Kind를 표시한다.

- 같은 PID·포트의 IPv4/IPv6 소켓은 한 행으로 합치고 BIND 열에 `local`(루프백만) / `all`(전 인터페이스 노출)로 요약한다.
- PROJECT 열은 cwd에서 위로 올라가며 찾은 git 루트 이름 + 하위 경로(`repo/apps/web`)로 표기한다. 홈에서 멈춘다. 홈 밖(`$TMPDIR` 등)과 `~/Library`는 프로젝트로 보지 않는다.
- Docker 행에서는 호스트 쪽 프로세스(Docker VM 백엔드)의 PID·메모리·실행시간이 의미가 없으므로 비우고, 컨테이너 상태를 보여준다.
- macOS `ps`는 99999를 넘는 PID가 하나라도 섞이면 전체를 거부하므로 조회 전에 범위를 걸러낸다.
- `ps`는 `-ww` 없이 호출하면 긴 명령줄을 잘라낸다(LM Studio 워커는 1천 자 이상). 항상 `-ww`를 붙인다. 줄바꿈은 `\012`로 이스케이프되어 한 줄로 나온다.

### D4. 종료 동작
- 대상 지정: 기본은 포트 번호, `--pid`면 PID.
- 일반 프로세스: SIGTERM → 최대 3초 대기 → 살아 있으면 `--force`일 때만 SIGKILL.
- Docker 컨테이너 포트: `docker stop <name>`.
- 항상 대상을 보여주고 확인 프롬프트를 거친다 (`-y`로 생략).
- 좀비(종료됐지만 부모가 아직 수거 안 함) 상태는 종료된 것으로 본다 — `kill(pid,0)`은 좀비에도 성공하므로 `ps stat`으로 확인.

### D5. 모드 3 실행 중 모델 감지
세 가지 신호를 합친다.
1. **명령줄**: `ps -axo args` 전체를 한 번 읽어 `llama-*`, `ollama runner`, `mlx_lm`/`mlx_vlm`, `vllm`/`sglang` 패턴을 인식하고 `-m/--model`, `-hf`, `--port`, `-c` 인자를 추출한다.
   - Ollama는 내부적으로 `Ollama.app/.../llama-server --model ~/.ollama/models/blobs/sha256-…`를 띄운다. 실행 파일 경로나 모델 경로가 Ollama 쪽이면 llama.cpp가 아니라 `ollama`로 분류하고, blob digest를 manifest와 대조해 `qwen3:1.7b` 같은 이름으로 바꾼다.
   - MLX는 `python -m mlx_lm.server`처럼 `-m`이 파이썬 모듈 플래그이므로 `--model`만 본다.
2. **런타임 API**: Ollama `/api/ps`(VRAM, keep_alive 만료 시각, 컨텍스트). LM Studio는 앱/데몬 프로세스가 이미 떠 있을 때만 `lms ps --json` 호출 — 꺼져 있는데 호출하면 데몬을 깨울 수 있어서.
   - LM Studio는 모델을 `~/.lmstudio/.internal/utils/node … lib/llmworker.js | embeddingworker.js` 워커 프로세스에 올린다. `lms ps`의 `type`(llm/embedding)으로 워커를 찾아 PID·RSS를 붙이되, 같은 종류 모델이 여러 개면 메모리를 나눌 수 없으므로 붙이지 않고 `sizeBytes`만 표시.
   - 서버 포트는 `lms server status --json`(`{"running":true,"port":1234}`).
   - 디스크: `downloadsFolder` + 앱 기본 포함 모델 `~/.lmstudio/.internal/bundled-models`.
3. **열린 파일**: `lsof -u <uid>`(전체 0.3초)에서 `.gguf`/`.safetensors`/Ollama blob을 연 프로세스 중 개발 프로세스(ports.Classify가 dev/service/other)를 잡는다. 단, llama.cpp는 로드 후 파일 핸들을 닫으므로 이 신호로는 안 잡힌다(그래서 1번이 주 신호).

### D6. 모델 메모리 = RSS
llama-server(bge-m3 Q8, 605MB 파일)로 실측: RSS 752MB, `footprint`/`vmmap` physical footprint 154MB.
footprint는 파일 매핑된 가중치(clean 페이지)를 빼므로 "모델이 차지한 메모리"를 과소 표시한다 → RSS 사용. Ollama는 API의 `size_vram`과 RSS 중 큰 값.

### D7. 디스크 모델 중복 판정
- 저장소 레이아웃에서 sha256을 공짜로 얻는다: Ollama blob 파일명(`sha256-<hex>`), HF hub `models--*/blobs/<etag>`(LFS 파일은 etag = sha256). **Ollama digest와 HF LFS sha256은 같은 값**이라 해시 재계산 없이 교차 비교 가능.
- HF hub는 신형 공유 blob 레이아웃(`hub/blobs/xx/<hash>` ← `models--*/blobs/<etag>` 심링크)도 있으므로 심링크를 끝까지 따라가 크기·inode를 얻는다.
- 해시를 모르는 파일(LM Studio)은 같은 크기의 해시 파일이 있으면 "≈ 크기 일치"로 표시.
- 같은 inode(하드링크/심링크)는 사본이 아니다. 내용 키가 같고 inode가 다른 것만 중복, 50MB 미만 파일은 무시.
- 합계는 inode 기준으로 한 번만 센다.

### D8. 언로드 안전장치
- 이름 일부로 지정했을 때 여러 모델이 걸리면 `-y`가 있어도 진행하지 않고 후보를 보여준다(`--all` 또는 PID 지정 필요). 다른 프로젝트가 띄운 같은 모델까지 종료하는 사고를 막기 위함 (v0.02 개발 중 실제 발생).
- Ollama는 프로세스를 죽이지 않고 `keep_alive: 0`으로 언로드(서버 유지).
