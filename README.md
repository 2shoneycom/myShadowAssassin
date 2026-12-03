# myShadowAssassin (`shadow`)

개발하는 Mac·Windows PC에 **보이지 않게 쌓이고 돌아가는 것들**을 한 화면에서 보고 정리하는 CLI/TUI.

1. **패키지** — npm·pip·brew·Xcode·Docker… 가 설치하고 쌓아둔 모든 것과 **용량**
2. **프로세스** — `python main.py`, `npm run dev`, Ctrl+Z로 멈춰둔 것까지, 개발하다 내가 실행해 둔 프로세스
3. **포트** — 개발하다 내가 띄운 서버만 골라서, 어느 프로젝트인지까지
4. **모델** — ollama인지 llama.cpp인지 LM Studio인지, 지금 메모리에 올라간 로컬 AI 모델과 디스크의 모델 파일

> macOS (Apple Silicon · Intel) · Windows 10/11 (x64 · ARM64)

## 설치

macOS — Homebrew:

```sh
brew install 2shoneycom/tap/myshadowassassin
```

Windows — [Scoop](https://scoop.sh):

```powershell
scoop bucket add 2shoneycom https://github.com/2shoneycom/scoop-bucket
scoop install myshadowassassin
```

설치되는 명령 이름은 `shadow` 입니다. 업데이트는:

```sh
shadow update            # brew update && brew upgrade / scoop update 를 대신 실행 (--check: 확인만)
```

<details>
<summary>소스에서 빌드</summary>

```sh
git clone https://github.com/2shoneycom/myShadowAssassin
cd myShadowAssassin
make install   # $(go env GOPATH)/bin/shadow
# Windows (make 없음): go build -o bin\shadow.exe ./cmd/shadow
```
Go 1.27 이상 필요.
</details>

## 사용법

### 대화형 화면

```sh
shadow
```

`1` 패키지 · `2` 프로세스 · `3` 포트 · `4` 모델 탭. `/` 필터, `s` 정렬, `x` 종료/삭제, `?` 도움말, `q` 종료.
삭제·종료는 **선택한 항목 하나**에만, 항상 확인 창을 거칩니다.

### 1. 패키지 — 설치된 것 전부와 용량

```sh
shadow pkg                       # 매니저별 요약
shadow pkg xcode                 # 상세 (node python brew go ruby rust java cocoapods xcode docker projects, npm pip uv …)
shadow pkg --flat --top 50       # 전체에서 큰 순서
shadow pkg clean npm             # 캐시 정리 (공식 명령: npm cache clean, brew cleanup, uv cache clean …)
shadow pkg rm eb56c5             # 상세 목록의 ID로 삭제 (공식 uninstall 명령, 재생성 가능한 폴더는 휴지통으로)
```
```
MANAGER     KIND       ITEMS  SIZE
docker      image      37     30.4GB  ████████████████████████
xcode       runtime    4      22.6GB  █████████████████
project     deps       72     20.1GB  ███████████████
xcode       device     43     9.7GB   ███████
...
```
- 프로젝트별 `node_modules` · `.venv` · `target` · `Pods` … 를 찾아 마지막 수정 시점과 함께 보여줍니다.
- 하드링크(pnpm store)·마운트된 디스크 이미지(시뮬레이터 런타임)를 이중으로 세지 않습니다. (Windows는 하드링크를 구분하지 않습니다)
- Windows: node(설치판·nvm-windows·fnm·volta) · python(python.org·uv·pyenv-win·conda) · go · rust · java · ruby · Docker · 프로젝트 의존성. winget·scoop·chocolatey·Visual Studio 목록은 다음 버전에서 지원합니다.
- 모든 명령은 `--json` 출력을 지원합니다.

### 2. 프로세스 — 개발하다 실행해 둔 것

```sh
shadow procs              # 셸·에디터·시스템 유틸리티는 제외 (--all 로 에디터 도구 등 포함)
shadow procs --tree       # 작업의 하위 프로세스까지
shadow procs kill 69060   # 작업 PID → 하위 포함 종료, 하위 PID → 그것만 (-f 강제)
```
```
PID    STATE   FROM     PROJECT      COMMAND                  CPU   MEM    UPTIME  PORTS
69060  정지됨  VS Code  AI_Streamer  uv run hezzi-chat  (+1)  0.0%  944KB  5d21h
```
- 상태: 실행(터미널) · 백그라운드(`&`) · **정지됨**(Ctrl+Z) · 터미널 없음 · **고아**(부모 종료)
  - Windows에는 백그라운드·정지 개념이 없어 실행(터미널) · 터미널 없음 · 고아만 표시합니다.
- 어디서 시작했는지(VS Code, Terminal, iTerm2, Windows Terminal, tmux, Claude Code…)와 프로젝트, 열어둔 포트까지 보여줍니다.
- `npm run dev → node vite`처럼 부모·자식을 한 줄로 묶습니다.

### 3. 포트 — 내가 띄운 서버

```sh
shadow ports              # 시스템·앱·에디터 포트는 숨김 (--all 로 모두)
shadow ports kill 3000    # 확인 후 종료 (-f 강제, --pid PID로 지정 · Windows는 항상 즉시 종료)
```
```
PORT   PID    KIND    PROJECT                   COMMAND                                  UPTIME  MEM     BIND
:3000  18913  dev     PDF_Summary_OCR/frontend  node vite                                26m     14.4MB  local
:5434  -      docker  pdfbrief-db               docker pgvector/pgvector:pg16            30 hours  -     local
:8000  18850  dev     PDF_Summary_OCR/backend   python uvicorn app.main:app --port 8000  26m     8.0MB   local
```

### 4. 모델 — 로컬 AI 모델

```sh
shadow models             # 메모리에 올라간 모델 + 디스크의 모델
shadow models --dup       # 여러 곳에 중복 저장된 모델
shadow models stop qwen   # Ollama/LM Studio는 언로드, 그 외는 프로세스 종료
shadow models rm <ID>     # 실행 중이 아닌 디스크 모델 삭제 (ID는 models -d 의 ID 열)
```
삭제는 Ollama면 `ollama rm`과 같은 방식(다른 모델과 공유하는 파일은 남김), Hugging Face·LM Studio·llama.cpp는 **영구 삭제**입니다. 실행 중인 모델과 LM Studio 기본 포함 모델은 지우지 않고, 이 파일을 링크로 쓰는 다른 모델이 있으면 확인 창에서 알려줍니다. TUI에서는 모델 탭 디스크 보기(`v`)에서 `x`.

Ollama · llama.cpp · LM Studio · MLX · vLLM 을 감지하고, 어느 프로젝트가 띄웠는지 보여줍니다.
Ollama와 Hugging Face 캐시에 같은 GGUF가 두 번 받아져 있으면 해시로 찾아냅니다.

Windows에서는 **GPU 메모리**로도 찾습니다. PyTorch·ONNX 등으로 직접 올린 모델도 프로세스별 VRAM과 함께 보여줍니다 (nvidia-smi가 N/A로 보여주는 경우에도):
```
RUNTIME  MODEL                          PID    MEM    PROJECT
pytorch  Qwen/Qwen3-TTS-12Hz-0.6B-Base  18300  3.5GB  AI_Streamer/services/tts
```

## 안전장치

- 조회는 부작용이 없습니다. 꺼져 있는 Docker·LM Studio를 깨우지 않고, `xcrun simctl`도 목록 조회에 쓰지 않습니다.
- 삭제는 각 매니저의 공식 명령으로만 합니다. 다시 만들 수 있는 폴더(프로젝트 의존성, DerivedData…)는 휴지통으로 옮깁니다. Windows에서 휴지통에 들어가지 않는 크기라면 영구 삭제 전에 Windows가 묻습니다.
- 현재 사용 중인 node, 실행 중인 컨테이너, Xcode.app 같은 것은 자동으로 지우지 않고 이유만 보여줍니다.
- 이름이 여러 항목에 걸리면 진행하지 않고 후보를 보여줍니다.

## 패치 내역

- [PATCH_NOTE.md 바로가기](PATCH_NOTE.md)

## 라이선스

MIT
