# 2026-12-02 — Windows 지원 7-5a: 패키지 모드 기반 (v0.13 예정)

## 요청
"패키지 작업 진행하자" → DEV_PLAN Phase 7-5. 범위가 커서 7-5a(기반·언어별 매니저) / 7-5b(Windows 매니저)로 나눴다.

사용자 결정:
- 재생성 가능한 폴더는 **Windows 휴지통**으로 보낸다(영구 삭제될 상황엔 Windows 경고 창).
- winget은 **포터블 패키지 + 캐시**만 다룬다(7-5b).

## 체크리스트
- [x] 실측: 이 PC에 있는 매니저 확인 — Python 3.12(python.org), uv(파이썬·캐시), Go, winget 포터블(syncthing·uv), Docker. node·scoop·choco·VS·NuGet은 없음
- [x] `du`: OS별 `readDir`(Windows는 `ReadDir` 메타데이터), 클러스터 올림·자리표시자·압축/sparse 처리
- [x] 휴지통: `trash_windows.go`(SHFileOperation), macOS 코드는 `trash_unix.go`로
- [x] 수집기 목록 OS별(`collectors_*.go`), brew·xcode(+CocoaPods) 빌드 태그
- [x] node·python 수집기 OS별 분리, 공통 부분(`interpItems`, `pythonToolItems`, `npmGlobals`) 추출
- [x] go·rust·java·ruby·docker 경로 OS별(`paths_*.go`), `.exe` 이름 처리
- [x] pkgs docker → `ports.DockerExe()`(조회·삭제), 프로젝트 탐색 Windows 처리
- [x] 도움말·안내 대상 목록 OS별(`pkgs.CollectorNames()`)
- [x] `platform`: Windows에서 패키지 모드 활성화
- [x] 테스트: python·node 수집기(가짜 `%LOCALAPPDATA%`/`%APPDATA%`), du 클러스터 올림, ruby gem 경로, 프로젝트 탐색 Windows 활성화, macOS 전용 테스트는 `pkgs_unix_test.go`로
- [x] 문서: ARCHITECTURE D17-4, DEV_PLAN(7-5a ✅/7-5b), DEVLOG, CLAUDE.md(경로 편집 규칙)

## 요약
**스캐너:** 기존 Windows 구현은 파일마다 `os.Lstat`을 불렀다. Windows의 디렉터리 목록은 크기와 속성을 이미 담고 있어서 `ReadDir` 결과를 그대로 쓰도록 `readDir`를 OS별로 나눴고, 약 5배 빨라졌다. 크기는 "지우면 확보되는 양"이라는 기존 원칙(D9)에 맞춰 클러스터 단위로 올림한다. 디스크에 실제로 없는 OneDrive 온라인 전용 파일은 0으로 센다.

**휴지통:** `SHFileOperation`에 `FOF_WANTNUKEWARNING`을 넣었다. shadow가 이미 확인을 받았으므로 일반 확인 창은 끄지만, 휴지통에 들어갈 수 없어 영구 삭제될 상황에서는 Windows가 경고 창을 띄운다. 조용한 영구 삭제는 막혀 있다.

**수집기:** 폴더 구조가 다른 node·python은 수집 함수만 OS별로 나누고, 패키지를 읽고 항목을 만드는 부분은 공유한다. 기본 경로만 다른 go·rust·java·ruby·docker는 경로 함수만 OS별이다.

## 검증
- Windows: `go vet`, `go test ./...` 통과 — 이제 "Phase 7-x에서 이식" skip이 하나도 없다(남은 하드링크 skip은 알려진 한계로 문구 변경). `GOOS=darwin go vet` 통과, gofmt 깨끗함.
- 테스트로 버그 발견: Windows ruby `systemGemBin`이 루트를 한 단계 덜 올라갔다(`C:\Ruby33-x64\lib\bin\gem.cmd`) → 수정.
- 실제 실행: `shadow pkg` 합계 43.3GB(프로젝트 venv 26.3GB, uv 캐시 16.1GB, go 캐시 623MB …). 첫 실행 16.5초, 이후 0.6초. 도움말 대상이 `node python go ruby rust java docker projects`로 표시된다.
- E2E(휴지통): 홈에 표식이 있는 임시 프로젝트 `shadow-e2e-proj`(package.json + node_modules 20KB)를 만들었다 → `pkg rm <ID>`에서 `n` 취소 → `-y`로 node_modules가 사라짐 → 휴지통 목록에 "원래 위치 C:\Users\…\shadow-e2e-proj"로 들어간 것을 확인 → 임시 프로젝트 삭제. 휴지통에 테스트용 node_modules(20KB)가 남아 있다.
- **macOS 실제 테스트는 못 함** — macOS 쪽 변경: 파일 분리(node·python 수집기, 휴지통, 수집기 목록, brew·xcode 빌드 태그), `du.readDir`(내용 동일), `defaultGoBuildCache` 등 경로 함수(값 동일), 프로젝트 탐색 `Type() == ModeDir`(macOS에서는 IsDir과 같음), 도움말 대상 생성. CI나 Mac에서 `make test` 필요.

## 추가: TUI 막대 버그 (사용자 제보)
- 증상(Windows PowerShell 스크린샷): 1번 탭 요약에서 선택된 첫 줄(project)의 게이지 자리가 비어 보이고 그 뒤만 하이라이트됨. 작은 값의 게이지는 `?` 상자로 보임.
- 원인: 선택 줄은 줄 전체를 반전(Reverse)한다. "█"는 셀을 글자색으로 채우는 문자라서 반전되면 배경색 블록, 즉 구멍이 된다 — macOS에도 있던 버그. `▏`(U+258F)는 이 콘솔 글꼴에 없는 글리프.
- 수정: `cursorLine`이 선택 줄에서 막대 구간만 반전하지 않는다(막대는 그대로 꽉 찬 블록). 막대 문자는 `ui.Bar`/`ui.BarBlock`/`ui.BarTick`으로 통일하고, `BarTick`은 Windows에서 ASCII `|`. CLI 막대도 같은 함수 사용.
- 테스트: `TestCursorLineKeepsBarSolid`(막대·작은 값·막대 없는 줄). TUI 실제 화면은 사용자 확인 필요.

## 남은 이슈
- 하드링크 미검출: pnpm store가 있으면 이중 계산될 수 있다(이 PC에는 pnpm 없음).
- 휴지통 용량을 넘는 삭제에서 경고 창이 뜨는 흐름은 실측하지 않았다.
- node·conda·pyenv-win·nvm 등은 이 PC에 없어서 가짜 폴더 테스트로만 확인했다.
- 다음 단계: 7-5b — winget(포터블+캐시), scoop, chocolatey, Visual Studio·.NET·NuGet.
