//go:build !windows

package models

import "path/filepath"

// defaultLlamaCache is where llama.cpp caches models fetched with -hf.
func defaultLlamaCache(home string) string {
	return filepath.Join(home, "Library", "Caches", "llama.cpp")
}
