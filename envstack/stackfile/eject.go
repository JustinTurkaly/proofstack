package stackfile

import (
	"bytes"
	"fmt"
	"os"

	"go.yaml.in/yaml/v3"
)

// generatedKeys are the dependency keys that only feed the generated file.
var generatedKeys = map[string]bool{
	"preset": true, "version": true, "image": true, "env": true, "ports": true,
	"volumes": true, "command": true, "healthcheck": true, "depends_on": true,
}

// Eject turns a generated stack into a layered one the repo owns: the
// generated compose file loses its header, and the stack file gains
// compose: compose.envstack.yaml and loses each dependency's container
// settings, which now live in the compose file. A compose file changed by
// hand keeps its changes. It returns the dependencies it trimmed.
func (f *File) Eject() ([]string, error) {
	if !f.Generated() {
		return nil, fmt.Errorf("names a compose file already, so there is nothing to eject")
	}
	path := f.GeneratedPath()
	want, err := f.GenerateCompose()
	if err != nil {
		return nil, err
	}
	// Keep the file on disk only when it holds hand edits; a missing or
	// stale one is replaced by what the stack file says now, so no newer
	// setting is lost when the stack file is trimmed.
	have := want
	st, err := CheckGenerated(path, want)
	if err != nil {
		return nil, err
	}
	if st == GeneratedEdited {
		if have, err = os.ReadFile(path); err != nil {
			return nil, err
		}
	}
	body := have
	if _, _, b, ok := splitHeader(have); ok {
		body = b
	}
	src, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	out, trimmed, err := ejectStack(src)
	if err != nil {
		return nil, err
	}
	head := []byte("# The compose file for this stack. Envstack wrote it first; it is the repo's own now.\n")
	if err := os.WriteFile(path, append(head, body...), 0o644); err != nil {
		return nil, err
	}
	return trimmed, os.WriteFile(f.Path, out, 0o644)
}

// ejectStack edits the stack file's YAML, keeping its comments.
func ejectStack(src []byte) ([]byte, []string, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(src, &doc); err != nil {
		return nil, nil, err
	}
	if len(doc.Content) == 0 || doc.Content[0].Kind != yaml.MappingNode {
		return nil, nil, fmt.Errorf("isn't a mapping")
	}
	root := doc.Content[0]
	var trimmed []string
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value != "dependencies" {
			continue
		}
		deps := root.Content[i+1]
		for j := 0; j+1 < len(deps.Content); j += 2 {
			d := deps.Content[j+1]
			if d.Kind != yaml.MappingNode {
				continue
			}
			var keep []*yaml.Node
			cut := false
			for k := 0; k+1 < len(d.Content); k += 2 {
				if generatedKeys[d.Content[k].Value] {
					cut = true
					continue
				}
				keep = append(keep, d.Content[k], d.Content[k+1])
			}
			if cut {
				trimmed = append(trimmed, deps.Content[j].Value)
				d.Content = keep
			}
		}
	}
	// compose: goes after name:, or first.
	at := 0
	for i := 0; i+1 < len(root.Content); i += 2 {
		if root.Content[i].Value == "name" {
			at = i + 2
		}
	}
	key := &yaml.Node{Kind: yaml.ScalarNode, Value: "compose"}
	val := &yaml.Node{Kind: yaml.ScalarNode, Value: GeneratedFile}
	root.Content = append(root.Content[:at], append([]*yaml.Node{key, val}, root.Content[at:]...)...)
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, nil, err
	}
	return out.Bytes(), trimmed, nil
}
