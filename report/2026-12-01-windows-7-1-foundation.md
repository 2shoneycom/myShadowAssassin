# 2026-12-01 — Windows 지원 7-1: 기반 (v0.08 예정)

## 요청
"이거 Windows로도 동작하게 만들 수 있겠어?" → "천천히 진행해보자. 기존 문서 확인하고 진행."

사용자 결정: Windows 지원 진행, 작업 브랜치 `feat/windows`, Go는 winget으로 설치, 패키지 범위는 winget·scoop·chocolatey·Visual Studio/NuGet(+ 언어별 매니저), 배포 방식은 마지막 단계에서 결정.

## 체크리스트
- [x] 문서 5개·기존 보고서 검토, 작업 방식 확인
- [x] 브랜치 `feat/windows` 생성, Go 1.27.4 설치(winget)
- [x] OS별 파일 분리: `proc/signal_{unix,windows}.go`, `du/stat_{unix,windows}.go`, `models/fileid{,_unix,_windows}.go`
- [x] ports·procs·models의 종료 경로를 `proc.Terminate/Continue/Kill/Alive`로 통일, `IsZombie`를 proc으로 이동
- [x] `internal/platform`: 모드별 지원 여부, CLI 서브커맨드·TUI 탭 로더에서 안내
- [x] 버그 수정: `ports.ResolveProject` 루트 경로 무한 루프
- [x] `.gitattributes`(LF 고정), 작업 폴더 CRLF → LF
- [x] macOS 전제 테스트 Windows skip(이식 단계 표기), 심링크 테스트는 생성 실패 시 skip
- [x] 테스트 추가: `platform`(OS별 지원 판정), TUI(미지원 탭에 사유 표시)
- [x] CI: macos-latest + windows-latest 매트릭스
- [x] 문서: PRD(§3.1 Windows, 비목표에서 제외), ARCHITECTURE(기술 스펙, 디렉터리, D17), DEV_PLAN(Phase 7), DEVLOG, CLAUDE.md(컨벤션)

## 요약
**무엇을:** Windows에서 빌드·테스트가 통과하는 기반을 만들었다. 기능은 아직 없고, 네 모드 모두 "Windows에서 아직 지원하지 않습니다"로 안내한다.

**왜 이렇게:** Windows에서 빌드를 막던 곳은 `syscall.Kill`(ports, procs), `syscall.Stat_t`(du, models) 세 군데였다. 공통 로직(분류·묶기·표시)에는 손대지 않고, OS 경계만 작은 함수로 좁혀 `_unix.go`/`_windows.go`로 나눴다. 이후 단계에서는 이 함수의 Windows판만 채우면 된다.

**models 파일 식별자:** 처음에는 Windows에서 inode를 0으로 둘 생각이었으나, 코드를 보니 inode를 키로 합계를 내고 중복을 판정한다. 0으로 두면 모든 blob이 한 파일로 합쳐진다. 그래서 `GetFileInformationByHandle`(볼륨 일련번호 + 파일 인덱스, NTFS의 inode에 해당)로 바로 구현했다. 식별자를 못 얻으면 경로 해시로 대체한다. 표준 `syscall`만 써서 새 의존성은 없다.

**du 단순화:** Windows `du`는 디렉터리 항목만 읽는다(논리 크기, 하드링크 미검출, dev=0). 패키지 모드는 아직 막혀 있어 영향이 없다. 7-5에서 보완한다. 정션·심링크는 들어가지 않는다.

## 검증
- Windows(이 PC): `go vet ./...`, `go test ./...` 통과(skip 9개 + 심링크 조건부 skip 2곳), `gofmt -l .` 깨끗함.
- macOS·Linux 교차: `GOOS=darwin go build/vet ./...`, `GOOS=linux go build ./...` 통과. **macOS 실제 테스트 실행은 못 함** → CI의 macos-latest 또는 Mac에서 `make test`로 확인 필요.
- Windows 바이너리 실행: `version`, `help`, `update --check` 정상. `ports`/`procs`/`models`/`pkg`와 파이프 실행(`echo | shadow`)은 안내 문구와 exit 1.
- NTFS 파일 식별자: `TestScanDiskDuplicates`에서 (심링크 실패로 skip되기 전 실행분 기준) 중복 용량·합계 검증이 통과해 별개 파일을 정확히 구분하는 것을 확인.
- TUI: 실제 화면 실행은 하지 않았고, `TestUnsupportedModeShowsReason`(4개 탭 모두 사유 표시)으로 확인.

## 발견한 문제
- **무한 루프:** `ResolveProject`가 부모 디렉터리로 올라가다 Windows 루트(`\`)에서 `filepath.Dir`이 자기 자신을 돌려줘 멈추지 않았다. `go test`가 10분간 멈춰서 발견했다. 실제 Windows 경로(`C:\`)에서도 생길 수 있어 "부모 == 자신이면 멈춤"을 추가했다. macOS 동작은 그대로다.
- **줄바꿈:** 이 PC의 Git은 `core.autocrlf=true`라 작업 폴더 파일이 전부 CRLF였다. 그대로면 Windows CI의 gofmt 검사가 실패한다. `.gitattributes`로 LF를 고정했다.

## 동작 변화 (macOS)
- 종료 후 "살아 있음" 판정을 `proc.Alive`로 통일했다. 이전에 procs는 `kill(pid,0)`이 EPERM이면 "종료됨"으로 봤고, 이제는 ports와 같이 ESRCH일 때만 종료로 본다. 내 프로세스만 대상으로 하므로 실사용 차이는 없다.

## 남은 이슈
- `git status`에서 내용 변화 없는 파일까지 `M`으로 보인다. 줄바꿈 변환 뒤 stat 캐시가 갱신되지 않은 것이며, `git diff` 기준 실제 변경은 22개 파일(문서 포함)과 새 파일 10개다. `git update-index --refresh`(인덱스 stat만 갱신)로 정리된다.
- CI는 `main`/`dev` push와 PR에서만 실행된다. `feat/windows` push만으로는 돌지 않으니 PR을 열어야 Windows·macOS 결과를 볼 수 있다.
- README의 "macOS 전용" 문구는 실제 기능이 이식될 때 바꾼다.
- 다음 단계: 7-2 포트(`GetExtendedTcpTable`, 프로세스 정보, Windows 분류 규칙, 종료 방식 결정).
