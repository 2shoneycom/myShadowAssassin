# 패치 노트

릴리스 버전별 변경 내역입니다. 최신 버전이 위에 있습니다.
업데이트는 `shadow update` 한 줄이면 됩니다 (Homebrew·Scoop 설치 기준).

---

## v0.9.0 — 2026-12-03

### 새 기능
- **디스크 모델 삭제**: 실행 중이 아닌 모델을 지울 수 있습니다.
  - CLI: `shadow models rm <ID>`. ID는 `shadow models -d`에 새로 생긴 ID 열에 있습니다.
  - TUI: 모델 탭에서 디스크 보기(`v`)로 바꾼 뒤 `x`
  - 소스별 삭제 방식:
    - Ollama: `ollama rm`과 같은 방식이라 다른 모델과 공유하는 파일은 남습니다. Ollama가 꺼져 있으면 안내만 합니다.
    - Hugging Face·LM Studio·llama.cpp: **영구 삭제**합니다(휴지통을 거치지 않음).
  - 지우지 않는 경우:
    - 메모리에 올라가 있거나, 어떤 프로세스가 파일을 열어 둔 모델
    - LM Studio에 기본 포함된 모델
    - 이름이 여러 모델에 걸릴 때. 이때는 후보 ID를 보여 줍니다.
  - 확인 창에 다음을 함께 보여 줍니다.
    - 실제로 확보되는 공간
    - 중복 모델이면 남아 있는 다른 사본
    - 이 파일을 링크로 쓰는 다른 모델

---

## v0.8.2 — 2026-12-02

### 수정
- **TUI 한글 입력 상태 대응**: 한글 입력 상태에서 단축키(r → ㄱ, q → ㅂ)를 누르면 동작하지 않고 화면이 깨지던 문제를 고쳤습니다.
  - 이제 키를 실행하지 않고 경고를 띄웁니다: `한글 입력 상태입니다 — 한/영 키로 영문으로 바꾼 뒤 다시 눌러 주세요 (ㄱ → r)`
  - 화면 맨 아래 한 줄을 비워 둬서, 입력기가 조합 중인 글자를 그려도 화면이 밀리지 않습니다.
  - 확인 창에서 `ㅛ`는 "y"로 처리하지 않습니다. 필터(`/`)에서는 한글을 그대로 입력할 수 있습니다.

---

## v0.8.1 — 2026-12-02

### 수정
- **TUI 새로고침 상태 표시**: 전에는 `r`을 누르면 "새로고침…"에서 멈춘 것처럼 보였습니다. 이제 다음과 같이 표시합니다.
  - 진행 중: `⠋ 패키지 새로고침 중… 1.2초`
  - 완료: `✓ 패키지 새로고침 완료 · 1.3초 · 15:04:05`
  - 실패: 빨간 오류 메시지
- **TUI 위쪽 줄 잘림**: 새로고침 중에 첫 줄(탭)이 화면 밖으로 밀려 사라지던 문제를 고쳤습니다.

---

## v0.8.0 — 2026-12-02

### 새 기능
- **Windows 지원** (Windows 10/11, x64 · ARM64): 4개 모드가 모두 동작합니다.
  - 설치: `scoop bucket add 2shoneycom https://github.com/2shoneycom/scoop-bucket` → `scoop install myshadowassassin`
  - 패키지: node·python·go·rust·java·ruby·Docker·프로젝트 의존성, 삭제는 Windows 휴지통으로
  - 프로세스: 실행(터미널) / 터미널 없음 / 고아 상태, 시작한 곳(VS Code·Windows Terminal 등)
  - 포트: Docker Desktop(WSL2) 컨테이너 포트 포함
  - 모델: GPU 메모리로도 감지해서, PyTorch 등으로 직접 띄운 모델도 프로세스별 VRAM과 함께 표시
  - `shadow update`가 Scoop 설치도 업데이트합니다.

### 수정
- TUI에서 선택한 줄의 크기 막대가 구멍처럼 보이던 문제
- `shadow models` 디스크 합계 줄에 빈 괄호 `()`가 보이던 문제
- 루트 경로에서 실행한 서버의 프로젝트를 찾다가 멈추던 문제

---

## v0.7.0 — 2026-12-01

### 새 기능
- **`shadow update`**: 최신 릴리스를 확인하고 바로 업데이트합니다. Homebrew로 설치했다면 `brew update && brew upgrade`를 대신 실행합니다.
  - `shadow update --check`: 확인만 합니다.

> v0.5.0에서 올라오는 경우에는 v0.5.0에 `update`가 없으므로 한 번만 `brew update && brew upgrade myshadowassassin`을 직접 실행하세요.

---

## v0.6.0 — 2026-12-01

### 새 기능
- **모드 2 — 프로세스** (`shadow procs`): 개발하다 실행해 둔 프로세스를 보여 줍니다. 예: `python main.py`, `npm run dev`, Ctrl+Z로 멈춰 둔 것
  - 상태: 실행 · 백그라운드 · 정지됨 · 터미널 없음 · 고아
  - 시작한 곳(VS Code, Terminal, tmux…), 프로젝트, 열어 둔 포트를 함께 표시
  - `shadow procs kill <PID>`: 하위 프로세스까지 함께 종료
- TUI 탭 순서 변경: **1 패키지 · 2 프로세스 · 3 포트 · 4 모델**

---

## v0.5.0 — 2026-12-01

첫 릴리스입니다.

- **패키지** (`shadow pkg`): npm·pip·brew·Xcode·Docker 등이 설치하고 쌓아 둔 것을 용량과 함께 보여 줍니다.
  - 프로젝트별 `node_modules`·`.venv` 등도 포함합니다.
  - 공식 명령으로 삭제하고, 캐시를 정리합니다.
- **포트** (`shadow ports`): 시스템·앱 포트를 빼고, 내가 띄운 개발 서버만 프로젝트와 함께 보여 줍니다.
- **모델** (`shadow models`): Ollama·llama.cpp·LM Studio·MLX의 실행 중인 모델과 디스크의 모델 파일을 보여 줍니다. 중복 다운로드도 찾아냅니다.
- **TUI** (`shadow`): 탭 화면에서 필터·정렬하고, 확인 창을 거쳐 종료하거나 삭제합니다.
- Homebrew 설치: `brew install 2shoneycom/tap/myshadowassassin`
