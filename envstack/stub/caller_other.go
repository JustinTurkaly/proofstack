//go:build !linux

package stub

// Caller can't look up processes by socket off Linux; the report names
// the caller's address instead.
func Caller(stubPort int, from string) (int, string) { return 0, "" }
