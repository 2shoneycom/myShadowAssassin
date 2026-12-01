# 2026-12-02 — Windows 지원 7-4: 모델 모드 (v0.12 예정)

## 요청
"다음 작업 진행하자" → DEV_PLAN Phase 7-4(모델).

사용자 결정:
- Ollama·llama.cpp·LM Studio가 아닌 엔진은 **GPU 기반 감지 포함**으로 찾는다.
- Ollama·LM Studio는 **설치하지 않는다**(단위 테스트로만 확인).

## 체크리스트
- [x] 실측: TTS 서버(python)의 GPU 메모리(PDH 카운터), 로드된 DLL, 매핑된 모델 파일 확인(임시 프로브 테스트, DLL·파일 이름만 출력, 확인 후 삭제)
- [x] `proc` Windows: `ListAll`, `OpenFiles`(매핑 뷰, NT 장치 경로 → 드라이브), `GPUMemory`(PDH), `Modules`(Toolhelp). macOS: `GPUMemory`·`Modules`는 nil, `OpenFiles`에 후보 PID 인자(무시)
- [x] 순수 함수 `dosPath`·`gpuInstancePID`를 `proc.go`로(모든 OS 테스트)
- [x] `ports.SplitCommand`·`ports.Within` export
- [x] models: 명령줄 감지·경로 처리 Windows판, Ollama/LM Studio Windows 경로, llama.cpp 캐시 경로 OS별(`stores_*.go`)
- [x] 엔진 무관 감지: 후보 → 매핑 파일 또는 VRAM ≥ 256MB → 엔진(DLL)·모델(파일/플래그), 모든 행 VRAM
- [x] 수정: 디스크 합계 줄 빈 괄호
- [x] `platform`: Windows에서 모델 모드 활성화
- [x] 테스트: `TestDetectProcess` Windows 활성화, `TestDetectProcessWindows`, `TestFramework`, `TestModelFlag`, `TestDosPath`, `TestGPUInstancePID`
- [x] 문서: PRD §3.1, ARCHITECTURE D17-3, DEV_PLAN 7-4 ✅, DEVLOG

## 요약
**설계 근거(실측):**

| 신호 | TTS 서버 (python, Qwen3-TTS on GPU) |
|---|---|
| 전용 GPU 메모리(PDH) | 3.6GB |
| 로드된 DLL | torch_cuda, c10_cuda, cudnn, onnxruntime |
| 매핑된 모델 파일 | **없음**(가중치를 GPU로 복사한 뒤 매핑을 닫음) |
| 명령줄 | `--model Qwen/Qwen3-TTS-12Hz-0.6B-Base` |

macOS의 lsof 신호에 해당하는 "매핑 파일"만으로는 PyTorch로 GPU에 올린 모델을 놓친다. 그래서 GPU 메모리를 두 번째 조건으로 넣었다. 엔진은 DLL로, 모델 이름은 플래그로 알아낸다. 반대로 llama.cpp 계열처럼 CPU로 mmap하는 경우는 매핑 파일 신호가 잡는다(E2E로 확인).

**공통 코드 유지:** GPU·DLL은 데이터 출처만 OS별이다(macOS는 nil). 감지 흐름은 하나의 코드라서 macOS 결과는 기존과 같다. macOS에서 이 경로에 들어오는 프로세스는 항상 모델 파일을 쥐고 있어서 모델 이름도 파일에서 나온다.

## 검증
- Windows: `go vet`, `go test ./...` 통과(모델 관련 Windows skip 해제), `GOOS=darwin go vet` 통과, gofmt 깨끗함.
- 실제 실행: `shadow models` → `pytorch · Qwen/Qwen3-TTS-12Hz-0.6B-Base · 18300 · 3.5GB · AI_Streamer/services/tts`, 0.38초. 처음 대화에서 nvidia-smi로 "누가 올렸는지 모르던" GPU 4.2GB의 정체가 표시된다.
- E2E(직접 만든 `shadow_e2e_mmap.py`: 더미 `.gguf`를 mmap): `python · shadow_e2e_model.gguf`로 감지 → `models stop <PID>`에서 `n` 취소 → `-y` 종료, 목록에서 사라짐. 더미 파일 삭제.
- 디스크: HF 캐시에 `refs`만 남은 중단된 다운로드(FunAudioLLM/Fun-CosyVoice3) 1건이 0B로 표시됨 — 실제 상태와 일치.
- **macOS 실제 테스트는 못 함** — macOS 쪽 변경: 명령줄 분리를 `ports.SplitCommand`(macOS는 공백 분리 그대로)로, 경로 접두사 비교를 `ports.Within`으로(대소문자 구분은 macOS에서 그대로), `OpenFiles` 인자 추가(동작 동일), 합계 줄 빈 괄호 수정. CI나 Mac에서 `make test` 필요.

## 남은 이슈
- Ollama·LM Studio는 설치하지 않아(사용자 결정) Windows 실측이 없다. 명령줄·경로 처리는 단위 테스트로만 확인했다.
- 표준 캐시 밖에 받은 모델(이 PC의 Qwen3-TTS 가중치)은 디스크 목록에 나오지 않는다 → "흩어진 모델 파일 탐색" 후속 과제.
- GPU 신호는 개발 프로세스(dev/service/other)만 본다. 앱(Program Files)이 GPU에 모델을 올린 경우는 대상이 아니다.
- 다음 단계: 7-5 패키지 모드(du 보완, 언어별 매니저 Windows 경로, winget·scoop·chocolatey·VS/NuGet, 휴지통).
