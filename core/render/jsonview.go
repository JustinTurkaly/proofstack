package render

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html/template"
	"io"
	"strings"
)

// jsonFoldMin is the fewest lines an object or array spans before the page
// lets the reader fold it.
const jsonFoldMin = 4

// jsonView renders a JSON body as highlighted HTML, keys in their order,
// with objects and arrays that can be folded. It needs no script: folding
// is a <details> element. ok is false when the body isn't JSON, and the
// page then shows it as plain text. Every value is escaped, and a masked
// value stays masked since it is shown as written.
func jsonView(body string) (template.HTML, bool) {
	s := strings.TrimSpace(body)
	if s == "" || (s[0] != '{' && s[0] != '[') || !json.Valid([]byte(s)) {
		return "", false
	}
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	n, err := readJSON(d)
	if err != nil {
		return "", false
	}
	var b strings.Builder
	n.write(&b, "", true)
	return template.HTML(b.String()), true
}

type jsonNode struct {
	kind  byte // '{', '[' or 0 for a scalar
	key   string
	keyed bool
	text  string // a scalar, as JSON
	class string // a scalar's highlight class
	kids  []*jsonNode
}

func readJSON(d *json.Decoder) (*jsonNode, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch v := t.(type) {
	case json.Delim:
		n := &jsonNode{kind: byte(v)}
		for d.More() {
			var key string
			if n.kind == '{' {
				kt, err := d.Token()
				if err != nil {
					return nil, err
				}
				key, _ = kt.(string)
			}
			c, err := readJSON(d)
			if err != nil {
				return nil, err
			}
			c.key, c.keyed = key, n.kind == '{'
			n.kids = append(n.kids, c)
		}
		if _, err := d.Token(); err != nil && err != io.EOF {
			return nil, err
		}
		return n, nil
	case string:
		return &jsonNode{text: quoteJSON(v), class: "js"}, nil
	case json.Number:
		return &jsonNode{text: v.String(), class: "jnum"}, nil
	case bool:
		return &jsonNode{text: fmt.Sprint(v), class: "jb"}, nil
	case nil:
		return &jsonNode{text: "null", class: "jb"}, nil
	}
	return nil, fmt.Errorf("unexpected JSON token %v", t)
}

func quoteJSON(s string) string {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(buf.String(), "\n")
}

// lines counts the lines a node takes when written out.
func (n *jsonNode) lines() int {
	if n.kind == 0 || len(n.kids) == 0 {
		return 1
	}
	l := 2
	for _, k := range n.kids {
		l += k.lines()
	}
	return l
}

func (n *jsonNode) write(b *strings.Builder, comma string, top bool) {
	esc := template.HTMLEscapeString
	key := ""
	if n.keyed {
		key = `<span class="jk">` + esc(quoteJSON(n.key)) + `</span>: `
	}
	if n.kind == 0 {
		fmt.Fprintf(b, `<div class="jl">%s<span class="%s">%s</span>%s</div>`, key, n.class, esc(n.text), comma)
		return
	}
	open, close := "{", "}"
	if n.kind == '[' {
		open, close = "[", "]"
	}
	if len(n.kids) == 0 {
		fmt.Fprintf(b, `<div class="jl">%s<span class="jp">%s%s</span>%s</div>`, key, open, close, comma)
		return
	}
	fold := !top && n.lines() >= jsonFoldMin
	if fold {
		what := "keys"
		if n.kind == '[' {
			what = "items"
		}
		if len(n.kids) == 1 {
			what = what[:len(what)-1]
		}
		fmt.Fprintf(b, `<details class="jf" open><summary class="jl">%s<span class="jp">%s</span><span class="jsum"> %d %s %s%s</span></summary>`,
			key, open, len(n.kids), what, close, comma)
	} else {
		fmt.Fprintf(b, `<div class="jl">%s<span class="jp">%s</span></div>`, key, open)
	}
	b.WriteString(`<div class="jin">`)
	for i, k := range n.kids {
		c := ","
		if i == len(n.kids)-1 {
			c = ""
		}
		k.write(b, c, false)
	}
	b.WriteString(`</div>`)
	fmt.Fprintf(b, `<div class="jl"><span class="jp">%s</span>%s</div>`, close, comma)
	if fold {
		b.WriteString(`</details>`)
	}
}
