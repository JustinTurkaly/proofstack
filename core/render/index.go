package render

import (
	"bytes"
	_ "embed"
	"html/template"
)

//go:embed templates/index.html
var indexPage string

var indexTmpl = template.Must(template.New("index").Parse(indexPage))

// IndexView is a list of published pages: a ticket's versions, or the
// site's tickets.
type IndexView struct {
	Title, Heading, Sub string
	Up                  string // link to the page above, if any
	Latest              []IndexLink
	Rows                []IndexRow
}

// IndexLink is a highlighted link, such as a ticket's latest plan.
type IndexLink struct{ Label, Href, Note string }

// IndexRow is one listed page.
type IndexRow struct{ Kind, Href, Title, Status, Summary, Commit, When string }

// IndexPage renders an index. Its inputs are plain strings, so it can't fail.
func IndexPage(v IndexView) []byte {
	var buf bytes.Buffer
	if err := indexTmpl.Execute(&buf, v); err != nil {
		panic(err) // a template bug, caught by the tests
	}
	return buf.Bytes()
}
