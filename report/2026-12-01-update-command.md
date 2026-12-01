# 2026-12-01 — `shadow update` + 버전 규칙 분리 (v0.07 예정)

## 발단
사용자가 `shadow update`를 시도 → 명령 없음 → 출력된 도움말에 procs가 없어 "도움말 누락"으로 보임.
확인 결과 소스 문제가 아니었다:
- 실행된 `shadow`는 `/opt/homebrew/Caskroom/myshadowassassin/0.5.0/shadow` (0.5.0, procs 추가 전 빌드)
- v0.6.0은 정상 배포됨 (Release + tap cask `version "0.6.0"`)
- 로컬 brew의 tap 사본이 갱신되지 않아 `brew info`가 0.5.0을 최신으로 인식 → `brew update` 필요

## 체크리스트
- [x] CLAUDE.md: 커밋 두 자리 / 릴리스 태그 세 자리 semver(변경 성격 기준), Claude는 태그 번호 제안만
- [x] `internal/update`: GitHub `releases/latest` 조회, semver 비교(pre-release·dev 처리), 설치 방식 판별(brew/go install/소스), 소유 brew 경로
- [x] `shadow update [--check]` (cmd/shadow/update.go), 도움말·README
- [x] 테스트: 버전 비교, 설치 방식 판별(심링크·/private/var), API 응답(httptest)
- [x] 실행 검증: 소스 빌드(이미 최신), 구버전 빌드 `--check`, 가짜 Caskroom + 가짜 brew로 update→upgrade 흐름과 업그레이드 후 새 버전 확인
- [x] 문서: ARCHITECTURE D15, DEV_PLAN Phase 5 완료, DEVLOG

## 발견·수정
- 업그레이드 후 자기 경로(`Caskroom/…/0.5.0/shadow`)로 버전을 물으면 그 폴더가 지워져 실패 → `<prefix>/bin/shadow` 링크로 확인.
- macOS 임시 경로 `/var` ↔ `/private/var` 심링크 때문에 GOPATH 비교가 어긋남 → 양쪽 다 실제 경로로 비교.

## 사용자 안내
- 지금 설치된 0.5.0에는 `shadow update`가 없으니 이번 한 번은 직접: `brew update && brew upgrade myshadowassassin`
- 다음 릴리스 태그 제안: `v0.7.0` (새 기능 `update` 포함 → 마이너)
