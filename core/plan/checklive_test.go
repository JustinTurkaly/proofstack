package plan

import (
	"encoding/json"
	"strings"
	"testing"
)

func liveProblems(t *testing.T, steps string) string {
	t.Helper()
	var p Plan
	if err := json.Unmarshal([]byte(`{"scenarios":[{"id":"S","title":"t","steps":`+steps+`}]}`), &p); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	for _, e := range Check(&p) {
		b.WriteString(e.Path + " " + e.Message + " " + e.Fix + "\n")
	}
	return b.String()
}

func TestCheckLive(t *testing.T) {
	open := `{"do":"open","client":"ana","url":"ws://x","protocol":"phoenix"}`
	call := `{"do":"open","client":"ben","url":"ws://x","protocol":"livekit","query":[{"name":"token","value":"t"}]}`
	for name, tc := range map[string]struct{ steps, want string }{
		"never connected":   {`[{"id":"1","kind":"live","live":{"actions":[{"do":"close","client":"ana"}]}}]`, `"ana" isn't connected here`},
		"opened twice":      {`[{"id":"1","kind":"live","live":{"actions":[` + open + `,` + open + `]}}]`, "already connected"},
		"after a drop":      {`[{"id":"1","kind":"live","live":{"actions":[` + open + `,{"do":"drop","client":"ana"},{"do":"join","client":"ana","topic":"a"}]}}]`, "isn't connected here"},
		"send with no way":  {`[{"id":"1","kind":"live","live":{"actions":[` + open + `,{"do":"send","client":"ana","payload":{}}]}}]`, "needs topic and event"},
		"plain needs one":   {`[{"id":"1","kind":"live","live":{"actions":[{"do":"open","client":"b","url":"ws://x"},{"do":"send","client":"b"}]}}]`, "needs payload or text"},
		"unknown do":        {`[{"id":"1","kind":"live","live":{"actions":[{"do":"poke","client":"b"}]}}]`, `"poke" is not something`},
		"stray field":       {`[{"id":"1","kind":"live","live":{"actions":[{"do":"open","client":"b","url":"ws://x","topic":"t"}]}}]`, "open doesn't use it"},
		"unlistened zero":   {`[{"id":"1","kind":"live","live":{},"expect":[{"subject":"rows","op":"count","value":0}]}]`, "set live.listen_ms"},
		"unlistened column": {`[{"id":"1","kind":"live","live":{},"expect":[{"subject":"column","column":"payload.text","op":"count","value":0}]}]`, "set live.listen_ms"},
		"unlistened 0.0":    {`[{"id":"1","kind":"live","live":{},"expect":[{"subject":"rows","op":"count","value":0.0}]}]`, "set live.listen_ms"},
		"eventually":        {`[{"id":"1","kind":"live","live":{"listen_ms":1},"eventually":{"timeout_ms":5}}]`, "set live.timeout_ms"},
		"retry":             {`[{"id":"1","kind":"live","live":{"listen_ms":1},"retry":{"count":5}}]`, "again on every try"},
		"one in order":      {`[{"id":"1","kind":"live","live":{},"expect":[{"subject":"rows","op":"in_order","value":[{"a":1}]}]}]`, "two or more objects"},
		"nothing to do":     {`[{"id":"1","kind":"live","live":{}}]`, "has no actions"},
		"a wait on it":      {`[{"id":"1","kind":"live","live":{"listen_ms":1}},{"id":"2","kind":"wait","wait":{"step":"1","timeout_ms":5}}]`, "is a live step, which a wait can't repeat"},
		"call, no way in":   {`[{"id":"1","kind":"live","live":{"actions":[{"do":"open","client":"b","url":"ws://x","protocol":"livekit","query":[{"name":"room","value":"r"}]}]}}]`, "doesn't say how to join the call"},
		"call, headers":     {`[{"id":"1","kind":"live","live":{"actions":[{"do":"open","client":"b","url":"ws://x","protocol":"livekit","headers":[{"name":"a","value":"r"}],"query":[{"name":"token","value":"r"}]}]}}]`, "open doesn't use it"},
		"call, dropped":     {`[{"id":"1","kind":"live","live":{"actions":[` + call + `,{"do":"drop","client":"ben"}]}}]`, "cuts a call"},
		"call, event":       {`[{"id":"1","kind":"live","live":{"actions":[` + call + `,{"do":"send","client":"ben","event":"e","text":"x"}]}}]`, "send doesn't use it"},
		"tone too low":      {`[{"id":"1","kind":"live","live":{"actions":[` + call + `,{"do":"play","client":"ben","tone":100}]}}]`, "must be from 200 to 4000 Hz"},
		"tone between":      {`[{"id":"1","kind":"live","live":{"actions":[` + call + `,{"do":"play","client":"ben","tone":445}]}}]`, "in tens"},
		"tone too short":    {`[{"id":"1","kind":"live","live":{"actions":[` + call + `,{"do":"play","client":"ben","tone":440,"ms":100}]}}]`, "between 500 and 60000"},
		"tone, no call":     {`[{"id":"1","kind":"live","live":{"actions":[` + open + `,{"do":"play","client":"ana","tone":440}]}}]`, "only a livekit client does"},
		"status on it":      {`[{"id":"1","kind":"live","live":{"listen_ms":1},"expect":[{"subject":"status","op":"equals","value":200}]}]`, "a live step has no status"},
	} {
		if got := liveProblems(t, tc.steps); !strings.Contains(got, tc.want) {
			t.Errorf("%s: want %q in:\n%s", name, tc.want, got)
		}
	}
	ok := `[{"id":"1","kind":"live","live":{"actions":[` + open + `,{"do":"join","client":"ana","topic":"a"},{"do":"drop","client":"ana"},` + open + `]}},
	 {"id":"2","kind":"live","live":{"actions":[{"do":"close","client":"ana"}],"listen_ms":5},"expect":[{"subject":"rows","op":"absent"}],"capture":[{"name":"x","subject":"row","row":0,"column":"event","where":{"client":"ana"}}]},
	 {"id":"3","kind":"live","live":{"actions":[` + call + `,{"do":"play","client":"ben","tone":440},{"do":"send","client":"ben","topic":"lk.chat","text":"hi"}]}}]`
	if got := liveProblems(t, ok); got != "" {
		t.Errorf("a good plan has problems:\n%s", got)
	}
}

// A scenario with a setup block may use a client the block opened.
func TestCheckLiveSetup(t *testing.T) {
	var p Plan
	if err := json.Unmarshal([]byte(`{"blocks":[{"id":"in","title":"In","steps":[{"id":"o","kind":"live","live":{"actions":[{"do":"open","client":"ana","url":"ws://x","protocol":"phoenix"}]}}]}],
	 "scenarios":[{"id":"S","title":"t","setup":[{"block":"in"}],"steps":[{"id":"1","kind":"live","live":{"actions":[{"do":"join","client":"ana","topic":"a"},{"do":"send","client":"ana","topic":"a","event":"e"}]}}]}]}`), &p); err != nil {
		t.Fatal(err)
	}
	if errs := Check(&p); len(errs) > 0 {
		t.Errorf("unexpected problems: %v", errs)
	}
	p = Plan{}
	if err := json.Unmarshal([]byte(`{"blocks":[{"id":"in","title":"In","steps":[{"id":"o","kind":"live","live":{"actions":[{"do":"open","client":"ana","url":"ws://x","protocol":"livekit","query":[{"name":"token","value":"t"}]}]}}]}],
	 "scenarios":[{"id":"S","title":"t","setup":[{"block":"in"}],"steps":[{"id":"1","kind":"live","live":{"actions":[{"do":"play","client":"ana","tone":440},{"do":"send","client":"ana","topic":"lk.chat","text":"hi"},{"do":"send","client":"ana","topic":"lk.transcription","payload":{"text":"hi"}}]}}]}]}`), &p); err != nil {
		t.Fatal(err)
	}
	if errs := Check(&p); len(errs) > 0 {
		t.Errorf("unexpected problems in a call: %v", errs)
	}
}
