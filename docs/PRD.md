# PRD.md

## 1. 문제

개발하면서 내 컴퓨터에 "보이지 않게" 쌓이고 돌아가는 것들을 한눈에 볼 방법이 없다.

- npm, pip, brew, Xcode 등이 설치한 패키지·캐시가 여기저기 흩어져 용량을 차지한다.
- 개발하다 띄워둔 서버가 어떤 포트를 점유하고 있는지, 어느 프로젝트에서 띄운 건지 모른다.
- ollama인지 llama.cpp인지, 어디선가 로컬 LLM 모델이 메모리를 잡고 돌아가고 있다.

### 기존 도구의 한계
| 도구 | 한계 |
|---|---|
| mole | 안 쓰는 캐시만 추적·삭제. **설치된 전부**를 보여주지 않음 |
| meta-package-manager | 여러 매니저의 패키지를 모아 보여주지만 **용량이 안 나옴** |
| `lsof`, Activity Monitor | 시스템·앱 프로세스까지 전부 섞여서 **내가 띄운 것**을 찾기 어려움 |

## 2. 목표

하나의 CLI(`shadow`)로 아래 네 가지 모드를 제공한다. macOS(Apple Silicon) 우선, Windows는 모드별로 순차 지원(아래 §3.1).

### 모드 1 — `shadow pkg` : 설치된 패키지 전체 + 용량
- 패키지 매니저별(npm/pnpm/yarn 전역, pip/pipx/uv/conda, brew, cargo, go, gem, Xcode, Docker 등) 설치 목록을 **전부** 보여준다.
- 항목별 **디스크 용량**을 함께 보여주고, 용량 순 정렬이 가능하다.
- 프로젝트별 `node_modules`, `.venv` 같은 대형 의존성 폴더도 찾아준다.
- 삭제는 각 매니저의 공식 uninstall 명령을 통해서만 한다. 재생성 가능한 폴더(프로젝트 의존성, 빌드 산출물)는 휴지통으로 이동한다.
- 매니저별 요약 → 매니저/생태계별 상세 → 전체 목록(`--flat`) 순으로 파고들 수 있다.
- 캐시 일괄 정리(`shadow pkg clean`).

### 모드 2 — `shadow procs` : 개발 중에 내가 실행한 프로세스
- 포트를 열지 않는 것까지 포함해, 개발하다 실행한 프로세스(`python main.py`, `npm run dev`, `gcc …`, `cargo build`, 백그라운드 `&`, Ctrl+Z로 멈춘 것)를 보여준다.
- 셸·에디터·git·에이전트 CLI·앱 내부 런타임·시스템 유틸리티(grep, head…)는 제외 (`--all`로 에디터 도구 등 포함).
- 부모-자식을 작업 단위로 묶는다 (`npm run dev` → `node vite`, `uv run x` → `python x`).
- 상태(실행·백그라운드·정지됨·터미널 없음·고아), 시작한 곳(VS Code·Terminal·iTerm·tmux·Claude Code…), 프로젝트, CPU·메모리·실행 시간·열린 포트.
- PID로 작업(하위 포함) 또는 개별 프로세스를 종료한다.

### 모드 3 — `shadow ports` : 내가 띄운 서버·포트
- LISTEN 중인 TCP 포트 중 **개발 중에 내가 띄운 것**만 기본으로 보여준다 (시스템·일반 앱·에디터 헬퍼는 숨김, `--all`로 전부 보기).
- 포트, PID, 프로젝트(작업 디렉터리/git 루트), 실행 명령 요약, 실행 시간, 메모리를 보여준다.
- Docker 컨테이너가 공개한 포트는 컨테이너 이름·이미지로 보여준다.
- 포트/PID 지정으로 종료(kill / docker stop)할 수 있다.

### 모드 4 — `shadow models` : 로컬 AI 모델 현황
- 지금 메모리에 올라가 실행 중인 모델: Ollama, llama.cpp, LM Studio, MLX 등 런타임별로.
- 디스크에 받아둔 모델 파일(GGUF/safetensors 등)과 용량, 중복 다운로드.
- 모델을 어느 프로젝트가 띄웠는지(실행 디렉터리) 표시.
- 실행 중 모델 언로드/종료 (`shadow models stop`).
- 실행 중이 아닌 디스크 모델 삭제 (`shadow models rm <ID>`, TUI 디스크 보기 `x`). Ollama는 `ollama rm`과 같은 API, 그 외 저장소는 영구 삭제(사용자 결정).

## 3. 공통 요구사항
- 사람이 읽기 좋은 표 출력 + `--json` 출력.
- 읽기 동작은 부작용 없음. 삭제·종료는 확인 프롬프트(또는 `-y`)를 거친다.
- 네 모드를 탭으로 묶은 TUI(`shadow` 단독 실행, 탭 순서 1 패키지 · 2 프로세스 · 3 포트 · 4 모델) 제공: 필터·정렬, 선택한 항목에 대해 확인 후 종료/언로드/삭제.

### 3.1 Windows 지원 (2026-12-01 결정, DEV_PLAN Phase 7)
- 네 모드를 Windows(amd64/arm64)에서도 같은 명령·같은 TUI로 제공한다. 모드별로 이식하며, 아직 이식되지 않은 모드는 "Windows에서 아직 지원하지 않습니다"로 안내한다.
- 패키지 모드의 Windows 범위: 언어별 매니저(npm/pnpm/yarn, pip/uv/pipx/conda, go, cargo 등) + **winget, scoop, chocolatey, Visual Studio/NuGet**. (brew·Xcode는 macOS 전용)
- 모델 모드의 Windows 추가 기능(2026-12-02 결정): Ollama·llama.cpp·LM Studio가 아닌 엔진(PyTorch·ONNX 등으로 직접 띄운 모델)도 **GPU 메모리 사용량**으로 찾아 "기타 엔진" 행으로 보여준다. 실행 중 모델마다 프로세스별 VRAM을 표시한다. (macOS는 통합 메모리라 해당 없음)
- 배포(2026-12-02 결정): **Scoop 버킷**(`scoop install myshadowassassin`, `shadow update`로 업데이트) + GitHub Release zip. Windows 전용 패키지 매니저(winget·scoop·chocolatey·VS/NuGet) 목록은 첫 Windows 릴리스 이후(7-5b)에 추가.

## 4. 비목표 (현재)
- Linux 지원 (구조는 막지 않되 우선 구현하지 않음).
- 자동 정리/스케줄링.
