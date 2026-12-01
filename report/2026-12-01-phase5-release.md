# 2026-12-01 — Phase 5: 배포 준비 (v0.05 예정)

## 결정 사항 (사용자)
- 저장소: `https://github.com/2shoneycom/myShadowAssassin`
- 채널: Homebrew tap (릴리스 바이너리는 GitHub Releases에 올라가고 tap이 이를 가리킴)
- 라이선스: MIT
- brew 이름: `myshadowassassin` (명령은 `shadow`) — 공식 Homebrew의 `shadow` cask(Shadow PC 앱)와 충돌 회피

## 체크리스트
- [x] 모듈 경로 변경 `myshadowassassin` → `github.com/2shoneycom/myShadowAssassin` (import 전체 수정, 테스트 통과)
- [x] `shadow version`: ldflags 주입 + 미주입 시 VCS 정보 대체
- [x] Makefile: `build`(ldflags), `install`, `release-check`, `clean` / `.gitignore`에 `dist/`
- [x] `.goreleaser.yaml` (GoReleaser 2.20.3 스키마 기준, `goreleaser check` 통과, deprecated 없음)
- [x] `.github/workflows/release.yml`, `.github/workflows/ci.yml`
- [x] `LICENSE`(MIT), `README.md`
- [x] 스냅샷 빌드: `myshadowassassin_<ver>_macos_universal.tar.gz` = LICENSE, README.md, `shadow`(x86_64+arm64)
- [x] 생성된 cask를 임시 로컬 tap(`shadowtest/local`, `file://` URL)으로 실제 설치 → `/opt/homebrew/bin/shadow` 링크, 실행 확인 → 언인스톨·untap·다운로드 캐시 삭제
- [x] 문서: ARCHITECTURE(기술 스펙, D15), CLAUDE.md(릴리스 태그 규칙), DEV_PLAN, DEVLOG

## 검증 중 발견·수정
1. **유니버설 바이너리 이름**: 기본값이 프로젝트명(`myshadowassassin`)이라 cask의 `binary "shadow"`와 불일치 → 실제 배포했으면 설치 실패. `name_template: shadow`로 수정.
2. **quarantine 제거 훅**: `hooks.post.install`(Ruby)은 GoReleaser v2.19부터 deprecated → `install_steps`(Homebrew 선언형 `run`). Homebrew 7은 이 단계를 `sandbox-exec`로 돌리므로 `writable_paths`에 대상 파일 지정 필요(Homebrew 소스 `install_steps.rb`에서 확인).
3. **태그 형식**: 커밋 버전 `v0.05`는 semver가 아님(0 패딩) → 릴리스 태그는 `v0.5.0` 형식으로 규칙화(CLAUDE.md).

## 사용자가 할 일 (게시 절차)
아래는 외부에 공개되는 작업이라 Claude가 하지 않았습니다.

1. **이번 변경 커밋** (v0.05) 후 GitHub에 저장소 생성 & 푸시
   ```sh
   # github.com 에서 2shoneycom/myShadowAssassin 저장소 생성 (빈 저장소, README/LICENSE 추가 안 함)
   git remote add origin https://github.com/2shoneycom/myShadowAssassin.git
   git push -u origin main
   ```
2. **tap 저장소 생성**: `2shoneycom/homebrew-tap` (공개, 빈 저장소에 README 하나 정도). 이름이 꼭 `homebrew-` 로 시작해야 `brew install 2shoneycom/tap/...` 이 동작.
3. **PAT 발급**: GitHub → Settings → Developer settings → Fine-grained tokens
   - Repository access: `2shoneycom/homebrew-tap` 만
   - Permissions: Contents → Read and write
4. **시크릿 등록**: `myShadowAssassin` 저장소 → Settings → Secrets and variables → Actions → New secret
   - 이름 `HOMEBREW_TAP_GITHUB_TOKEN`, 값: 3의 토큰
5. **첫 릴리스 태그**
   ```sh
   git tag v0.5.0
   git push origin v0.5.0
   ```
   → Actions의 `release` 워크플로가 GitHub Release와 tap의 `Casks/myshadowassassin.rb`를 만듦
6. **확인**
   ```sh
   brew install 2shoneycom/tap/myshadowassassin
   shadow version   # shadow 0.5.0 (커밋, 날짜)
   ```

## 남은 이슈
- Apple 코드서명·공증 없음 → quarantine 속성 제거로 대응. Apple이 이 방식을 막으면 서명이 필요(Developer ID, 연 $99).
- `go install` 경로는 채널로 고르지 않았지만, 모듈 경로를 맞춰 두어 `go install github.com/2shoneycom/myShadowAssassin/cmd/shadow@latest` 도 동작할 것(공개 후 확인 필요).
- 첫 실제 릴리스는 아직 — CI 환경(macos-latest)에서 처음 돌 때 확인 필요.

## 추가: 첫 릴리스(v0.5.0) 실패 분석
공개 GitHub API로 확인(조회만):
- 릴리스 `v0.5.0`: 08:19 생성, 자산 2개(tar.gz 7.3MB, checksums.txt) 08:29 업로드됨.
- `release` 워크플로 run 46607282541: attempt 1 실패 → attempt 2(재실행) 실패.
- attempt 2 오류: `422 Validation Failed … already_exists` — attempt 1이 이미 올린 파일을 다시 올리려 함.
- `2shoneycom/homebrew-tap`: "This repository is empty." (커밋 0개) → attempt 1은 업로드 다음 단계인 tap 갱신에서 실패한 것으로 추정 (attempt 1 로그는 인증이 필요해 직접 확인 못 함).

조치:
- [x] `release.replace_existing_artifacts: true` — 이후 재실행은 기존 자산을 덮어씀
- [x] 액션 메이저 업그레이드 (Node 20 deprecated 경고)
- [ ] (사용자) tap 저장소에 README로 첫 커밋 만들기
- [ ] (사용자) v0.5.0 재시도 — 아래 절차
