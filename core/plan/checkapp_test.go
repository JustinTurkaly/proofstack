package plan

import (
	"strings"
	"testing"
)

func TestCheckApp(t *testing.T) {
	step := func(id, test, rest string) string {
		return `{"id":"` + id + `","kind":"app","app":{"test":"` + test + `"}` + rest + `}`
	}
	for name, tc := range map[string]struct{ steps, want string }{
		"two tests":     {`[` + step("1", "A/testA", "") + `,` + step("2", "A/testB", "") + `]`, "a scenario of its own"},
		"a status":      {`[` + step("1", "A/testA", `,"expect":[{"subject":"status","op":"equals","value":200}]`) + `]`, "has no status"},
		"no name":       {`[` + step("1", "A/testA", `,"expect":[{"subject":"shown","op":"equals","value":"Sent"}]`) + `]`, "is empty"},
		"a variable":    {`[` + step("1", "A/testA", `,"expect":[{"subject":"shown","name":"x","op":"equals","value":"{{user}}"}]`) + `]`, "can't be given"},
		"retry":         {`[` + step("1", "A/testA", `,"retry":{"count":2}`) + `]`, "wait in the Swift test"},
		"shown on http": {`[{"id":"1","kind":"http","request":{"method":"GET","url":"/"},"expect":[{"subject":"shown","name":"x","op":"exists"}]}]`, "what an app step's test saw"},
	} {
		if got := liveProblems(t, tc.steps); !strings.Contains(got, tc.want) {
			t.Errorf("%s: want %q in:\n%s", name, tc.want, got)
		}
	}
	if got := liveProblems(t, `[`+step("1", "A/testA", `,"expect":[{"subject":"shown","name":"Status","op":"equals","value":"Sent"}]`)+`]`); got != "" {
		t.Errorf("a good plan has problems:\n%s", got)
	}
}
