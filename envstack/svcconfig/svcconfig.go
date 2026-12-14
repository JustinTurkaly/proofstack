// Package svcconfig writes a service's config file for one instance: the
// committed file with some keys set, its comments and key order kept.
package svcconfig

import (
	"bytes"
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"go.yaml.in/yaml/v3"
)

// Formats are the config file extensions Envstack can write.
var Formats = []string{".yaml", ".yml"}

// Supported reports whether Envstack can write a config file like path.
func Supported(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, f := range Formats {
		if ext == f {
			return true
		}
	}
	return false
}

// Render returns src with each dotted key in set given its value, and
// header as a comment at the top. Keys, comments and order that set
// doesn't touch stay as they are. A key that isn't in src is added.
func Render(src []byte, set map[string]any, header string) ([]byte, error) {
	doc, err := parse(src)
	if err != nil {
		return nil, err
	}
	root := doc.Content[0]
	keys := make([]string, 0, len(set))
	for k := range set {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := setKey(root, strings.Split(k, "."), set[k]); err != nil {
			return nil, fmt.Errorf("%s: %w", k, err)
		}
	}
	if header != "" {
		lines := strings.Split(strings.TrimRight(header, "\n"), "\n")
		for i, l := range lines {
			lines[i] = "# " + l
		}
		h := strings.Join(lines, "\n")
		if doc.HeadComment != "" {
			h += "\n\n" + doc.HeadComment
		}
		doc.HeadComment = h
	}
	var buf bytes.Buffer
	enc := yaml.NewEncoder(&buf)
	enc.SetIndent(indentOf(src))
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// Missing lists the dotted keys that src doesn't have.
func Missing(src []byte, keys []string) ([]string, error) {
	doc, err := parse(src)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, k := range keys {
		if find(doc.Content[0], strings.Split(k, ".")) == nil {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out, nil
}

func parse(src []byte) (*yaml.Node, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, fmt.Errorf("isn't valid YAML: %w", err)
	}
	if doc.Kind == 0 { // an empty file
		doc = yaml.Node{Kind: yaml.DocumentNode, Content: []*yaml.Node{{Kind: yaml.MappingNode, Tag: "!!map"}}}
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, fmt.Errorf("isn't a YAML mapping at the top")
	}
	return &doc, nil
}

// lookup finds the value for the longest run of parts that names a key in
// m, so a key that itself holds dots still matches.
func lookup(m *yaml.Node, parts []string) (val *yaml.Node, used int) {
	for n := len(parts); n >= 1; n-- {
		k := strings.Join(parts[:n], ".")
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == k {
				return m.Content[i+1], n
			}
		}
	}
	return nil, 0
}

func find(m *yaml.Node, parts []string) *yaml.Node {
	v, n := lookup(m, parts)
	if v == nil || n == len(parts) {
		return v
	}
	if v.Kind != yaml.MappingNode {
		return nil
	}
	return find(v, parts[n:])
}

func setKey(m *yaml.Node, parts []string, value any) error {
	v, n := lookup(m, parts)
	if v != nil && n < len(parts) {
		if v.Kind != yaml.MappingNode {
			return fmt.Errorf("%s holds a value, not a mapping", strings.Join(parts[:n], "."))
		}
		return setKey(v, parts[n:], value)
	}
	nv := &yaml.Node{}
	if err := nv.Encode(value); err != nil {
		return err
	}
	if v == nil {
		// Not there: add the rest of the path as nested mappings.
		key := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: parts[0]}
		if len(parts) > 1 {
			child := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
			if err := setKey(child, parts[1:], value); err != nil {
				return err
			}
			nv = child
		}
		m.Content = append(m.Content, key, nv)
		return nil
	}
	nv.HeadComment, nv.LineComment, nv.FootComment = v.HeadComment, v.LineComment, v.FootComment
	if v.Kind == yaml.ScalarNode && nv.Kind == yaml.ScalarNode && nv.Tag == "!!str" &&
		(v.Style == yaml.DoubleQuotedStyle || v.Style == yaml.SingleQuotedStyle) {
		nv.Style = v.Style
	}
	if v.Kind == nv.Kind && v.Kind == yaml.SequenceNode {
		nv.Style = v.Style // keep [a, b] as flow
	}
	*v = *nv
	return nil
}

var reIndent = regexp.MustCompile(`(?m)^( +)\S`)

// indentOf is the smallest indent in src, or 2.
func indentOf(src []byte) int {
	best := 0
	for _, m := range reIndent.FindAllSubmatch(src, -1) {
		if n := len(m[1]); best == 0 || n < best {
			best = n
		}
	}
	if best < 2 || best > 8 {
		return 2
	}
	return best
}
