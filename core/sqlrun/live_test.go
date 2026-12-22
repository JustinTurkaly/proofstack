package sqlrun

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/coder/websocket"

	"github.com/JustinTurkaly/proofstack/core/live"
	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func liveStep(t *testing.T, js string) plan.Step {
	t.Helper()
	var st plan.Step
	if err := json.Unmarshal([]byte(js), &st); err != nil {
		t.Fatal(err)
	}
	return st
}

func TestLiveStepMasksAndCaptures(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		_ = c.Write(r.Context(), websocket.MessageText, []byte(`{"user":{"id":7,"api_key":"hush-hush-1"},"echo":"`+r.URL.Query().Get("ticket")+`"}`))
		_, _, _ = c.Read(r.Context())
	}))
	defer srv.Close()
	vars := map[string]string{"url": srv.URL, "ticket": "tick-et-22", "id": "7"}
	mask := run.NewMasker([]string{"tick-et-22"})
	l := NewLive()
	defer l.Close()
	out, caps := l.Step(context.Background(), liveStep(t, `{"id":"S.1","kind":"live","name":"n",
	 "live":{"actions":[{"do":"open","client":"ana","url":"{{url}}","query":[{"name":"ticket","value":"{{ticket}}"}]}]},
	 "expect":[{"subject":"rows","op":"match","value":{"payload.echo":"{{ticket}}"}}],
	 "capture":[{"name":"key","subject":"row","row":0,"column":"payload.user.api_key","where":{"dir":"in"}},{"name":"uid","subject":"row","row":0,"column":"payload.user.id","where":{"dir":"in"}}]}`), vars, mask)
	if out.Status != run.Passed {
		t.Fatalf("%+v", out)
	}
	if caps["key"] != "hush-hush-1" || caps["uid"] != "7" {
		t.Errorf("captured %v", caps)
	}
	b, _ := json.Marshal(out)
	if s := string(b); strings.Contains(s, "hush") || strings.Contains(s, "tick-et") {
		t.Errorf("a secret is in the run: %s", s)
	}
	// The next step's messages start where this one's ended.
	out, _ = l.Step(context.Background(), liveStep(t, `{"id":"S.2","kind":"live","name":"n","live":{"listen_ms":20}}`), vars, mask)
	if out.Live.Earlier != 2 || len(out.Live.Messages) != 0 {
		t.Errorf("%+v", out.Live)
	}
	out, _ = l.Step(context.Background(), liveStep(t, `{"id":"S.3","kind":"live","name":"n","live":{"actions":[{"do":"send","client":"ana","text":"{{nope}}"}]}}`), vars, mask)
	if out.Status != run.Errored || !strings.Contains(out.Error, "uses {{nope}}") {
		t.Errorf("%+v", out)
	}
}

func TestInOrder(t *testing.T) {
	rows := &Rows{Columns: []string{"n", "who"}, Values: [][]any{{json.Number("1"), "a"}, {json.Number("2"), "b"}, {json.Number("3"), "a"}}}
	for want, msg := range map[string]string{
		`[{"n":1},{"n":3}]`:         "",
		`[{"n":3},{"n":1}]`:         `number 2, {"n":1}, came at row 0, too early to follow number 1`,
		`[{"n":1},{"n":9}]`:         `number 2, {"n":9}, never came`,
		`[{"who":"a"},{"who":"a"}]`: "",
	} {
		r := Expect(plan.Expect{Subject: "rows", Op: "in_order", Value: json.RawMessage(want)}, rows, run.NewMasker(nil))
		if (r.Status == run.Passed) != (msg == "") || !strings.Contains(r.Message, msg) {
			t.Errorf("%s: %s %q", want, r.Status, r.Message)
		}
	}
}

func TestLiveProblemsNamedByChecks(t *testing.T) {
	e := func(js string) []plan.Expect {
		var x plan.Expect
		if err := json.Unmarshal([]byte(js), &x); err != nil {
			t.Fatal(err)
		}
		return []plan.Expect{x}
	}
	for js, named := range map[string]bool{
		`{"subject":"rows","op":"exists","where":{"event":"closed"}}`:                                              true,
		`{"subject":"rows","op":"exists","where":{"event":"closed","client":"ben"}}`:                               false,
		`{"subject":"rows","op":"match","value":{"event":"closed"},"where":{"client":"ana"}}`:                      true,
		`{"subject":"rows","op":"absent","where":{"event":"closed"}}`:                                              false,
		`{"subject":"rows","op":"in_order","value":[{"event":"joined"},{"event":"closed","client":"ana"}]}`:        true,
		`{"subject":"rows","op":"match","value":{"payload.reason":"x"},"where":{"event":"closed"}}`:                true,
		`{"subject":"rows","op":"match","value":{"event":"message"},"where":{"client":"ana","dir":"in"}}`:          false,
		`{"subject":"rows","op":"match","value":{"payload.reason":"x","client":"ben"},"where":{"event":"closed"}}`: false,
	} {
		if got := names(e(js), live.Problem{Client: "ana", Event: live.Closed}); got != named {
			t.Errorf("%s: %v", js, got)
		}
	}
}
