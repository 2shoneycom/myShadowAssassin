# 2026-12-02 — Windows 지원 7-2 후속: Docker Desktop 포트 실측 (v0.10 예정)

## 요청
"docker 깔아서 진행 가능?" → "WSL부터 설치 진행" → (재부팅) → "Docker 검증 이어서 하자"

## 체크리스트
- [x] WSL 설치: `winget install Microsoft.WSL`(관리자 권한) → 3.0.5, `wsl --install --no-distribution`(관리자 권한)으로 가상 머신 플랫폼 활성화 → 재부팅(사용자) → `wsl --status` 정상
- [x] Docker Desktop 29.10.1 설치(`winget`, 관리자 권한), 첫 실행·약관 동의(사용자)
- [x] 테스트 컨테이너 2개: `shadow-e2e-all`(`-p 18080:80`), `shadow-e2e-local`(`-p 127.0.0.1:18081:80`), 라벨 `shadow-e2e=1`
- [x] 호스트 포트 점유 프로세스 확인(netstat + tasklist), `shadow ports` / `--all` 표시 확인
- [x] 수정: 프로그램 이름 없는 명령줄 요약(wslrelay)
- [x] 수정: PATH에 docker가 없을 때 Docker Desktop 기본 위치 사용 — 조회(`docker ps`)와 종료(`docker stop`) 모두
- [x] `ports kill 18081`: `n` 취소 → `-y`로 `docker stop` → 컨테이너 Exited, 목록에서 사라짐
- [x] 테스트 컨테이너 2개·`nginx:alpine` 이미지 삭제 (남은 컨테이너·이미지 없음)
- [x] 문서: ARCHITECTURE D17-1, DEV_PLAN(7-2 후속 ✅, 7-5에 pkgs docker 항목), DEVLOG

## 요약
**호스트 포트 점유:**

| 컨테이너 포트 | 점유 프로세스 |
|---|---|
| `-p 18080:80` | `com.docker.backend.exe`: `0.0.0.0`, `[::]` / `wslrelay.exe`: `127.0.0.1`, `[::1]` |
| `-p 127.0.0.1:18081:80` | `com.docker.backend.exe`: `127.0.0.1` |

backend는 기존 Docker 백엔드 목록에 이미 있어서(`com.docker.backend`, `.exe`는 떼고 비교) 코드 변경 없이 컨테이너로 치환됐다. 기본 화면에는 `:18080 docker shadow-e2e-all nginx:alpine all`, `:18081 … local`로 나왔다. wslrelay의 loopback 중계는 같은 포트의 별도 행(app)이라 `--all`에서만 보인다.

**발견 1 — 프로그램 이름 없는 명령줄:** wslrelay의 명령줄은 `" --mode 1 --vm-id {…} --handle 2508"`처럼 프로그램 없이 옵션부터 시작했다. 그래서 요약이 `--mode 1 …`로 나왔다. Windows에서는 첫 토큰이 `-`로 시작하면 실행 파일 이름을 붙인다(`wslrelay --mode 1 …`). macOS는 로그인 셸 argv[0]이 `-zsh`라서 이 규칙을 쓰지 않는다(OS별 상수).

**발견 2 — docker CLI가 PATH에 없을 때:** Docker 설치 프로그램은 시스템 PATH에 등록하지만, 이미 열려 있던 셸에는 반영되지 않는다. 그 상태로 실행하면 `docker ps`가 실패해 컨테이너 행이 사라지고 backend 포트가 app으로 숨겨졌다. 종료 경로(`docker stop`)도 "executable file not found"로 실패했다. 둘 다 Docker Desktop 기본 위치를 쓰는 `dockerExe()`로 고쳤고, PATH에 docker가 없는 셸에서 다시 확인했다.

## 검증
- Windows: `go vet`, `go test ./...` 통과, `GOOS=darwin go vet` 통과, gofmt 깨끗함. wslrelay 요약 테스트 케이스 추가.
- 실측은 위 체크리스트대로 했다. 대상은 직접 띄운 라벨 컨테이너뿐이다.

## 남은 이슈
- Docker Desktop이 꺼진 상태에서 `docker ps`가 Desktop을 깨우지 않는지(D11)는 실측하지 않았다. Windows docker CLI는 데몬 연결 실패로 바로 끝나는 것으로 알고 있지만 확인이 필요하다.
- WSL 안에서 직접 띄운 개발 서버(wslrelay 중계)를 보여줄 방법은 여전히 후속 과제다.
- `internal/pkgs/docker.go`도 docker를 이름으로만 호출한다 → 7-5에서 `dockerExe()`를 공유한다.
- Docker Desktop과 WSL은 이 PC에 계속 설치된 상태다(사용자 결정으로 설치, 제거하지 않음).
