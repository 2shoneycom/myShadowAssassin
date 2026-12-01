package ports

const (
	foldCase       = true
	homePrivateDir = "AppData"
	argv0Optional  = true // CreateProcess does not require the program in the command line
)

// Windows keeps the command line as one string, with quoting rules.
func splitArgs(s string) []string { return splitWindowsArgs(s) }
