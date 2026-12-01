package models

import (
	"os"
	"path/filepath"
)

// defaultLlamaCache is where llama.cpp caches models fetched with -hf:
// %LOCALAPPDATA%\llama.cpp on Windows.
func defaultLlamaCache(home string) string {
	if d := os.Getenv("LOCALAPPDATA"); d != "" {
		return filepath.Join(d, "llama.cpp")
	}
	return filepath.Join(home, "AppData", "Local", "llama.cpp")
}
