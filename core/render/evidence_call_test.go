package render

import (
	"testing"

	"github.com/JustinTurkaly/proofstack/core/run"
)

func TestNoticed(t *testing.T) {
	for _, tc := range []struct{ event, body, want string }{
		{"joined", `{"who":"bot","kind":"agent"}`, "|bot joined (agent)"},
		{"left", `{"who":"ben"}`, "|ben left"},
		{"heard", `{"who":"ben","tone":440,"level_db":-13}`, "heard ben|440 Hz tone"},
		{"heard", `{"who":"ben","level_db":-13}`, "heard ben|a sound that isn't a tone"},
		{"quiet", `{"who":"ben","ms":1000}`, "|ben went quiet after 1s"},
		{"caption", `{"who":"ben","text":"one t","final":false}`, "caption so far, ben|one t"},
		{"caption", `{"who":"ben","text":"One tea.","final":true}`, "caption, ben|One tea."},
		{"text", `{"who":"ben","text":"hi"}`, "text, ben|hi"},
		{"data", `{"who":"ben","data":{"a":1}}`, `data|{"who":"ben","data":{"a":1}}`},
		{"heard", `not json`, "heard|not json"},
	} {
		e, b := noticed(run.Message{Event: tc.event, Body: tc.body})
		if got := e + "|" + b; got != tc.want {
			t.Errorf("%s %s: got %q, want %q", tc.event, tc.body, got, tc.want)
		}
	}
}
