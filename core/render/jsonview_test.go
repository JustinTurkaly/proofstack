package render

import (
	"strings"
	"testing"
)

func TestJSONView(t *testing.T) {
	body := `{"id":"o-1","total":12.5,"paid":true,"note":null,"token":"••••","items":[{"sku":"a<b>","qty":2},{"sku":"c","qty":1}],"tags":[]}`
	out, ok := jsonView(prettyBody(body))
	if !ok {
		t.Fatal("JSON body not taken as JSON")
	}
	s := string(out)
	for _, want := range []string{
		`<span class="jk">&#34;id&#34;</span>: <span class="js">&#34;o-1&#34;</span>,`,
		`<span class="jnum">12.5</span>`,
		`<span class="jb">true</span>`,
		`<span class="jb">null</span>`,
		`<span class="js">&#34;••••&#34;</span>`, // a masked value stays masked
		`&#34;a&lt;b&gt;&#34;`,                   // escaped
		`<details class="jf" open>`,              // the items array folds
		`<span class="jsum"> 2 items ],</span>`,
		`<span class="jp">[]</span>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("view lacks %q:\n%s", want, s)
		}
	}
	if strings.Index(s, "id") > strings.Index(s, "items") {
		t.Error("keys out of order")
	}
	for _, notJSON := range []string{"", "plain text", `{"cut": "short`, `"just a string"`, `{"token": ••••}`} {
		if _, ok := jsonView(notJSON); ok {
			t.Errorf("%q taken as JSON", notJSON)
		}
	}
}
