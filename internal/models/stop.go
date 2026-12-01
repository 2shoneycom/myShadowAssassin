package models

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"github.com/2shoneycom/myShadowAssassin/internal/ports"
)

// Match finds running models by PID or by (case-insensitive) model-name substring.
func Match(running []Running, query string) []Running {
	if pid, err := strconv.Atoi(query); err == nil {
		for _, r := range running {
			if r.PID == pid {
				return []Running{r}
			}
		}
		return nil
	}
	q := strings.ToLower(query)
	var out []Running
	for _, r := range running {
		if strings.Contains(strings.ToLower(r.Model), q) {
			out = append(out, r)
		}
	}
	return out
}

// Describe says how Stop will unload the model.
func Describe(r Running) string {
	switch {
	case r.Runtime == RtOllama:
		return "Ollama에서 언로드 (서버는 유지)"
	case r.Runtime == RtLMStudio:
		return "LM Studio에서 언로드 (lms unload)"
	case r.PID > 0:
		return fmt.Sprintf("프로세스 종료 (pid %d)", r.PID)
	}
	return "종료 방법 없음"
}

// Stop unloads a model: Ollama via keep_alive=0, LM Studio via `lms unload`,
// anything else by terminating its process.
func Stop(r Running, force bool) error {
	switch {
	case r.Runtime == RtOllama:
		body, _ := json.Marshal(map[string]any{"model": r.Model, "keep_alive": 0})
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		req, _ := http.NewRequestWithContext(ctx, http.MethodPost, OllamaBase()+"/api/generate", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			if r.PID > 0 { // API unreachable but runner alive: fall back to killing it
				return ports.StopPID(r.PID, force, 3*time.Second)
			}
			return fmt.Errorf("Ollama API 호출 실패: %w", err)
		}
		resp.Body.Close()
		if resp.StatusCode != 200 {
			return fmt.Errorf("Ollama API 응답 %d", resp.StatusCode)
		}
		return nil
	case r.Runtime == RtLMStudio:
		id := r.ID
		if id == "" {
			id = r.Model
		}
		out, err := exec.Command("lms", "unload", id).CombinedOutput()
		if err != nil {
			return fmt.Errorf("lms unload: %v: %s", err, out)
		}
		return nil
	case r.PID > 0:
		return ports.StopPID(r.PID, force, 3*time.Second)
	}
	return fmt.Errorf("%s 모델은 종료할 방법이 없습니다", r.Model)
}
