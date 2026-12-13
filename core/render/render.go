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

// PlanPage fills the plan template with data. live turns on the Run buttons.
func PlanPage(title string, data any, live bool) ([]byte, error) {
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
		"Title": title,
		// json.Marshal escapes <, >, & and the JS line separators,
		// so the JSON can't close the <script> tag it sits in.
		"Data": template.JS(b),
		"Live": live,
	})
	return buf.Bytes(), err
}
