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
	p := live.Problem{Record: live.Record{Client: "ana", Conn: 1, Dir: live.State, Topic: "room:tea", Event: live.Closed, Payload: map[string]any{"code": 1011}}}
	for js, named := range map[string]bool{
		`{"op":"exists","where":{"event":"closed"}}`:                                            true,
		`{"op":"exists","where":{"event":"closed","client":"ben"}}`:                             false,
		`{"op":"exists","where":{"client":"ana"}}`:                                              false, // not about the close
		`{"op":"exists","where":{"event":"closed","topic":"room:staff"}}`:                       false,
		`{"op":"match","value":{"event":"closed"},"where":{"client":"ana"}}`:                    true,
		`{"op":"match","value":{"payload.code":1008},"where":{"event":"closed"}}`:               false,
		`{"op":"match","value":{"payload.code":1011},"where":{"event":"closed"}}`:               true,
		`{"op":"absent","where":{"event":"closed"}}`:                                            false,
		`{"op":"count","value":0,"where":{"event":"closed","payload.code":1008}}`:               false,
		`{"op":"count","value":0,"where":{"event":"closed"}}`:                                   false,
		`{"op":"count","value":1,"where":{"event":"closed"}}`:                                   true,
		`{"op":"in_order","value":[{"event":"joined"},{"event":"closed","client":"ana"}]}`:      true,
		`{"op":"in_order","value":[{"event":"joined"},{"event":"closed","payload.code":1008}]}`: false,
		`{"op":"match","value":{"event":"message"},"where":{"client":"ana","dir":"in"}}`:        false,
	} {
		var e plan.Expect
		if err := json.Unmarshal([]byte(js), &e); err != nil {
			t.Fatal(err)
		}
		e.Subject = "rows"
		if got := names([]plan.Expect{e}, p); got != named {
			t.Errorf("%s: %v", js, got)
		}
	}
}

// Secrets stay out of a run however a step ends, and out of the page's
// account of what the step does.
func TestLiveStepSecretsWhenItFails(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer c.CloseNow()
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	defer srv.Close()
	st := liveStep(t, `{"id":"S.1","kind":"live","name":"n","live":{"timeout_ms":50,"actions":[
	 {"do":"open","client":"anna","url":"`+srv.URL+`?token=literal-9","protocol":"phoenix"},
	 {"do":"join","client":"anna","topic":"a","payload":{"session_id":"sess-hunter2","token":123456789,"author":"anna","session":"anna"}}]}}`)
	l := NewLive()
	defer l.Close()
	out, _ := l.Step(context.Background(), st, nil, run.NewMasker(nil))
	b, _ := json.Marshal(out)
	said := string(b) + strings.Join(DescribeLive(*st.Live), "\n")
	if out.Status != run.Errored || strings.Contains(said, "hunter2") || strings.Contains(said, "123456789") || strings.Contains(said, "literal-9") {
		t.Errorf("%s", said)
	}
	if out.Live.Clients[0] != "anna" || out.Live.Messages[0].Client != "anna" {
		t.Errorf("a client lost its name: %s", b)
	}
	// Nothing listens here, and the dial error quotes the address.
	st = liveStep(t, `{"id":"S.2","kind":"live","name":"n","live":{"actions":[{"do":"open","client":"ben","url":"http://127.0.0.1:1/ws","query":[{"name":"q","value":"{{tok}}"}]}]}}`)
	out, _ = l.Step(context.Background(), st, map[string]string{"tok": "ab+cd/ef=="}, run.NewMasker([]string{"ab+cd/ef=="}))
	if out.Status != run.Errored || strings.Contains(out.Error, "ab%2B") {
		t.Errorf("%+v", out)
	}
}

// A dotted column reaches only into a column that holds JSON. On plain
// values it is a mistake, and must not pass as empty.
func TestDottedColumn(t *testing.T) {
	plain := &Rows{Columns: []string{"status"}, Values: [][]any{{"DRAFT"}}}
	nested := &Rows{Columns: []string{"body"}, Values: [][]any{{map[string]any{"list": []any{map[string]any{"id": "x"}}}}, {nil}}}
	zero := 0
	if r := Expect(plan.Expect{Subject: "column", Column: "status.x", Op: "is_empty"}, plain, run.NewMasker(nil)); r.Status != run.Failed || !strings.Contains(r.Message, "no column") {
		t.Errorf("%+v", r)
	}
	if r := Expect(plan.Expect{Subject: "row", Row: &zero, Column: "body.list.0.id", Op: "equals", Value: json.RawMessage(`"x"`)}, nested, run.NewMasker(nil)); r.Status != run.Passed {
		t.Errorf("%+v", r)
	}
}
