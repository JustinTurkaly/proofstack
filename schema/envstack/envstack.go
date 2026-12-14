// Package envstack holds the JSON Schemas for Envstack's stack file and
// health report, checked with the same validator as Proofstack's models.
// Nothing in Proofstack's own command imports it.
package envstack

import (
	"embed"
	"fmt"
	"sort"

	"github.com/JustinTurkaly/proofstack/schema"
)

//go:embed *.v1.json
var files embed.FS

// The schema ids, as envstack version reports them.
const (
	Stack   = "envstack.stack/v1"
	Report  = "envstack.report/v1"
	Factory = "envstack.factory/v1"
	Dataset = "envstack.dataset/v1"
)

// Names maps each schema id to its file, and Short maps the names the CLI
// takes (envstack schema stack) to ids.
var (
	Names = map[string]string{Stack: "stack.v1.json", Report: "report.v1.json", Factory: "factory.v1.json", Dataset: "dataset.v1.json"}
	Short = map[string]string{"stack": Stack, "report": Report, "factory": Factory, "dataset": Dataset}
)

// Raw returns a schema file by id or short name.
func Raw(id string) ([]byte, error) {
	if long, ok := Short[id]; ok {
		id = long
	}
	f, ok := Names[id]
	if !ok {
		return nil, fmt.Errorf("unknown schema %q", id)
	}
	return files.ReadFile(f)
}

// ValidateAs checks a JSON document against the named schema.
func ValidateAs(id string, doc []byte) ([]schema.Error, error) {
	b, err := Raw(id)
	if err != nil {
		return nil, err
	}
	return schema.ValidateWith(b, doc)
}

// ShortNames lists the names envstack schema takes, sorted.
func ShortNames() []string {
	out := make([]string, 0, len(Short))
	for k := range Short {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
