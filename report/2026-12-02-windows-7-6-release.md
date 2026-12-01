# 2026-12-02 — Windows 지원 7-6: 배포 준비 (v0.14 예정)

## 요청
"배포진행하자. 일단 main에 합칠까?"

사용자 결정:
- feat/windows → main은 **PR로 CI(macOS·Windows) 확인 후 병합**. Windows 작업 중 macOS에서 테스트를 실제로 돌린 적이 없어서, PR CI가 첫 macOS 검증이다.
- **7-5b(Windows 패키지 매니저) 전에 먼저 릴리스**.
- Windows 배포는 **Scoop 버킷**.

## 체크리스트
- [x] 브랜치 상태 확인: `origin/main`에 사용자 README 커밋 1개(59d0b3e), feat/windows와 v0.07에서 갈라짐, `git merge-tree`로 충돌 없음 확인
- [x] `.goreleaser.yaml`: `shadow-windows` 빌드, Windows zip, `scoops`, `ids`로 채널 분리(유니버설·tar.gz·cask = shadow / zip·scoop = shadow-windows)
- [x] release.yml: `SCOOP_BUCKET_GITHUB_TOKEN`
- [x] `update.Detect`: `MethodScoop` + 테스트, `shadow update`의 Scoop 경로·Windows 안내
- [x] goreleaser 2.20.3 설치(winget) → `check`, 스냅샷 빌드
- [x] 문서: PRD §3.1(배포 결정), ARCHITECTURE(기술 스펙·D15 Windows 배포), DEV_PLAN 7-6, DEVLOG
- [x] README Windows 설치 — 사용자가 `git merge origin/main` 후 수정: 소개·지원 OS, Scoop 설치, `shadow update`, 소스 빌드(Windows), 패키지(Windows 범위·하드링크), 프로세스 상태, 포트 종료, 모델 GPU 감지 예시, 휴지통 안전장치

## 검증
- `goreleaser check` 통과. 스냅샷 빌드(`--snapshot --skip=publish`) 39초: `macos_universal.tar.gz`, `windows_amd64.zip`, `windows_arm64.zip`, cask, scoop 매니페스트 생성. before 훅 `go mod tidy`·`go test ./...`가 Windows에서 통과(go.mod 변경 없음).
- 매니페스트: `architecture.64bit`/`arm64`가 각 Windows zip, `bin: shadow.exe`. cask는 macOS tar.gz만.
- zip 내용: `shadow.exe`, LICENSE, README.md. `dist\…\shadow.exe version` 실행 확인. macOS 바이너리는 x86_64+arm64 유니버설.
- `shadow update`(소스 빌드): Scoop 설치 안내 출력 확인. `TestDetect`에 Scoop 경로 두 경우(기본·`$SCOOP`) 추가, 통과.
- Scoop으로 실제 설치·업데이트하는 과정은 릴리스 뒤에만 확인할 수 있다(이 PC에는 Scoop이 없음).

## PR CI 결과 (사용자 제보)
- macOS: 통과 — v0.08~v0.13 Windows 작업의 첫 macOS 실제 검증.
- windows-latest: `TestDetect` 실패("symlink into Caskroom: source"). `Detect`가 `"/Caskroom/myshadowassassin/"`를 `/`로만 찾아서, Windows 경로(`\`)의 Caskroom 링크를 못 알아봤다. 이 케이스는 심링크가 필요하다. 이 PC는 개발자 모드가 꺼져 있어 7-1 이후 계속 건너뛰어졌고, 관리자 권한인 CI 러너에서 처음 실행됐다.
- 수정: `filepath.ToSlash(exe)`로 비교. 백슬래시 경로로 재현하는 임시 테스트로 확인 후 삭제, 전체 테스트 통과.
- 교훈: "심링크 생성 실패 시 skip"인 테스트는 로컬 Windows에서는 검증되지 않는다 — CI Windows가 유일한 검증처.

## 사용자가 할 일 (순서)
1. GitHub에 `2shoneycom/scoop-bucket` 저장소를 만들고 **README 등 커밋 1개 이상** 넣는다(빈 저장소면 v0.5.0 tap 때처럼 갱신이 실패한다).
2. 기존 tap용 fine-grained PAT에 `scoop-bucket` 저장소 Contents 읽기/쓰기 권한을 추가하거나 새 PAT를 만들고, 본 저장소 시크릿 `SCOOP_BUCKET_GITHUB_TOKEN`에 등록한다.
3. feat/windows에서 `git merge origin/main`을 실행한다(충돌 없음). 그다음 Claude가 README를 수정한다.
4. 커밋(v0.14)하고 push → PR(feat/windows → main) CI 확인 → 병합.
5. 태그 `v0.8.0`(새 기능 → 마이너) 푸시 → 릴리스 워크플로가 실행된다.
6. Windows에서 `scoop bucket add 2shoneycom https://github.com/2shoneycom/scoop-bucket` → `scoop install myshadowassassin` → `shadow version`으로 확인한다.

## 남은 이슈
- Windows 코드서명이 없다. Scoop 경로는 문제가 없지만 브라우저로 받은 zip은 SmartScreen 경고가 날 수 있다.
- 첫 Windows 릴리스에는 Windows 패키지 매니저 목록(7-5b)이 빠져 있다 → 릴리스 노트에 적는다.
