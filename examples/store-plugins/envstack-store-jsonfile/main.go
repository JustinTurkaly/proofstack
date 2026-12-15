// Command envstack-store-jsonfile is a sample store plugin: it keeps
// records as JSON lines in a folder, one file per path. A stack points a
// component at it with a jsonfile:///abs/folder address, and a Proofstack
// data step reads it with store "jsonfile". docs/store-plugins.md is the
// protocol it speaks.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
)

type request struct {
	Protocol int            `json:"protocol"`
	URL      string         `json:"url"`
	Path     string         `json:"path,omitempty"`
	Key      string         `json:"key,omitempty"`
	Record   map[string]any `json:"record,omitempty"`
}

var rePath = regexp.MustCompile(`^[a-z0-9_]+$`)

func main() {
	if len(os.Args) != 2 {
		fail(2, "usage: envstack-store-jsonfile describe|insert|read|clear|schema")
	}
	action := os.Args[1]
	if action == "describe" {
		answer(map[string]any{"protocol": 1, "kind": "jsonfile", "actions": []string{"insert", "read", "clear", "schema"},
			"sample": map[string]any{"name": "Acme", "plan": "pro"}})
		return
	}
	var req request
	if err := json.NewDecoder(os.Stdin).Decode(&req); err != nil {
		fail(2, "the request isn't JSON: "+err.Error())
	}
	file, err := fileFor(req)
	if err != nil {
		refuse(err.Error(), "")
	}
	switch action {
	case "insert":
		recs, err := load(file)
		if err != nil {
			fail(2, err.Error())
		}
		rec := req.Record
		if _, ok := rec["name"].(string); !ok {
			refuse("a record needs a name", "name")
		}
		if _, ok := rec["id"]; !ok {
			rec["id"] = strconv.Itoa(len(recs) + 1)
		}
		f, err := os.OpenFile(file, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
		if err != nil {
			fail(2, err.Error())
		}
		b, _ := json.Marshal(rec)
		if _, err := f.Write(append(b, '\n')); err != nil {
			fail(2, err.Error())
		}
		f.Close()
		answer(map[string]any{"record": rec})
	case "read":
		recs, err := load(file)
		if err != nil {
			fail(2, err.Error())
		}
		out := []map[string]any{}
		for _, r := range recs {
			if req.Key == "" || fmt.Sprint(r["id"]) == req.Key {
				out = append(out, r)
			}
		}
		answer(map[string]any{"records": out})
	case "clear":
		if err := os.Remove(file); err != nil && !errors.Is(err, os.ErrNotExist) {
			fail(2, err.Error())
		}
		answer(map[string]any{})
	case "schema":
		answer(map[string]any{"schema": map[string]any{
			"store": req.Path, "kind": "jsonfile", "key": []string{"id"}, "references": []any{},
			"fields": []map[string]any{
				{"name": "id", "type": "text", "nullable": false},
				{"name": "name", "type": "text", "nullable": false},
				{"name": "plan", "type": "text", "nullable": true},
			}}})
	default:
		fail(2, "unknown action "+strconv.Quote(action))
	}
}

// fileFor is the file that holds a path's records.
func fileFor(req request) (string, error) {
	u, err := url.Parse(req.URL)
	if err != nil || u.Scheme != "jsonfile" || !filepath.IsAbs(u.Path) {
		return "", errors.New("the address must be jsonfile:///an/absolute/folder")
	}
	p := req.Path
	if p == "" {
		p = "records"
	}
	if !rePath.MatchString(p) {
		return "", fmt.Errorf("path %q must be lowercase letters, digits and _", p)
	}
	if err := os.MkdirAll(u.Path, 0o755); err != nil {
		return "", err
	}
	return filepath.Join(u.Path, p+".jsonl"), nil
}

func load(file string) ([]map[string]any, error) {
	f, err := os.Open(file)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []map[string]any
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r map[string]any
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, sc.Err()
}

func answer(v any) {
	json.NewEncoder(os.Stdout).Encode(v)
}

// refuse is the store's own no: exit 1 with the reason as JSON.
func refuse(msg, field string) {
	e := map[string]any{"message": msg}
	if field != "" {
		e["field"] = field
	}
	answer(map[string]any{"error": e})
	os.Exit(1)
}

func fail(code int, msg string) {
	fmt.Fprintln(os.Stderr, msg)
	os.Exit(code)
}
