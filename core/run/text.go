package run

import (
	"encoding/json"
	"strings"
)

// JSONValue keeps s as raw JSON when it is valid JSON, and otherwise stores
// it as a JSON string. Masking can turn a value like 4242 into •••• which is
// no longer JSON, so every masked value goes through here.
func JSONValue(s string) json.RawMessage {
	if json.Valid([]byte(s)) {
		return json.RawMessage(s)
	}
	b, _ := json.Marshal(s)
	return b
}

// LastLines keeps the last n lines of s: the useful end of a tool's output.
func LastLines(s string, n int) string {
	l := strings.Split(strings.TrimRight(s, "\n"), "\n")
	if len(l) > n {
		l = l[len(l)-n:]
	}
	return strings.Join(l, "\n")
}
