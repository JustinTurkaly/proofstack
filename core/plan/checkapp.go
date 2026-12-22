package plan

import (
	"fmt"
	"strings"
)

// checkApp checks an app step: its checks are on what the test saw, each by
// a name, and one test takes all of a scenario's steps, so a test that
// stops says which steps never ran. Any other step has no shown to check.
func checkApp(path string, st, first Step, add func(path, msg, fix string)) {
	if st.Kind != KindApp || st.App == nil {
		for i, e := range st.Expect {
			if e.Subject == "shown" {
				add(fmt.Sprintf("%s.expect[%d]", path, i), "shown is what an app step's test saw", "check it in an app step")
			}
		}
		return
	}
	if first.App != nil && first.App.Test != st.App.Test {
		add(path+".app.test", fmt.Sprintf("is %s, and the scenario began in %s", st.App.Test, first.App.Test), "give each test a scenario of its own")
	}
	for i, e := range st.Expect {
		ep := fmt.Sprintf("%s.expect[%d]", path, i)
		if e.Subject != "shown" {
			add(ep+".subject", fmt.Sprintf("an app step has no %s to check", e.Subject), "check shown, by the name the test sees it under")
		} else if strings.Contains(string(e.Value), "{{") {
			add(ep+".value", "uses a variable, which a Swift test can't be given", "write the value itself")
		} else if e.Name == "" {
			add(ep+".name", "is empty", `say what was seen, by the name the test uses: see("Status", ...) is "name": "Status"`)
		}
	}
	if len(st.Capture) > 0 {
		add(path+".capture", "an app step has nothing to hand on", "remove it; the whole scenario is one Swift test, which can keep values itself")
	}
	if st.Retry != nil || st.Eventually != nil {
		add(path, "can't be tried again on its own, since the results are read after the test ran", "wait in the Swift test, with see's within, or retry the test in its test plan")
	}
}
