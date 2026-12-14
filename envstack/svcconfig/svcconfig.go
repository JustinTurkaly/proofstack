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
// m, so a key that itself holds dots still matches. With merges, keys
// brought in by a merge key (<<: *base) count too.
func lookup(m *yaml.Node, parts []string, merges bool) (val *yaml.Node, used int) {
	for n := len(parts); n >= 1; n-- {
		k := strings.Join(parts[:n], ".")
		for i := 0; i+1 < len(m.Content); i += 2 {
			if m.Content[i].Value == k && m.Content[i].Tag != "!!merge" {
				return m.Content[i+1], n
			}
		}
	}
	if !merges {
		return nil, 0
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Tag != "!!merge" {
			continue
		}
		srcs := []*yaml.Node{m.Content[i+1]}
		if srcs[0].Kind == yaml.SequenceNode {
			srcs = srcs[0].Content
		}
		for _, src := range srcs {
			if src = deref(src); src.Kind == yaml.MappingNode {
				if v, n := lookup(src, parts, true); v != nil {
					return v, n
				}
			}
		}
	}
	return nil, 0
}

// deref follows an alias (*name) to the node it names.
func deref(n *yaml.Node) *yaml.Node {
	for n != nil && n.Kind == yaml.AliasNode {
		n = n.Alias
	}
	return n
}

func find(m *yaml.Node, parts []string) *yaml.Node {
	v, n := lookup(m, parts, true)
	v = deref(v)
	if v == nil || n == len(parts) {
		return v
	}
	if v.Kind != yaml.MappingNode {
		return nil
	}
	return find(v, parts[n:])
}

// setKey sets the dotted key. A path through an alias changes the
// anchored value it names, as the file itself would read it; a key that
// a merge key brings in is set in the mapping itself, which overrides it.
func setKey(m *yaml.Node, parts []string, value any) error {
	v, n := lookup(m, parts, false)
	if v != nil && n < len(parts) {
		if d := deref(v); d.Kind == yaml.MappingNode {
			return setKey(d, parts[n:], value)
		}
		return fmt.Errorf("%s holds a value, not a mapping", strings.Join(parts[:n], "."))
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
	old := deref(v)
	nv.HeadComment, nv.LineComment, nv.FootComment = v.HeadComment, v.LineComment, v.FootComment
	nv.Anchor = v.Anchor // aliases elsewhere still name it
	if old.Kind == yaml.ScalarNode && nv.Kind == yaml.ScalarNode && nv.Tag == "!!str" {
		switch {
		case old.Tag != "!!str" && old.Tag != "" && plainTag(nv.Value) == old.Tag:
			// A port or a switch set from ${...} arrives as text; it keeps
			// the committed value's type, so 8080 stays a number.
			nv.Tag, nv.Style = old.Tag, 0
		case old.Style == yaml.DoubleQuotedStyle || old.Style == yaml.SingleQuotedStyle:
			nv.Style = old.Style
		}
	}
	if old.Kind == nv.Kind && old.Kind == yaml.SequenceNode {
		nv.Style = old.Style // keep [a, b] as flow
	}
	*v = *nv
	return nil
}

// plainTag is the type YAML gives s written without quotes.
func plainTag(s string) string {
	var n yaml.Node
	if yaml.Unmarshal([]byte(s), &n) != nil || len(n.Content) != 1 || n.Content[0].Kind != yaml.ScalarNode {
		return ""
	}
	return n.Content[0].ShortTag()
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
