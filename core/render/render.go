// Package render turns plans and runs into self-contained HTML pages.
package render

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"html/template"
)

//go:embed templates/plan.html
var planPage string

// Meta is what a page says about itself in <meta> tags, so tools such as
// proofstack publish can list a page without reading its body.
type Meta struct {
	Page    string // "plan" or "evidence"
	Title   string
	Ticket  string
	Status  string
	Summary string
	Commit  string
	When    string // RFC 3339; when the run started (evidence only)
}

// PlanPage fills the plan template with data. live turns on the Run buttons.
func PlanPage(meta Meta, data any, live bool) ([]byte, error) {
	meta.Page = "plan"
	b, err := json.Marshal(data)
	if err != nil {
		return nil, err
	}
	t, err := template.New("plan").Delims("[[", "]]").Parse(planPage)
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	err = t.Execute(&buf, map[string]any{
		"Title": meta.Title,
		"Meta":  meta,
		// json.Marshal escapes <, >, & and the JS line separators,
		// so the JSON can't close the <script> tag it sits in.
		"Data": template.JS(b),
		"Live": live,
	})
	return buf.Bytes(), err
}
