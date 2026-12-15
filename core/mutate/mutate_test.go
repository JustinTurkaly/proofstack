package mutate

import (
	"fmt"
	"strings"
	"testing"
)

func TestChanges(t *testing.T) {
	src := []byte(`# a comment with == in it
def fee(days):
    if days <= 0:  # no fee == none
        return 0
    s = "a == b"
    x -> y
    total += 1.5
    return days * 25 and True
`)
	var got []string
	for _, c := range Changes("fees.py", src) {
		got = append(got, c.From+">"+c.To)
	}
	want := "<=><,0>1,0>1,*>/,25>26,and>or,True>False"
	if strings.Join(got, ",") != want {
		t.Fatalf("got %s, want %s", strings.Join(got, ","), want)
	}
	c := Changes("fees.py", src)[0]
	if c.Line != 3 || !strings.Contains(string(c.Apply(src)), "if days < 0:") {
		t.Fatalf("bad change %+v", c)
	}
}

func TestChangesBlocks(t *testing.T) {
	py := []byte("def f(a, b):\n    \"\"\"Costs true money\n    and 5 cents.\"\"\"\n    return a // 7 + b\n")
	var got []string
	for _, c := range Changes("f.py", py) {
		got = append(got, fmt.Sprintf("%d:%s>%s", c.Line, c.From, c.To))
	}
	if strings.Join(got, ",") != "4:7>8,4:+>-" {
		t.Fatalf("python: got %v", got)
	}
	goSrc := []byte("/* a == b\n   and 5 */\nx := a == 2 // c > d\ns := `x\ny < z`\n")
	got = nil
	for _, c := range Changes("f.go", goSrc) {
		got = append(got, fmt.Sprintf("%d:%s>%s", c.Line, c.From, c.To))
	}
	if strings.Join(got, ",") != "3:==>!=,3:2>3" {
		t.Fatalf("go: got %v", got)
	}
}

func TestScore(t *testing.T) {
	r := &Result{Mutants: []Mutant{
		{ID: "M1", Requirements: []string{"REQ-1", "REQ-2"}, Killed: true, KilledBy: []string{"SC-1.1"}},
		{ID: "M2", Requirements: []string{"REQ-1", "REQ-2"}, Killed: true, KilledBy: []string{"SC-1.1"}},
		{ID: "M3", Requirements: []string{"REQ-3"}, TimedOut: true, Killed: true},
	}}
	r.Score([]string{"REQ-2", "REQ-1", "REQ-3", "REQ-10"}, map[string][]string{"SC-1.1": {"REQ-1"}})
	got := ""
	for _, q := range r.Requirements {
		got += q.ID + ":" + q.Strength + " "
	}
	if got != "REQ-1:strong REQ-2:weak REQ-3:strong REQ-10:untested " || r.Status != Weak {
		t.Fatalf("got %q status %s", got, r.Status)
	}
	md := Markdown(r)
	if !strings.Contains(md, "REQ-2 is only weakly proven") || !strings.Contains(md, "2 changes no linked test caught") {
		t.Fatal(md)
	}
}

func TestSample(t *testing.T) {
	cs := make([]Change, 10)
	for i := range cs {
		cs[i].Line = i
	}
	s := Sample(cs, 3)
	if len(s) != 3 || s[0].Line != 0 || s[2].Line != 6 {
		t.Fatalf("%+v", s)
	}
}
