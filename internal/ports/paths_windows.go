package ports

const (
	foldCase       = true
	homePrivateDir = "AppData"
)

// Windows keeps the command line as one string, with quoting rules.
func splitArgs(s string) []string { return splitWindowsArgs(s) }
