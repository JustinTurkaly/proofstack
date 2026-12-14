package infer

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// Render writes a draft as a factories file, with each guess as a
// comment beside its field.
func Render(d *Draft) []byte {
	var b strings.Builder
	fmt.Fprintf(&b, "# Drafted by envstack data infer from %s. Edit it freely: infer never\n", d.From)
	b.WriteString("# writes over this file unless you pass --force. Lines marked \"guess\"\n")
	b.WriteString("# are values infer wasn't sure of; envstack data lint checks the file\n")
	b.WriteString("# against the live schemas.\n")
	for _, f := range d.Factories {
		b.WriteString("\n" + f.Name + ":\n")
		fmt.Fprintf(&b, "  description: %s\n", scalar(f.Description))
		if f.Via != "" {
			fmt.Fprintf(&b, "  via: %s\n", f.Via)
		}
		fmt.Fprintf(&b, "  store: %s\n", scalar(f.Store))
		if f.Key != "" {
			fmt.Fprintf(&b, "  key: %s\n", scalar(f.Key))
		}
		if len(f.Fields) == 0 {
			b.WriteString("  fields: {}\n")
		} else {
			b.WriteString("  fields:\n")
		}
		for _, fl := range f.Fields {
			line := "    " + key(fl.Name) + ": " + flow(fl.Value)
			if fl.Guess != "" {
				line += "  # guess: " + oneLine(fl.Guess)
			}
			b.WriteString(line + "\n")
		}
		if f.Via == "api" {
			b.WriteString("  request:\n")
			fmt.Fprintf(&b, "    method: %s\n", f.Method)
			fmt.Fprintf(&b, "    path: %s\n", scalar(f.Path))
			parts := make([]string, len(f.Body))
			for i, p := range f.Body {
				parts[i] = key(p) + ": " + quote("${"+snake(p)+"}")
			}
			fmt.Fprintf(&b, "    body: { %s }\n", strings.Join(parts, ", "))
			if len(f.Capture) > 0 {
				parts = parts[:0]
				for _, c := range f.Capture {
					parts = append(parts, key(c[0])+": "+quote(c[1]))
				}
				fmt.Fprintf(&b, "  capture: { %s }\n", strings.Join(parts, ", "))
			}
		}
	}
	return []byte(b.String())
}

var plainRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9 _./@-]*$`)

// scalar writes a string plain when YAML reads it back as the same string.
func scalar(s string) string {
	switch strings.ToLower(s) {
	case "true", "false", "yes", "no", "on", "off", "null", "y", "n", "~":
		return quote(s)
	}
	if plainRe.MatchString(s) && !strings.HasSuffix(s, " ") && !strings.Contains(s, " #") {
		return s
	}
	return quote(s)
}

func quote(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

func key(s string) string {
	if regexp.MustCompile(`^[a-z_][a-z0-9_]*$`).MatchString(s) && scalar(s) == s {
		return s
	}
	return quote(s)
}

// flow writes a value in YAML flow style, which is safe on one line.
func flow(v any) string {
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		if plainRe.MatchString(x) && scalar(x) == x && !strings.ContainsAny(x, ":") {
			return x
		}
		return quote(x)
	case bool, int, int64, float64:
		return fmt.Sprint(x)
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = flow(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case map[string]any:
		if len(x) == 0 {
			return "{}"
		}
		ks := make([]string, 0, len(x))
		for k := range x {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		parts := make([]string, len(ks))
		for i, k := range ks {
			parts[i] = key(k) + ": " + flow(x[k])
		}
		return "{ " + strings.Join(parts, ", ") + " }"
	}
	b, _ := json.Marshal(v)
	return string(b)
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }
