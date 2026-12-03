# ARCHITECTURE.md

## 기술 스펙

| 항목 | 내용 |
|---|---|
| 언어 | Go 1.27 (Homebrew 설치) |
| 대상 OS | macOS (darwin/arm64 우선). Windows는 모드별 이식 중 (D17) |
| 배포 형태 | macOS: 단일 유니버설 바이너리 `shadow` (arm64+amd64) — Homebrew tap `2shoneycom/tap/myshadowassassin` / Windows: amd64·arm64 zip — Scoop 버킷 `2shoneycom/scoop-bucket` |
| 모듈 경로 | `github.com/2shoneycom/myShadowAssassin` |
| 릴리스 | GoReleaser v2 (`.goreleaser.yaml`) + GitHub Actions (`.github/workflows/release.yml`, `ci.yml`) |
| 라이선스 | MIT |
| 외부 의존성 | TUI: `charm.land/bubbletea/v2` v2.2.0, `charm.land/lipgloss/v2` v2.1.1. Windows API: `golang.org/x/sys` v0.47.0 (Go 팀 패키지, 원래 간접 의존성 → v0.09에서 직접 의존성). 그 외 표준 라이브러리만 |
| 데이터 수집 | macOS: OS 명령(`lsof`, `ps`, `docker`) 호출 후 파싱. Windows: Win32 API(표준 `syscall`, 필요 시 `golang.org/x/sys/windows`). cgo 미사용 |
| 빌드 | `make build` → `bin/shadow` / 테스트 `make test` / 설치 `make install` / 릴리스 리허설 `make release-check` |
| 줄바꿈 | `.gitattributes`로 모든 텍스트 파일 LF 고정 (Windows `core.autocrlf=true`에서도 gofmt 통과) |

## 디렉터리 구조

```
cmd/shadow/        CLI 진입점, 서브커맨드 분기
internal/proc/     ps/lsof 기반 프로세스 정보(실행파일, 인자, cwd, RSS, 실행시간), 종료 신호(signal_*.go)
internal/platform/ 모드별 OS 지원 여부 (Windows 이식 진행 상황)
internal/ports/    모드 3: LISTEN 소켓 수집, 분류, docker 매핑, 종료
internal/du/       병렬 디스크 용량 스캐너 (하드링크 중복 제거, 마운트 미횡단)
internal/pkgs/     모드 1: 생태계별 수집기(node/python/brew/langs/xcode/docker/projects), 크기 캐시, 삭제
internal/procs/    모드 2: 내가 실행한 개발 프로세스 — 분류, 작업 묶기, 상태·실행 출처, 종료
internal/models/   모드 4: 실행 중 모델 감지(running.go), 디스크 모델 스캔·중복(disk.go), 언로드(stop.go)
internal/tui/      대화형 화면 (Bubble Tea): 탭·목록(table.go)·행/액션(views.go)·스타일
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
- 메모리 정밀 측정(`phys_footprint`)이 필요해지면(모드 4) 그때 cgo/libproc 도입을 재검토.

### D3. 모드 3(포트) "내가 띄운 것" 분류 규칙 (`internal/ports/classify.go`)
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

### D5. 모드 4 실행 중 모델 감지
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

### D9. 디스크 용량 측정 (`internal/du`)
- 할당 블록(`st_blocks*512`) 기준 = 지웠을 때 실제로 확보되는 양. Docker.raw(논리 1TB, 실제 46GB) 같은 sparse 파일도 정확.
- 심링크는 따라가지 않고, 다른 파일시스템(`st_dev` 변경)으로 넘어가지 않는다. 예: `/Library/Developer/CoreSimulator/Volumes/*`는 런타임 dmg를 마운트한 지점이라 그대로 세면 이중 계산(34G로 보임 → 실제 dmg는 6.7G).
- 하드링크(nlink>1)는 스캐너 단위 inode 집합으로 한 번만 센다. pnpm store ↔ 프로젝트 node_modules.
- 실측: 동시성 4~64 모두 7.6초(파일 114만 개) → 메타데이터 처리량이 병목(초당 약 15만 파일). 시스템 `du`는 같은 대상에 17.8초.
- APFS 클론(복제 파일)은 구분할 방법이 없어 각각 센다.

### D10. 측정 우선순위로 중첩 경로 처리
항목마다 priority를 두고 낮은 것부터 하나의 스캐너로 잰다. 스캐너는 이미 잰 경로를 기억해 상위 폴더 순회 때 건너뛰고(하드링크는 inode로 추가 제거), 따라서:
- 0: 패키지·캐시 (npm 전역 패키지, pip 패키지의 개별 경로, pnpm store…)
- 1: 그것들을 품은 런타임 (node 버전 폴더, python 설치 폴더) → 런타임 크기 = 패키지를 뺀 본체
- 2: 프로젝트 의존성 폴더 → pnpm store와 하드링크된 부분이 빠져 "지우면 실제로 확보되는 양"
- 합계가 디스크 실사용량과 일치하도록 하는 장치. (v0.03 개발 중 런타임이 패키지를 이중 계산하던 버그를 이 방식으로 수정)

### D11. 조회는 부작용 없는 방법만
- `xcrun simctl list`를 실행했더니 CoreSimulator 구성요소 설치("Install Started … Install Succeeded")와 서비스 교체가 일어났다(2026-12-01, 이 머신). → 목록 조회에 simctl 금지. `images.plist`(plutil -p), `device.plist`(plutil -extract), `/System/Library/AssetsV2/*SimulatorRuntime`을 직접 읽는다. simctl은 사용자가 확인한 삭제 명령에만 쓴다.
- Homebrew는 `brew` 호출 없이 Cellar/Caskroom과 `INSTALL_RECEIPT.json`을 읽는다(빠르고 자동 업데이트 없음). cask 앱 크기는 receipt의 `uninstall_artifacts.app`으로 `/Applications/*.app`을 찾아 포함.
- Docker는 `docker system df -v --format json`(0.5초) — 데몬이 꺼져 있으면 시작시키지 않고 VM 디스크 파일 크기만 보여준다. 이미지는 고유 크기(UniqueSize)로 세고, 공유 레이어는 `총합 − Σ고유`로 별도 항목.

### D12. 프로젝트 의존성 크기 캐시
- 홈 전체의 node_modules 등은 파일 수가 많아(114만 개) 매번 재는 데 7.5초. 디렉터리 순회 자체는 0.5초.
- `~/Library/Caches/shadow/sizes.json`에 경로별 (dir mtime, 크기, 측정 시각) 저장. dir mtime이 같고 7일 이내면 재사용. `--refresh`로 무시. 없어진 경로는 저장 시 정리.
- 결과: 첫 실행 약 12초 → 이후 약 4.6초.

### D13. 삭제 정책
- 패키지는 각 매니저의 공식 명령(`brew uninstall`, `<해당 node>/bin/npm uninstall -g`, `<해당 python> -m pip uninstall`, `uv tool uninstall`, `gem uninstall`, `docker image rm` …).
- 재생성 가능한 폴더(프로젝트 의존성, DerivedData, DeviceSupport, 일부 캐시)는 `~/.Trash`로 이동(rename) — 다른 볼륨이면 실패하고 아무것도 지우지 않는다.
- 자동 삭제하지 않는 것(Manual): 현재 사용 중인 node 버전, 실행 중 컨테이너, 사용 중 볼륨, Xcode.app, root 소유 경로, node/pip 기본 포함 패키지 → 이유만 보여주고 건너뜀.
- 시뮬레이터 런타임: `xcrun simctl runtime delete <빌드번호>` (dmg형·MobileAsset형 모두 빌드번호를 식별자로 받음 — `--dry-run`으로 확인). 확인 화면에 그 런타임을 쓰는 시뮬레이터 대수("N대는 실행 불가가 됨")를 표시.
- 대상 지정: 상세 목록의 **ID**(manager·kind·name·version·path의 sha1 앞 6자리, 실행 간 동일) 또는 `<manager> <이름[@버전]>`. 따옴표 없이 띄어 쓴 이름은 인자를 합쳐 한 이름으로 재시도하고, 못 찾으면 단어 포함 검색으로 후보(ID 포함)를 보여준다.
- 이름이 여러 항목에 걸리면 `--all` 없이는 진행하지 않음(D8과 동일 원칙).
- 선행 삭제가 필요한 경우(Action.Pre): docker는 멈춘 컨테이너라도 그 이미지로 만든 컨테이너가 있으면 이미지 삭제를 거부한다. 수집 단계에서 `system df -v`의 컨테이너 `Image` 필드(`repo:tag` / `repo`=latest / 이미지 ID)로 의존 컨테이너를 미리 찾는다.
  - 실행 중 컨테이너가 쓰면 Manual(건너뜀).
  - 멈춘 컨테이너만 쓰면 기본은 건너뛰고 이유 + `--with-containers` 안내. 붙이면 `docker rm <컨테이너>` → `docker image rm`. 마운트된 볼륨 이름을 보여주고 볼륨은 지우지 않는다.
  - `docker image rm -f`는 쓰지 않는다 — 태그만 떼고 컨테이너가 깨진 채 남는다.
- **디스크 모델 삭제**(`shadow models rm <ID|이름>`, TUI 디스크 보기 `x`, `internal/models/remove.go`):
  - Ollama: API `DELETE /api/delete`(= `ollama rm`). 다른 모델과 공유하는 blob은 Ollama가 남긴다. 서버가 꺼져 있으면 켜지 않고 안내만 한다(사용자 결정, D11 원칙).
  - HF 캐시(MLX 포함)·LM Studio·llama.cpp 캐시: **영구 삭제**(사용자 결정 — 모델은 수 GB라 휴지통으로 옮기면 공간이 돌아오지 않음). HF는 `models--org--name` 폴더 + `.locks/` 짝 폴더, LM Studio는 `publisher/repo` 폴더(비면 publisher 폴더도), llama.cpp는 `.gguf` + `.json`/`.etag`.
  - 거부: 저장소 루트 밖이거나 루트 자체인 경로, LM Studio 앱 기본 포함 모델, 메모리에 올라간 모델(Ollama 이름 일치·실행 중 모델 파일), 열려 있는 파일(삭제 직전 `proc.OpenFiles` — macOS는 lsof 전체, Windows는 실행 중 모델 PID만 보고 나머지는 OS가 사용 중 파일 삭제를 거부).
  - 확인 창: 확보되는 공간(다른 항목과 inode를 공유하는 파일 제외), 남는 다른 사본(중복), **이 파일을 심링크로 가리키는 다른 모델**(LM Studio → HF blob: 지우면 함께 깨짐).
  - 대상 지정: ID(source·name·path의 sha1 앞 6자리) 또는 이름 일부. 영구 삭제라 이름이 여러 모델에 맞으면 항상 거부하고(`--all` 없음) 후보(ID)를 보여준다.

### D14. TUI (`shadow` 단독 실행)
- 탭 순서 고정: **1 패키지 · 2 프로세스 · 3 포트 · 4 모델** (사용자 지정). 기본으로 1번 탭이 열린다.
- stdin·stdout이 모두 터미널이면 TUI, 아니면(파이프) 기존 `ports` 텍스트 출력 — 스크립트 호환.
- 탭 3개(포트/모델/패키지)의 데이터는 시작 시 동시에 비동기 로드. 패키지 탭은 D12 크기 캐시 덕에 약 4초, `R`로 캐시 무시 재측정.
- 표는 Bubbles table 대신 직접 구현(`internal/tui/table.go`): 한글 폭 처리(`ui.Width`)를 그대로 쓰고, 필터(여러 단어 AND)·정렬 순환·새로고침 후 커서 유지(행 데이터의 key)가 필요해서.
- 색은 ANSI 16색 팔레트만 사용 → 사용자의 터미널 테마(라이트/다크)를 따른다.
- 선택 줄은 반전(Reverse)으로 표시하되 크기 막대 구간은 반전하지 않는다(`cursorLine`): "█"는 셀을 글자색으로 채우므로 반전되면 배경색 구멍이 된다. 막대 문자는 `ui.Bar`로 통일, 작은 값 표시는 macOS `▏` / Windows `|`(콘솔 글꼴에 `▏`가 없어 상자로 보이는 경우가 있음).
- 삭제·종료는 **선택한 행 하나**에만, 항상 확인 창(y/n)을 거친다. CLI의 이름 매칭 모호성(D8)이 원천적으로 없다. 확인 창에 실행될 명령·선행 단계(docker 컨테이너 삭제)·영향(시뮬레이터 N대 실행 불가)을 그대로 보여준다. 자동 삭제 불가 항목은 창 없이 사유만 상태줄에 표시.
- 패키지 탭: 매니저·종류 요약 → Enter로 해당 항목 목록 → Esc로 복귀, `f`로 전체 항목 목록, `c`로 선택 매니저의 캐시 일괄 정리.
- 테스트: 모델에 `WindowSizeMsg`·로드 결과·키 입력을 직접 넣고 `render()` 결과와 상태를 검사(`tui_test.go`). 실제 pty 기동은 `script`로 확인.

### D15. 배포 (Homebrew tap + GitHub Releases)
- 흐름: semver 태그(`v0.5.0`) 푸시 → `release.yml`(macos-latest)에서 GoReleaser 실행 → GitHub Release에 유니버설 바이너리 tar.gz + checksums 업로드 → `2shoneycom/homebrew-tap` 저장소의 `Casks/myshadowassassin.rb` 자동 갱신.
- 이름: brew 패키지는 `myshadowassassin` — 공식 Homebrew에 `shadow` cask(Shadow PC 앱)가 있어 충돌 회피. 실행 명령은 `shadow`.
- macOS 전용 빌드(`goos: [darwin]`), CGO 없음, `universal_binaries`로 하나로 합침. **유니버설 바이너리 이름 기본값은 프로젝트명**이라 `name_template: shadow` 필수 — 빠뜨리면 cask의 `binary "shadow"`가 없어서 설치 실패(스냅샷 검증 중 발견).
- GoReleaser 2.20 기준 `brews`(formula) 대신 `homebrew_casks`. 미서명 바이너리의 quarantine 제거는 `hooks.post.install_steps`(Homebrew `postflight_steps`, 선언형 `run`) — 구 `hooks.post.install`(Ruby `system_command`)은 v2.19부터 deprecated.
  - Homebrew 7은 install step을 `sandbox-exec`로 실행하므로 `writable_paths`에 대상 파일을 넣어야 xattr 수정 가능. `must_succeed: false`로 실패해도 설치는 진행.
  - 검증: 로컬 임시 tap에 `file://` cask를 만들어 실제 설치 → 다운로드 파일은 quarantined, postflight 단계 파싱·샌드박스 실행 확인, 설치된 바이너리에 quarantine 없음, `shadow version` 동작. 검증 후 언인스톨·untap.
- 버전 주입: `-ldflags -X main.version/commit/date`. ldflags 없이 `go build` 하면 Go가 넣는 VCS 정보(`debug.ReadBuildInfo`)로 대체.
- 비밀: tap 저장소 쓰기용 fine-grained PAT를 `HOMEBREW_TAP_GITHUB_TOKEN` 시크릿으로. 릴리스 자체는 기본 `GITHUB_TOKEN`(contents: write).
- tap 저장소는 **최소 1개 커밋(README 등)이 있어야** 한다 — 완전히 빈 저장소에는 goreleaser가 cask를 커밋하지 못한다(v0.5.0 첫 릴리스 실패 원인으로 추정).
- `release.replace_existing_artifacts: true`: 앞 단계(릴리스 업로드)는 성공하고 뒤 단계(tap)에서 실패한 릴리스를 재실행하면, 이미 올라간 파일 때문에 `422 already_exists`로 실패하던 문제 방지.
- 액션은 Node 24 기반 메이저(checkout@v7, setup-go@v7, goreleaser-action@v7) — Node 20 런타임 deprecated 경고 해소.
- `shadow update`(`internal/update`): GitHub API `releases/latest`로 최신 태그 확인 → semver 비교 → 실행 파일의 실제 경로로 설치 방식 판별.
  - Homebrew(`…/Caskroom/myshadowassassin/…`): 같은 prefix의 brew로 `brew update` → `brew upgrade --cask myshadowassassin`. `brew update`를 먼저 하는 이유: 로컬 tap 사본이 오래되면 brew가 새 버전을 모른다(0.6.0 배포 후 `brew info`가 0.5.0을 보던 실제 사례).
  - 업그레이드 후 버전 확인은 `<prefix>/bin/shadow` 링크로 — 실행 중인 자신의 경로(이전 버전 Caskroom 폴더)는 업그레이드로 지워진다.
  - `go install`/소스 빌드: 자동 실행하지 않고 해당 방법만 안내. 릴리스 빌드가 아니면(dev, git describe) 비교 불가로 표시.
- 미적용: Apple 코드서명·공증(Developer ID 필요) — 현재는 quarantine 제거로 대응.
- **Windows 배포(Phase 7-6, 사용자 결정: Scoop 버킷)**: 같은 태그 릴리스에서 `shadow-windows` 빌드(windows amd64·arm64, CGO 없음)를 zip(`myshadowassassin_<ver>_windows_<arch>.zip`)으로 올리고, `scoops`가 `2shoneycom/scoop-bucket` 저장소의 `myshadowassassin.json`을 갱신한다(Homebrew tap과 같은 구조). 비밀은 `SCOOP_BUCKET_GITHUB_TOKEN`(scoop-bucket에 Contents 쓰기 권한; tap PAT에 저장소를 추가해 같은 값을 써도 됨).
  - 빌드·압축·배포 채널을 `ids`로 묶는다: 유니버설 바이너리·tar.gz·cask는 `shadow`, zip·scoop은 `shadow-windows`. 묶지 않으면 cask가 Windows zip을, scoop이 macOS 파일을 집을 수 있다.
  - 릴리스 워크플로는 그대로 macos-latest에서 실행(Windows 바이너리는 크로스 컴파일).
  - 검증(이 Windows PC, goreleaser 2.20.3): `goreleaser check` 통과, 스냅샷 빌드로 tar.gz·zip 2개·cask·scoop 매니페스트 생성 확인 — 매니페스트는 64bit·arm64 zip만, cask는 macOS tar.gz만 가리킴. Windows exe 실행 확인. before 훅의 `go test ./...`가 Windows에서도 통과.
  - `shadow update`: 실행 파일이 `scoop\apps\myshadowassassin\…`(또는 `$SCOOP` 아래)이면 Scoop 설치로 보고 `scoop update` → `scoop update myshadowassassin`. Scoop은 새 버전을 별도 폴더에 설치하고 `current`를 바꾸므로 실행 중인 exe를 덮어쓰지 않는다. 그 외 Windows 설치는 Scoop 설치 방법을 안내.
  - 미적용: Windows 코드서명 — Scoop 다운로드는 MOTW(인터넷 출처 표시)가 붙지 않아 SmartScreen 경고 대상이 아니지만, 브라우저로 받은 zip은 경고가 날 수 있다.

### D16. 모드 2 — 개발 프로세스 (`internal/procs`)
- 수집: `ps -U <uid>`(pid, ppid, %cpu, rss, etime, stat, tty, comm) + `ps -o args` + `lsof -a -d cwd -u <uid>` — 내 프로세스 전체를 명령 3번으로. 열린 포트는 `ports.ListeningByPID()`.
- 포함 기준: `ports.Classify`가 dev/service로 보는 것(런타임, 서비스, 홈 아래 실행 파일/작업 디렉터리). 그 위에 제외 규칙:
  - 셸(zsh, bash…), 대화형 도구(vim, less, top, tmux, ssh, git…), AI 에이전트 CLI(claude, codex…), shadow 자신과 그 자식, 좀비.
  - 앱 번들 안의 런타임(`*.app/Contents/…/python`) — 앱의 일부.
  - `/usr/bin`, `/bin`의 일상 유틸리티(grep, head, sort…) — 파이프라인 잡음. 단 make, cc/gcc/clang, swift, xcodebuild, python3, ruby, java 등 개발 도구는 포함. ps가 실행 파일을 이름만으로 보고하는 경우(`head`)도 있어 `/usr/bin`, `/bin`에 같은 이름이 있는지 확인.
  - `--all`: 에디터 확장 도구(language server 등)와 분류되지 않은 사용자 프로세스까지.
- 작업 묶기: 각 개발 프로세스를 가장 가까운 개발 조상에 연결. 사이의 래퍼(`sh -c …`, env, nohup)는 건너뛴다. 대화형 셸(-c 없음)은 래퍼가 아니라 경계 → 사용자가 셸에서 친 명령이 작업의 루트가 된다. CPU·메모리·포트는 작업 합계.
- 상태(루트 기준): `T` → 정지됨(Ctrl+Z), TTY 없음 → 터미널 없음(부모가 launchd면 고아), `+` → 실행(포그라운드), 그 외 → 백그라운드(`&`).
- 시작한 곳: 부모를 거슬러 올라가며 처음 알아보는 것 — Claude Code(`claude` 바이너리), tmux, VS Code/Cursor/iTerm2/Terminal/Warp/Ghostty/JetBrains…, 그 외 `.app` 이름. 바로 위가 launchd면 "launchd".
- 정렬: 오래된 순(오래 떠 있는 잊힌 프로세스가 주 관심사).
- 종료: **PID로만** 지정(이름 매칭 없음, D8 원칙). 작업 루트 PID → 작업 전체, 하위 PID → 그 프로세스만. 모든 대상에 SIGTERM + **SIGCONT**(정지된 프로세스는 재개돼야 SIGTERM을 처리함) → 3초 대기 → `-f`면 남은 것 SIGKILL. 좀비는 종료로 판정.
- 실측(이 머신): VS Code 터미널에서 5일 전 Ctrl+Z로 정지된 `uv run hezzi-chat`(AI_Streamer, 자식 python 1개)을 찾아냄.

### D17. Windows 지원 구조 (Phase 7)
- **OS별 파일 분리**: OS에 따라 달라지는 코드는 `*_unix.go`(`//go:build !windows`)와 `*_windows.go`로 나눈다. 공통 로직(분류·묶기·표시)은 그대로 두고, OS 경계는 작은 함수로 좁힌다.
  - `proc.Terminate/Continue/Kill/Alive/IsZombie` (`internal/proc/signal_*.go`): ports·procs·models의 종료는 이 함수만 쓴다. `IsZombie`는 ports에서 proc으로 이동.
  - `du.lstat` (`internal/du/stat_*.go`): 스캐너가 쓰는 메타데이터(디렉터리 여부, dev/ino, nlink, 할당 크기)만 담은 `stat` 구조체.
  - `models.fileID` (`internal/models/fileid_*.go`): 파일 식별자. Windows는 `GetFileInformationByHandle`의 볼륨 일련번호 + 파일 인덱스(NTFS의 inode에 해당, 하드링크끼리 같음). 식별자를 못 얻으면 경로 해시(`pathID`)로 대체 — 0으로 두면 모든 blob이 "같은 파일"로 합쳐져 합계가 틀어진다.
- **모드 게이트** (`internal/platform`): `platform.Check(mode)`가 미이식 모드에 안내 오류를 돌려준다. CLI는 서브커맨드 진입 시, TUI는 탭 로더에서 확인해 탭에 사유를 표시. 모드를 이식할 때마다 `platform.windows` 맵에 추가.
- **Windows `du` 단순화(7-5에서 보완)**: 디렉터리 항목만 읽음(`os.Lstat`, 파일 열지 않음) → 크기는 논리 크기, 하드링크 미검출(pnpm store 이중 계산 가능), dev 항상 0. 정션·심링크는 `Mode().Type() != ModeDir`라 들어가지 않는다(AppData의 레거시 정션 루프 방지).
- **경로 루프 종료**: Windows에서 `filepath.Dir("\\")`는 자기 자신을 돌려준다. 위로 올라가는 루프는 "부모 == 자신"이면 멈춘다(`ports.ResolveProject`가 무한 루프에 빠져 테스트가 10분간 멈춘 실제 사례).
- **테스트**: macOS 동작(경로·ps/lsof·하드링크)을 전제한 테스트는 Windows에서 `t.Skip("…: ported to Windows in DEV_PLAN Phase 7-x")` — skip 메시지가 곧 이식 할 일 목록. 심링크가 필요한 테스트는 생성 실패 시 skip(개발자 모드가 꺼진 Windows는 심링크 불가, GitHub Windows 러너는 가능).
- **CI**: `ci.yml`이 macos-latest + windows-latest 매트릭스, Windows도 bash 셸로 같은 단계(vet/test/gofmt).

#### D17-1. 포트 모드 (7-2)
- **소켓**: `GetExtendedTcpTable(TCP_TABLE_OWNER_PID_LISTENER)`, IPv4·IPv6 각 1회 (`netstat -ano`와 같은 출처). 주소는 lsof와 같은 표기로 맞춘다(`0.0.0.0`/`::` → `*`, `127.0.0.1`, `[::1]`) → v4/v6 행 합치기와 BIND 열 로직을 그대로 공유. 표 파싱은 바이트 파서(`tcptable.go`)라 macOS에서도 테스트.
- **프로세스 정보**(`proc/proc_windows.go`): 스냅샷 1회(Toolhelp32)로 PID·부모·이미지 이름, 대상 프로세스만 열어 `QueryFullProcessImageName`(경로), `K32GetProcessMemoryInfo`(작업 집합 = RSS 대응), `GetProcessTimes`(시작 시각), PEB의 `RTL_USER_PROCESS_PARAMETERS`(명령줄·작업 디렉터리). 원격 구조체는 **모든 포인터를 `uintptr`로 둔 자체 정의** 사용 — `x/sys/windows`의 PEB 타입은 Go 포인터 필드라 다른 프로세스 주소가 들어가면 GC가 잘못된 포인터로 볼 수 있다.
- **열 수 없는 프로세스**: System·lsass 등 보호 프로세스와 SYSTEM 계정 서비스(tailscaled 등)는 이미지 이름만 알 수 있음 → 경로가 없으면 system으로 분류, 메모리·실행 시간은 `-`.
- **분류**(D3 순서 그대로, 경로 판정만 OS별 `classify_*.go`): 이름은 `.exe` 제거·대소문자 무시, 경로는 `/` 정규화·대소문자 무시(`paths.go`). `%SystemRoot%` → system, `Program Files`·`Program Files (x86)`·`ProgramData`·`~\AppData` → app(런타임 규칙이 먼저라 AppData의 python은 dev), `~\AppData\Local\Programs\Ollama\` → app(Ollama.app과 같은 취급), 홈 아래(AppData 제외) → dev. 프로젝트 판정도 AppData는 제외.
- **명령 요약**: Windows 명령줄은 한 문자열이라 따옴표 규칙(CommandLineToArgvW와 같은 백슬래시·따옴표 처리)으로 나눈다. venv의 `Scripts\`도 `bin/`처럼 실행 파일 이름만.
- **종료**: `TerminateProcess`(작업 관리자의 "작업 끝내기"와 같음). Windows에는 SIGTERM이 없어 일반 프로세스에 정상 종료를 요청할 수단이 없다 — 콘솔 Ctrl+C 주입은 같은 콘솔의 다른 프로세스까지 받는 문제가 있어 채택하지 않음(사용자 결정). 따라서 Windows에서 `-f`는 차이가 없다. 살아 있는지는 핸들의 `WaitForSingleObject(0)`.
- 실측(이 PC): LISTEN 41개(v4 26 + v6 15) → 기본 화면은 개발 서버 2개(python :8880 TTS 서버, :8890 스케줄러)만, 나머지 25개는 system/app/other로 숨김.
- **Docker Desktop(WSL2)** 실측(2026-12-02, Docker 29.10.1): `-p 18080:80`이면 `com.docker.backend.exe`가 `0.0.0.0`·`[::]`를, **`wslrelay.exe`가 `127.0.0.1`·`[::1]`을 따로** 점유한다. `-p 127.0.0.1:18081:80`이면 backend만 점유한다. backend는 기존 `dockerBackends`로 컨테이너에 치환된다(이름·이미지·BIND all/local 정상). wslrelay 행은 app으로 `--all`에서만 보인다(같은 포트의 WSL localhost 중계).
- **프로그램 이름 없는 명령줄**: Windows는 명령줄이 프로그램으로 시작하지 않아도 된다(wslrelay: `" --mode 1 --vm-id …"`). Windows에서만 첫 토큰이 `-`로 시작하면 실행 파일 이름을 앞에 붙인다(macOS 로그인 셸의 argv[0] `-zsh`와 구분하려고 OS별 상수 `argv0Optional`).
- **docker CLI 위치**: Docker Desktop은 설치 후 새로 연 터미널에만 PATH가 잡힌다(VS Code 통합 터미널은 VS Code 재시작 전까지 예전 PATH). Windows에서는 PATH에 없으면 `%ProgramFiles%\Docker\Docker\resources\bin\docker.exe`를 쓴다(`dockerExe()`, 조회 `docker ps`·종료 `docker stop` 공통). 없으면 컨테이너 행이 사라지고 backend 포트가 app으로 숨겨지는 것을 실측으로 확인.

#### D17-2. 프로세스 모드 (7-3)
- **내 프로세스**(`proc.ListUser`): 스냅샷의 모든 프로세스를 열어 토큰 사용자 SID가 내 것과 같은 것만. 열 수 없는 것(다른 사용자·보호)은 제외. 메모리 읽기가 거부되면 제한 권한만으로 경로·메모리·시각은 채운다.
- **CPU**: 두 번 읽은 CPU 시간(커널+사용자) 차이 ÷ 경과 시간 × 100(1코어 기준, ps %cpu와 같은 단위). Windows의 프로세스 CPU 시간은 약 15.6ms 단위로 갱신돼 200ms 샘플은 7.8% 단위로 끊겼다(실측) → **500ms**(3.1% 단위). `shadow procs` 전체 약 0.7초.
- **부모 종료(`ParentGone`)**: Windows는 고아를 다시 입양하지 않아 PPID가 죽은 부모 번호로 남고, 그 번호는 재사용될 수 있다. 스냅샷에 PPID가 없거나 그 프로세스가 자식보다 나중에 시작됐으면 종료로 판정. 부모를 열 수 없으면(다른 사용자 — 예: 작업 스케줄러가 띄운 셸) 살아 있는 것으로 본다. procs의 부모 따라가기(`parentOf`)도 "부모가 자식보다 늦게 시작" 이면 끊는다.
- **상태**(사용자 결정, `os_windows.go`): 고아(부모 종료) → 실행(터미널)(조상 12단계 안에 셸) → 터미널 없음. Windows에는 작업 제어(&, Ctrl+Z)도 TTY도 없어 백그라운드·정지됨은 나오지 않는다. 숨김 창으로 실행된 셸(작업 스케줄러의 `powershell -WindowStyle Hidden`)도 셸이라 "실행(터미널)"로 표시된다.
- **시작한 곳**: 조상 중 처음 알아보는 앱(VS Code, Cursor, Windows Terminal, Claude Code, JetBrains, Visual Studio, 탐색기). 시작 메뉴에서 연 PowerShell 창처럼 셸 바로 위가 탐색기면 셸 이름, 체인이 끊기면(부모가 다른 사용자) 마지막으로 본 셸 이름, 고아면 `-`.
- **제외**: 셸(cmd·powershell·pwsh·bash…), 콘솔 호스트(conhost·OpenConsole), 래퍼 판정에 `cmd /c`·`-Command` 추가(npm은 Windows에서 `cmd /d /s /c "vite"`로 스크립트 실행). 이름은 소문자·`.exe` 제거로 비교.
- **앱에 번들된 런타임**(`ports.BundledRuntime`, macOS의 `.app/Contents/` 규칙 이전): Program Files·AppData의 앱 폴더 안 런타임은 제외하되, 런타임 설치 위치(`Program Files\nodejs`·`dotnet`·`Go`·`Java`·`Python*`, chocolatey)와 패키지 매니저 CLI 폴더는 예외.
- **AppData의 개발 CLI 폴더**(포트 분류에도 적용): `AppData\Local\Microsoft\WinGet`(winget 포터블: uv 등), `AppData\Local\Programs\Python`, `AppData\Roaming\Python`·`npm`·`nvm`, `AppData\Local\pnpm`은 앱이 아니다. 처음엔 dev로 바로 분류했으나 winget으로 설치한 syncthing 데몬까지 잡혀서, Homebrew와 같은 취급(앱 아님 → 작업 폴더가 홈 아래면 dev, 아니면 other)으로 바꿨다.
- **Windows venv**: `.venv\Scripts\python.exe`는 실행기라 실제 인터프리터(`AppData\Local\Programs\Python\…\python.exe`)를 자식으로 띄운다 → python이 두 겹, 포트는 자식이 연다. 작업 묶기로 한 작업이 된다.
- 실측(이 PC): 기본 화면 작업 2개 — `고아 · AI_Streamer/services/tts · python server.py`(실행한 스크립트가 종료됨), `실행(터미널) · PowerShell · uv run --no-sync hezzi-scheduler (+3)`. `--all`에 syncthing·Riot(other).

#### D17-3. 모델 모드 (7-4)
- **세 신호는 그대로**(D5): 명령줄 패턴 → 런타임 API → "모델을 쥔 개발 프로세스". Windows에서 바뀐 것은 데이터 출처와 경로 처리뿐이다. 명령줄은 `ports.SplitCommand`(따옴표·프로그램 이름 누락), 경로 비교는 `ports.Within`(구분자·대소문자 무시), 실행 파일 이름은 `.exe`를 뗀다.
- **"모델을 쥔 개발 프로세스" 신호의 Windows판**: 먼저 후보를 정한다(`ports.Classify`가 dev/service/other). 그다음 두 가지 중 하나면 행을 만든다.
  1. **매핑된 모델 파일**: `VirtualQueryEx`로 `MEM_MAPPED` 뷰를 돌며 `K32GetMappedFileNameW`(NT 장치 경로 → `QueryDosDevice`로 드라이브 문자). 파일 핸들을 닫아도 매핑은 남아 lsof보다 넓게 잡는다. 후보만 조사한다(프로세스당 수 ms).
  2. **전용 GPU 메모리 ≥ 256MB**: PDH `\GPU Process Memory(*)\Dedicated Usage`(작업 관리자와 같은 출처, GPU 제조사 무관). 인스턴스 이름 `pid_<n>_luid_…_phys_<k>`를 PID별로 합산한다. nvidia-smi는 WDDM에서 프로세스별 사용량을 N/A로 보여 쓸 수 없다.
  - 신호 2가 필요한 이유(실측): Qwen3-TTS를 GPU에 올린 python은 **매핑된 가중치가 없었다**. transformers/PyTorch는 가중치를 GPU로 복사한 뒤 파일 매핑을 닫는다. 대신 VRAM 3.6GB와 `torch_cuda.dll`이 보였다.
- **엔진 이름**: 로드된 DLL(Toolhelp `TH32CS_SNAPMODULE`). torch → `pytorch`, ggml/llama → `llama.cpp`, ctranslate2, tensorflow, onnxruntime 순(PyTorch 앱이 ONNX Runtime도 함께 로드하는 경우가 실제로 있었다). 없으면 실행 파일 이름(`python`).
- **모델 이름**: 매핑 파일 이름(Ollama blob은 manifest 이름, HF는 저장소 이름) → `--model`/`--model_name_or_path` 등 플래그(파이썬의 `-m`은 모듈 플래그라 제외) → "(알 수 없음)". macOS는 이 경로에 항상 파일이 있어 기존과 같은 결과다.
- **VRAM 열**: GPU 카운터가 있으면 모든 실행 중 모델(llama-server, Ollama 러너 포함)에 프로세스별 전용 GPU 메모리를 붙인다. 표의 MEM은 RSS와 VRAM 중 큰 값(D6).
- **macOS 영향 없음**: `proc.GPUMemory`·`proc.Modules`는 macOS에서 nil(통합 메모리). `proc.OpenFiles`에 후보 PID 인자가 추가됐지만 macOS는 지금처럼 `lsof -u` 한 번이다.
- 경로: llama.cpp 캐시는 `%LOCALAPPDATA%\llama.cpp`. Ollama(`~\.ollama\models`), HF(`~\.cache\huggingface\hub`), LM Studio(`~\.lmstudio`)는 macOS와 같다. Ollama 설치 폴더 `AppData\Local\Programs\Ollama` 안의 프로세스는 Ollama로 본다(Ollama.app과 같은 취급).
- 실측(이 PC): `pytorch · Qwen/Qwen3-TTS-12Hz-0.6B-Base · 3.5GB · AI_Streamer/services/tts`(0.38초). HF 캐시에는 `refs`만 남은 중단된 다운로드 1건(0B)만 있었고, Qwen3-TTS 가중치는 표준 캐시 밖에 있다.

#### D17-4. 패키지 모드 기반 (7-5a)
- **디스크 스캐너**(`du/stat_windows.go`): 디렉터리 목록(`os.ReadDir` = FindNextFile)이 크기·속성을 함께 주므로 파일마다 `Lstat`을 부르지 않는다(`readDir`를 OS별로). 실측: 같은 폴더에서 초당 약 6만 → 28만~83만 파일. 첫 실행(디스크 캐시 비어 있음) `shadow pkg` 16.5초, 이후 0.6초.
- **크기 = 디스크 할당량 근사**(탐색기의 "디스크 할당 크기"): 4KiB 클러스터 단위 올림(macOS 블록 기준과 같은 취지), 클라우드 자리표시자(OneDrive 온라인 전용: OFFLINE·RECALL 속성)는 0, 압축·sparse 파일만 `GetCompressedFileSizeW`로 실제 할당량. MFT 상주 작은 파일·볼륨별 클러스터 크기는 반영하지 않는다.
- **하드링크 미검출**: 링크 수·파일 ID는 파일을 열어야(`GetFileInformationByHandle`) 알 수 있어 node_modules 규모에서는 너무 느리다 → pnpm store와 프로젝트 node_modules가 이중 계산될 수 있다(알려진 한계).
- **휴지통**(사용자 결정, `pkgs/trash_windows.go`): `SHFileOperationW(FO_DELETE, FOF_ALLOWUNDO|FOF_NOCONFIRMATION|FOF_SILENT|FOF_NOERRORUI|FOF_WANTNUKEWARNING)`. shadow가 이미 확인을 받았으므로 일반 확인 창은 끄되, 휴지통에 못 들어가 **영구 삭제될 상황에서는 Windows가 경고 창으로 묻는다**(조용한 영구 삭제 없음). 이동 후 경로가 남아 있으면 실패로 본다. 실측: 휴지통 항목의 원래 위치까지 확인. macOS는 그대로 `~/.Trash` 이름 바꾸기(`trash_unix.go`).
- **수집기 목록 OS별**(`collectors_*.go`): brew·Xcode·CocoaPods는 `//go:build !windows`. 도움말·안내의 대상 목록은 `pkgs.CollectorNames()`로 생성.
- **node(Windows)**: 설치판(`C:\Program Files\nodejs`, 삭제는 설정 안내), nvm-windows(`NVM_HOME` 또는 `%APPDATA%\nvm\vX`, `nvm uninstall`), fnm, volta. 버전 폴더의 `node_modules`는 그 버전의 `npm.cmd`로, 기본 prefix `%APPDATA%\npm\node_modules`는 PATH의 npm으로 삭제. 캐시는 `%LOCALAPPDATA%`(npm-cache·Yarn·deno·node-gyp·pnpm·ms-playwright).
- **python(Windows)**: python.org 설치판(사용자별 `%LOCALAPPDATA%\Programs\Python\PythonXYZ`, 전체 사용자 `C:\Program Files\PythonXYZ`; 삭제는 설정 안내), uv(`%APPDATA%\uv\python`), pyenv-win, conda. 패키지는 `Lib\site-packages`, 인터프리터는 루트의 `python.exe`. `pip --user`(`%APPDATA%\Python\PythonXYZ\site-packages`)는 같은 버전의 python.org 인터프리터로 삭제. 인터프리터를 찾은 뒤의 처리(패키지·런타임 항목)는 공통 `interpItems`.
- **docker**: 조회(`docker system df`)와 삭제 실행 시 `ports.DockerExe()`(PATH에 없으면 Docker Desktop 기본 위치). 표시용 명령은 `docker …` 그대로 두고 실행 직전에 경로로 바꾼다(`toolPath`). 데몬이 꺼져 있으면 WSL 디스크(`%LOCALAPPDATA%\Docker\wsl\disk\docker_data.vhdx`)만 표시.
- **프로젝트 탐색**: 홈의 `AppData`·`scoop` 제외, `Type() == ModeDir`만 들어감(심링크·정션 제외).
- 실측(이 PC): 합계 43.3GB — 프로젝트 의존성 26.3GB(TTS 실험 venv 5개가 각 5GB 안팎), uv 캐시 16.1GB, go 캐시 623MB, python.org 3.12 146MB, uv python 51MB, pip 패키지 5개.
