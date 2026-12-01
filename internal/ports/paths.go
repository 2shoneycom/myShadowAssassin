package ports

import (
	"path/filepath"
	"strings"
)

// Path helpers shared by the classifier and project resolution. foldCase and
// homePrivateDir come from paths_unix.go / paths_windows.go.

// pathKey normalizes a path for comparisons: forward slashes, and lower case
// where the filesystem ignores case (Windows: "C:\Users" == "c:\users").
func pathKey(p string) string {
	p = filepath.ToSlash(p)
	if foldCase {
		p = strings.ToLower(p)
	}
	return p
}

// within reports whether p is strictly inside dir.
func within(p, dir string) bool {
	if p == "" || dir == "" {
		return false
	}
	return strings.HasPrefix(pathKey(p), strings.TrimSuffix(pathKey(dir), "/")+"/")
}

// hasMarker reports whether p contains a "/"-separated fragment such as "/.vscode/extensions/".
func hasMarker(p, marker string) bool {
	if foldCase {
		marker = strings.ToLower(marker)
	}
	return strings.Contains(pathKey(p), marker)
}

// underHome: p is inside home, but not home itself and not the per-user
// app data folder (~/Library on macOS, ~\AppData on Windows).
func underHome(p, home string) bool {
	return within(p, home) && !within(p, filepath.Join(home, homePrivateDir)) &&
		pathKey(p) != pathKey(filepath.Join(home, homePrivateDir))
}

// ExeName is the file name without directory or ".exe": "C:\…\python.exe" → "python".
func ExeName(p string) string { return exeName(p) }

func exeName(p string) string {
	b := filepath.Base(p)
	if len(b) > 4 && strings.EqualFold(b[len(b)-4:], ".exe") {
		b = b[:len(b)-4]
	}
	return b
}

// SplitCommand splits a command line into the program and its arguments,
// with the OS's rules (Windows quoting, a missing program name).
func SplitCommand(exe, args string) (string, []string) { return splitCommand(exe, args) }

// Within reports whether path p is strictly inside dir (separator- and, on
// Windows, case-insensitive).
func Within(p, dir string) bool { return within(p, dir) }

// splitCommand splits a command line into the program and its arguments.
// The program path may contain spaces (".app/Contents/MacOS/Code Helper"): if
// the command line starts with the known executable, it is taken as one token.
func splitCommand(exe, args string) (string, []string) {
	if exe != "" && strings.HasPrefix(args, exe) {
		return exe, splitArgs(strings.TrimPrefix(args, exe))
	}
	toks := splitArgs(args)
	if len(toks) == 0 {
		return exe, nil
	}
	// A Windows command line need not start with the program
	// (wslrelay.exe: " --mode 1 --vm-id …"): an option first means it is missing.
	if argv0Optional && exe != "" && strings.HasPrefix(toks[0], "-") {
		return exe, toks
	}
	return toks[0], toks[1:]
}

// splitWindowsArgs splits a Windows command line like CommandLineToArgvW:
// whitespace separates arguments outside double quotes; 2n backslashes before
// a quote become n and the quote toggles quoting, 2n+1 become n plus a literal
// quote; "" inside quotes is a literal quote; other backslashes are literal.
func splitWindowsArgs(s string) []string {
	var out []string
	var cur strings.Builder
	inQuote, have := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '\\':
			n := 0
			for i < len(s) && s[i] == '\\' {
				n++
				i++
			}
			if i < len(s) && s[i] == '"' {
				cur.WriteString(strings.Repeat(`\`, n/2))
				if n%2 == 1 {
					cur.WriteByte('"')
				} else {
					inQuote = !inQuote
				}
			} else {
				cur.WriteString(strings.Repeat(`\`, n))
				i--
			}
			have = true
		case c == '"':
			if inQuote && i+1 < len(s) && s[i+1] == '"' {
				cur.WriteByte('"')
				i++
			} else {
				inQuote = !inQuote
			}
			have = true
		case (c == ' ' || c == '\t') && !inQuote:
			if have {
				out = append(out, cur.String())
				cur.Reset()
				have = false
			}
		default:
			cur.WriteByte(c)
			have = true
		}
	}
	if have {
		out = append(out, cur.String())
	}
	return out
}
