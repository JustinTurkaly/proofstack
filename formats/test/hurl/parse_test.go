package hurl

import (
	"strings"
	"testing"
)

func TestParseEntries(t *testing.T) {
	src := `# Orders can be refunded
#
# A paid order goes back to the card.

# Make an order
POST {{base_url}}/orders
Content-Type: application/json
{
  "sku": "{{sku}}",
  "qty": {{qty}},
  "tags": ["a", "b"]
}
HTTP 201
[Captures]
order_id: jsonpath "$.id"
[Asserts]
jsonpath "$.items" count == 1
header "Location" exists
jsonpath "$.note" not contains "fraud" # inline comment

# Refund it
POST {{base_url}}/orders/{{order_id}}/refund
[Options]
retry: 5
retry-interval: 2s
HTTP 200
Content-Type: application/json
[Asserts]
jsonpath "$.state" == "REFUNDED"
`
	s := parseLines(strings.Split(src, "\n"))
	if s.Title != "Orders can be refunded" || s.Summary != "A paid order goes back to the card." {
		t.Fatalf("title/summary: %q / %q", s.Title, s.Summary)
	}
	if len(s.Steps) != 2 {
		t.Fatalf("want 2 steps, got %d", len(s.Steps))
	}
	a, b := s.Steps[0], s.Steps[1]
	if a.What != "Make an order" || a.Method != "POST" || a.Line != 6 || a.BodyKind != "json" {
		t.Fatalf("step 1: %+v", a)
	}
	if !strings.Contains(a.Body, `"qty": {{qty}}`) || strings.Contains(a.Body, "HTTP") {
		t.Fatalf("body: %q", a.Body)
	}
	if len(a.Captures) != 1 || a.Captures[0].Name != "order_id" || a.Captures[0].From != "$.id" {
		t.Fatalf("captures: %+v", a.Captures)
	}
	want := []struct {
		target, op, value string
		line              int
	}{
		{"Status", "equals", "201", 13},
		{"number of items", "equals", "1", 17},
		{"Location header", "is present", "", 18},
		{"note", "does not contain", `"fraud"`, 19},
	}
	if len(a.Asserts) != len(want) {
		t.Fatalf("asserts: %+v", a.Asserts)
	}
	for i, w := range want {
		g := a.Asserts[i]
		if g.Target != w.target || g.Op != w.op || g.Value != w.value || g.Line != w.line {
			t.Errorf("assert %d: got %+v want %+v", i, g, w)
		}
	}
	if b.What != "Refund it" || b.Retry != "5" || b.Interval != "2s" || b.Body != "" {
		t.Fatalf("step 2: %+v", b)
	}
	if len(b.Asserts) != 3 || b.Asserts[1].Target != "Content-Type header" {
		t.Fatalf("step 2 asserts: %+v", b.Asserts)
	}
	if strings.Contains(a.Source, "# Refund it") {
		t.Fatalf("step 1 source runs into step 2: %q", a.Source)
	}
}

func TestExamplesLoad(t *testing.T) {
	p, err := LoadPlan("../../../examples/campaign-sync")
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Scenarios) != 3 || p.Steps != 7 || p.Target != "localhost:8099" {
		t.Fatalf("plan: %d scenarios, %d steps, target %q", len(p.Scenarios), p.Steps, p.Target)
	}
}

func TestActualFrom(t *testing.T) {
	cases := map[string]string{
		"   |   actual:   integer <500>\n":    "500",
		"   |   actual:   string <ACTIVE>\n":  `"ACTIVE"`,
		"   |      ^^^ actual value is <404>": "404",
	}
	for in, want := range cases {
		if got := actualFrom(in); got != want {
			t.Errorf("actualFrom(%q) = %q, want %q", in, got, want)
		}
	}
}
