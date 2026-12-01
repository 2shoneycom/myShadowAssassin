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
| 3 | `service` | DB·인프라·AI 서버 이름(postgres, redis-server, ollama, llama-server …) | 표시 |
| 4 | `dev` | 런타임 이름(node, python*, bun, deno, ruby, java …) 또는 `go run` 임시 바이너리 | 표시 |
| 5 | `app` | `.app/Contents/` 안의 실행 파일 | 숨김 |
| 6 | `system` | `/System`, `/usr/libexec`, `/usr/sbin`, `/sbin` | 숨김 |
| 7 | `dev` | exe 또는 cwd가 홈 디렉터리 하위(단 `~/Library` 제외) | 표시 |
| 8 | `other` | 그 외 (예: brew 서비스 syncthing) | 숨김 |

`--all` 플래그는 모든 Kind를 표시한다.

- 같은 PID·포트의 IPv4/IPv6 소켓은 한 행으로 합치고 BIND 열에 `local`(루프백만) / `all`(전 인터페이스 노출)로 요약한다.
- PROJECT 열은 cwd에서 위로 올라가며 찾은 git 루트 이름 + 하위 경로(`repo/apps/web`)로 표기한다. 홈에서 멈춘다.
- Docker 행에서는 호스트 쪽 프로세스(Docker VM 백엔드)의 PID·메모리·실행시간이 의미가 없으므로 비우고, 컨테이너 상태를 보여준다.
- macOS `ps`는 99999를 넘는 PID가 하나라도 섞이면 전체를 거부하므로 조회 전에 범위를 걸러낸다.

### D4. 종료 동작
- 대상 지정: 기본은 포트 번호, `--pid`면 PID.
- 일반 프로세스: SIGTERM → 최대 3초 대기 → 살아 있으면 `--force`일 때만 SIGKILL.
- Docker 컨테이너 포트: `docker stop <name>`.
- 항상 대상을 보여주고 확인 프롬프트를 거친다 (`-y`로 생략).
