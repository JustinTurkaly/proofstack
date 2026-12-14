package plan

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// Lines maps each JSON path in a document, written as the schema errors
// write it ($.scenarios[0].setup[1].block), to the line its value starts on,
// so a problem can be shown with its file and line. A document that isn't
// JSON gives what was read before the error.
func Lines(doc []byte) map[string]int {
	out := map[string]int{}
	dec := json.NewDecoder(bytes.NewReader(doc))
	line := func(off int64) int { return 1 + bytes.Count(doc[:off], []byte("\n")) }
	// lineAt is where the next value starts: after the offset the decoder
	// reports, past spaces and the , or : before it.
	lineAt := func() int {
		off := dec.InputOffset()
		for off < int64(len(doc)) && strings.IndexByte(" \t\r\n,:", doc[off]) >= 0 {
			off++
		}
		return line(off)
	}
	var walk func(path string) bool
	walk = func(path string) bool {
		at := lineAt()
		tok, err := dec.Token()
		if err != nil {
			return false
		}
		out[path] = at
		switch tok {
		case json.Delim('{'):
			for dec.More() {
				kt, err := dec.Token()
				if err != nil {
					return false
				}
				k, _ := kt.(string)
				if !walk(path + "." + k) {
					return false
				}
			}
			_, err = dec.Token()
			return err == nil
		case json.Delim('['):
			for i := 0; dec.More(); i++ {
				if !walk(fmt.Sprintf("%s[%d]", path, i)) {
					return false
				}
			}
			_, err = dec.Token()
			return err == nil
		}
		return true
	}
	walk("$")
	return out
}

// LineOf is the line of path in lines, or of the nearest enclosing path
// that has one.
func LineOf(lines map[string]int, path string) int {
	for path != "" {
		if n, ok := lines[path]; ok {
			return n
		}
		i := strings.LastIndexAny(path, ".[")
		if i <= 0 {
			break
		}
		path = path[:i]
	}
	return lines["$"]
}
