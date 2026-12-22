package plan

import (
	"strings"
	"testing"
)

func TestCheckSpeed(t *testing.T) {
	step := func(speed, expect string) string {
		return `[{"id":"1","kind":"speed","speed":` + speed + `,"expect":` + expect + `}]`
	}
	req := `"request":{"method":"GET","url":"http://x"}`
	limit := `[{"subject":"p50","op":"at_most","value":5}]`
	join := `{"id":"0","kind":"live","live":{"actions":[{"do":"open","client":"ana","url":"ws://x"},{"do":"open","client":"ben","url":"ws://x"}]}}`
	msg := func(m string) string {
		return `[` + join + `,{"id":"1","kind":"speed","speed":{"message":` + m + `},"expect":` + limit + `}]`
	}
	for name, tc := range map[string]struct{ steps, want string }{
		"two things":       {step(`{`+req+`,"command":{"command":"x"}}`, limit), "measures 2 things"},
		"nothing":          {step(`{}`, limit), "measures 0 things"},
		"p95 of ten":       {step(`{`+req+`,"samples":10}`, `[{"subject":"p95","op":"at_most","value":5}]`), "needs 20 samples"},
		"not a limit":      {step(`{`+req+`}`, `[{"subject":"p50","op":"equals","value":5}]`), "is not a limit"},
		"turned around":    {step(`{`+req+`}`, `[{"subject":"p50","op":"at_most","value":5,"not":true}]`), "is not a limit"},
		"a status":         {step(`{`+req+`}`, `[{"subject":"status","op":"at_most","value":5}]`), "has no status"},
		"a percent":        {step(`{`+req+`}`, `[{"subject":"error_rate","op":"at_most","value":5}]`), "from 0 to 1"},
		"too much load":    {step(`{`+req+`,"concurrency":500}`, limit), "use a load testing tool"},
		"no ready sign":    {step(`{"start":{"command":"x"}}`, limit), "needs one sign"},
		"stranger hears":   {msg(`{"client":"ana","text":"{{sample}}","to":["cam"],"match":{"payload":"{{sample}}"}}`), `"cam" isn't connected`},
		"same every time":  {msg(`{"client":"ana","text":"hi","to":["ben"],"match":{"payload":"hi"}}`), "a late one could pass for the next"},
		"same each round":  {msg(`{"client":"ana","text":"hi","to":["ben"],"match":{"payload":"hi"}},"samples":1,"rounds":3,"warmup":0`), "a late one could pass for the next"},
		"match any":        {msg(`{"client":"ana","text":"{{sample}}","to":["ben"],"match":{"dir":"in"}}`), "doesn't tell one sample from another"},
		"p50 on a request": {`[{"id":"1","kind":"http","request":{"method":"GET","url":"/"},"expect":[{"subject":"p50","op":"at_most","value":5}]}]`, "only by a speed step"},
	} {
		if got := liveProblems(t, tc.steps); !strings.Contains(got, tc.want) {
			t.Errorf("%s: want %q in:\n%s", name, tc.want, got)
		}
	}
	for _, ok := range []string{step(`{`+req+`}`, `[{"subject":"p95","op":"at_most","value":5},{"subject":"error_rate","op":"at_most","value":0}]`),
		msg(`{"client":"ana","text":"{{sample}}","to":["ben"],"match":{"payload":"{{sample}}"}}`)} {
		if got := liveProblems(t, ok); got != "" {
			t.Errorf("a good plan has problems:\n%s", got)
		}
	}
}
