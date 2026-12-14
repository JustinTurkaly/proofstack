package replay

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/replay/dlv"
	"github.com/JustinTurkaly/proofstack/core/run"
)

func str(name, val string) dlv.Variable {
	return dlv.Variable{Name: name, Type: "string", Kind: dlv.KindString, Value: val, Len: int64(len(val))}
}

func TestRenderMasks(t *testing.T) {
	r := Renderer{Mask: run.NewMasker([]string{"s3cret-value-228"})}
	cases := []struct {
		v    dlv.Variable
		want string
	}{
		// a secret name is masked whatever its value
		{str("apiToken", "anything"), run.Masked},
		{str("dbPassword", "x"), run.Masked},
		// a secret value is masked under any name
		{str("header", "Bearer s3cret-value-228"), `"Bearer ` + run.Masked + `"`},
		// a password in a URL
		{str("dsn", "postgres://app:hunter2@db:5432/x"), run.Masked},
		{str("target", "postgres://app:hunter2@db:5432/x"), `"postgres://app:` + run.Masked + `@db:5432/x"`},
		// bytes show only their length
		{dlv.Variable{Name: "sum", Type: "[32]uint8", Kind: dlv.KindArray, Len: 32}, "[]byte (len 32)"},
		{dlv.Variable{Name: "body", Type: "[]uint8", Kind: dlv.KindSlice, Len: 5, Base: 1}, "[]byte (len 5)"},
		// a named byte slice, told by its items
		{dlv.Variable{Name: "raw", Type: "encoding/json.RawMessage", Kind: dlv.KindSlice, Len: 3, Base: 1,
			Children: []dlv.Variable{{Kind: dlv.KindUint8, Type: "uint8", Value: "115"}, {Kind: dlv.KindUint8, Type: "uint8", Value: "51"}, {Kind: dlv.KindUint8, Type: "uint8", Value: "99"}}}, "json.RawMessage (len 3)"},
		// a slice of a named byte type keeps its values
		{dlv.Variable{Name: "days", Type: "[]main.Weekday", Kind: dlv.KindSlice, Len: 1, Base: 1,
			Children: []dlv.Variable{{Kind: dlv.KindUint8, Type: "main.Weekday", Value: "Monday (1)"}}}, "[Monday (1)]"},
		// signing keys are masked, a cache key isn't
		{str("signingKey", "k-123456"), run.Masked},
		{str("cacheKey", "user:42"), `"user:42"`},
		// a nil interface and a nil slice
		{dlv.Variable{Name: "err", Type: "error", Kind: dlv.KindInterface, Children: []dlv.Variable{{Kind: 0, Type: "void"}}}, "nil"},
		{dlv.Variable{Name: "xs", Type: "[]int", Kind: dlv.KindSlice}, "nil"},
		// junk read before a frame is set up
		{dlv.Variable{Name: "xs", Type: "[]int", Kind: dlv.KindSlice, Len: 2, Base: 1, Children: []dlv.Variable{{Unreadable: "bad"}, {Kind: dlv.KindInt, Value: "1"}}}, "<unreadable>"},
		{dlv.Variable{Name: "n", Kind: dlv.KindInt, Unreadable: "gone"}, "<unreadable>"},
	}
	for _, c := range cases {
		got := r.Var(c.v, false)
		if got.Value != c.want {
			t.Errorf("%s = %q, want %q", c.v.Name, got.Value, c.want)
		}
		if strings.Contains(got.Value, "s3cret") || strings.Contains(got.Value, "hunter2") {
			t.Errorf("%s leaked a secret: %q", c.v.Name, got.Value)
		}
	}
}

func TestRenderCutsLongValues(t *testing.T) {
	r := Renderer{Mask: run.NewMasker(nil)}
	got := r.Var(str("note", strings.Repeat("é", 200)), false).Value
	if !strings.HasSuffix(got, "…") || len(got) > MaxValueLen+len("…") {
		t.Fatalf("not cut to %d bytes: %d %q", MaxValueLen, len(got), got)
	}
	if strings.ContainsRune(strings.TrimSuffix(got, "…"), '�') {
		t.Fatalf("cut through a character: %q", got)
	}
}

func TestCheckAddr(t *testing.T) {
	for _, ok := range []string{"127.0.0.1:2345", "localhost:2345", "[::1]:2345"} {
		if err := CheckAddr(ok); err != nil {
			t.Errorf("%s: %v", ok, err)
		}
	}
	for _, bad := range []string{"10.0.0.5:2345", "0.0.0.0:2345", "db.internal:2345", "2345"} {
		if err := CheckAddr(bad); err == nil {
			t.Errorf("%s: want an error", bad)
		}
	}
}

func planStep(id, method, url string) plan.Step {
	return plan.Step{ID: id, Kind: "http", Request: &plan.Request{Method: method, URL: url}}
}

func TestMatch(t *testing.T) {
	p := &plan.Plan{Scenarios: []plan.Scenario{{ID: "SC-1", Steps: []plan.Step{
		planStep("SC-1.1", "POST", "{{base_url}}/orders"),
		planStep("SC-1.2", "GET", "{{base_url}}/orders/{{order_id}}"),
		planStep("SC-1.3", "POST", "{{base_url}}/orders"),
		planStep("SC-1.4", "GET", "http://localhost:8096/orders/{{order_id}}?full=1"),
	}}}}
	rp := &Replay{Service: "demo", Requests: []Request{
		{Seq: 1, Method: "POST", Path: "/orders", Stops: make([]Stop, 3)},
		{Seq: 2, Method: "GET", Path: "/orders/ord-1", Stops: make([]Stop, 2)},
		// sent with the header, so it goes to SC-1.4 though SC-1.2 matches its path first
		{Seq: 3, Method: "GET", Path: "/orders/ord-1", StepHeader: "SC-1.4"},
		{Seq: 4, Method: "POST", Path: "/orders"},
		{Seq: 5, Method: "GET", Path: "/orders/ord-1/extra"},
	}}
	refs := Match(rp, p, ".proofstack/replay/demo.json")
	want := map[string]int{"SC-1.1": 1, "SC-1.2": 2, "SC-1.4": 3, "SC-1.3": 4}
	if len(refs) != len(want) {
		t.Fatalf("got %d links, want %d: %+v", len(refs), len(want), refs)
	}
	for id, seq := range want {
		if refs[id].Seq != seq {
			t.Errorf("%s linked to seq %d, want %d", id, refs[id].Seq, seq)
		}
	}
	if rp.Requests[2].MatchedBy != ByHeader || rp.Requests[0].MatchedBy != ByPath {
		t.Errorf("matched_by: %q %q", rp.Requests[2].MatchedBy, rp.Requests[0].MatchedBy)
	}
	if rp.Requests[4].Step != "" {
		t.Errorf("a longer path matched %s", rp.Requests[4].Step)
	}
	if refs["SC-1.1"].Stops != 3 || refs["SC-1.1"].File != ".proofstack/replay/demo.json" {
		t.Errorf("ref: %+v", refs["SC-1.1"])
	}

	rep := &run.Report{Scenarios: []run.Scenario{{ID: "SC-1", Steps: []run.Step{{ID: "SC-1.1"}, {ID: "SC-1.5"}}}}}
	Link(rep, refs)
	if rep.Scenarios[0].Steps[0].Replay == nil || rep.Scenarios[0].Steps[1].Replay != nil {
		t.Errorf("Link: %+v", rep.Scenarios[0].Steps)
	}
}

func TestWriteReadCheck(t *testing.T) {
	path := filepath.Join(t.TempDir(), "demo.json")
	in := &Replay{Schema: Schema, Service: "demo", Module: "example.com/m", Requests: []Request{
		{Seq: 1, Method: "GET", Path: "/", Stops: []Stop{{N: 0, Func: "main.f", File: "main.go", Line: 3}}},
	}}
	if err := Write(path, in); err != nil {
		t.Fatal(err)
	}
	out, err := Read(path)
	if err != nil {
		t.Fatal(err)
	}
	if out.Find(1) == nil || out.Find(2) != nil {
		t.Fatalf("Find: %+v", out.Requests)
	}
	if errs := Check(out); len(errs) != 0 {
		t.Fatalf("Check on a good replay: %v", errs)
	}
	out.Requests = append(out.Requests, Request{Seq: 1, Stops: []Stop{{N: 1}}})
	if errs := Check(out); len(errs) != 2 {
		t.Fatalf("want a repeated seq and a stop out of order, got %v", errs)
	}
}

func TestRemaskCapturedSecret(t *testing.T) {
	r := &Replay{
		Requests: []Request{{Path: "/orders/cap-tok-9999", Stops: []Stop{{Vars: []Var{
			{Name: "t", Value: `"cap-tok-9999"`},
			{Name: "long", Value: `"` + strings.Repeat("a", 100) + "cap-tok…"},
		}}}}},
		Sources: map[string]*Source{"main.go": {First: 1, Lines: []string{`const t = "cap-tok-9999"`}}},
	}
	Remask(r, run.NewMasker([]string{"cap-tok-9999"}))
	req := r.Requests[0]
	if req.Path != "/orders/"+run.Masked {
		t.Errorf("path = %q", req.Path)
	}
	for _, v := range req.Stops[0].Vars {
		if strings.Contains(v.Value, "cap-tok") || !v.Masked {
			t.Errorf("%s = %q masked=%v", v.Name, v.Value, v.Masked)
		}
	}
	if l := r.Sources["main.go"].Lines[0]; strings.Contains(l, "cap-tok") {
		t.Errorf("source line kept the secret: %q", l)
	}
}

func TestWindowKeepsLinesNearStops(t *testing.T) {
	all := make([]string, 900)
	for i := range all {
		all[i] = "line"
	}
	all[9] = `db := "postgres://app:hunter2@db/x"`
	want := map[int]bool{}
	for _, at := range []int{10, 900} {
		for l := at - sourceContext; l <= at+sourceContext; l++ {
			want[l] = true
		}
	}
	src := window(all, want, run.NewMasker(nil))
	if src.First != 10-sourceContext || len(src.Lines) != 900-src.First+1 {
		t.Fatalf("window %d+%d", src.First, len(src.Lines))
	}
	if got := src.Lines[500-src.First]; got != "" {
		t.Errorf("line 500 is far from every stop but kept: %q", got)
	}
	if got := src.Lines[10-src.First]; strings.Contains(got, "hunter2") {
		t.Errorf("URL password kept in source: %q", got)
	}
}

func TestCheckAddrLocalhost(t *testing.T) {
	if err := CheckAddr("localhost:2345"); err != nil {
		t.Skipf("localhost is not loopback on this machine: %v", err)
	}
}

func TestPathPatternAbsoluteURL(t *testing.T) {
	if re := pathPattern("http://127.0.0.1:8096/orders/{{token}}"); !re.MatchString("/orders/" + run.Masked) {
		t.Fatalf("pattern %s doesn't match a masked segment", re)
	}
}
