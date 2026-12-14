package stackfile

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// lines maps a JSON path, as the schema validator writes it
// ($.services.api.ready), to the line it came from.
type lines map[string]int

// at returns the line for path, or for the nearest parent that has one.
func (l lines) at(path string) int {
	for path != "" {
		if n, ok := l[path]; ok {
			return n
		}
		i := strings.LastIndexAny(path, ".[")
		if i <= 0 {
			break
		}
		path = path[:i]
	}
	return l["$"]
}

var reYAMLLine = regexp.MustCompile(`line (\d+)`)

// parseYAML reads one YAML document into plain values (maps, slices,
// strings, json.Number, bools, nil) and the line of every value.
func parseYAML(b []byte) (any, lines, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, nil, err
	}
	l := lines{}
	if doc.Kind == 0 || len(doc.Content) == 0 {
		return nil, l, nil
	}
	budget := maxNodes
	v, err := toValue(doc.Content[0], "$", l, 0, &budget)
	return v, l, err
}

// yamlLine pulls the line number out of a YAML error, or 0.
func yamlLine(err error) int {
	if m := reYAMLLine.FindStringSubmatch(err.Error()); m != nil {
		n, _ := strconv.Atoi(m[1])
		return n
	}
	return 0
}

// maxNodes caps the values one file may expand to, so aliases that refer to
// aliases can't make a small file take all the memory.
const maxNodes = 200000

// yamlMessage is a YAML error without its "yaml: line N:" prefix, since
// problems carry the line themselves.
func yamlMessage(err error) string {
	m := strings.TrimPrefix(err.Error(), "yaml: ")
	return reYAMLPrefix.ReplaceAllString(m, "")
}

var reYAMLPrefix = regexp.MustCompile(`^line \d+: `)

func toValue(n *yaml.Node, path string, l lines, depth int, budget *int) (any, error) {
	if depth > 100 {
		return nil, fmt.Errorf("line %d: nested too deeply", n.Line)
	}
	if *budget--; *budget < 0 {
		return nil, fmt.Errorf("line %d: expands to too many values; check the aliases (*name)", n.Line)
	}
	if _, seen := l[path]; !seen {
		l[path] = n.Line
	}
	switch n.Kind {
	case yaml.AliasNode:
		return toValue(n.Alias, path, l, depth+1, budget)
	case yaml.DocumentNode:
		if len(n.Content) == 0 {
			return nil, nil
		}
		return toValue(n.Content[0], path, l, depth+1, budget)
	case yaml.SequenceNode:
		out := make([]any, 0, len(n.Content))
		for i, c := range n.Content {
			v, err := toValue(c, fmt.Sprintf("%s[%d]", path, i), l, depth+1, budget)
			if err != nil {
				return nil, err
			}
			out = append(out, v)
		}
		return out, nil
	case yaml.MappingNode:
		out := map[string]any{}
		// Merge keys (<<: *anchor) first, so the mapping's own keys win.
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Tag != "!!merge" {
				continue
			}
			srcs := []*yaml.Node{v}
			if v.Kind == yaml.SequenceNode {
				srcs = v.Content
			}
			for _, s := range srcs {
				m, err := toValue(s, path, l, depth+1, budget)
				if err != nil {
					return nil, err
				}
				if mm, ok := m.(map[string]any); ok {
					for mk, mv := range mm {
						out[mk] = mv
					}
				}
			}
		}
		for i := 0; i+1 < len(n.Content); i += 2 {
			k, v := n.Content[i], n.Content[i+1]
			if k.Tag == "!!merge" {
				continue
			}
			key := k.Value
			p := path + "." + key
			l[p] = k.Line
			val, err := toValue(v, p, l, depth+1, budget)
			if err != nil {
				return nil, err
			}
			out[key] = val
		}
		return out, nil
	case yaml.ScalarNode:
		switch n.ShortTag() {
		case "!!null":
			return nil, nil
		case "!!bool":
			var b bool
			if err := n.Decode(&b); err != nil {
				return nil, fmt.Errorf("line %d: %v", n.Line, err)
			}
			return b, nil
		case "!!int", "!!float":
			var f float64
			if err := n.Decode(&f); err != nil {
				return nil, fmt.Errorf("line %d: %v", n.Line, err)
			}
			if n.ShortTag() == "!!int" {
				var i int64
				if err := n.Decode(&i); err == nil {
					return json.Number(strconv.FormatInt(i, 10)), nil
				}
			}
			return json.Number(strconv.FormatFloat(f, 'g', -1, 64)), nil
		}
		return n.Value, nil
	}
	return nil, fmt.Errorf("line %d: unsupported YAML", n.Line)
}
