package plan

import (
	"fmt"

	"github.com/JustinTurkaly/proofstack/schema"
)

// kindField is the field each step kind must set.
var kindField = map[string]string{
	KindHTTP: "request", KindUI: "ui", KindCLI: "cli", KindWait: "wait", KindNative: "native", KindSQL: "sql",
}

// Check finds problems the schema can't see: repeated ids, waits that
// point at a missing step, and fields set for the wrong kind of step.
func Check(p *Plan) []schema.Error {
	var errs []schema.Error
	add := func(path, msg, fix string) { errs = append(errs, schema.Error{Path: path, Message: msg, Fix: fix}) }
	seen := map[string]string{}
	for i, sc := range p.Scenarios {
		sp := fmt.Sprintf("$.scenarios[%d]", i)
		if prev, dup := seen[sc.ID]; dup {
			add(sp+".id", fmt.Sprintf("%q is already used at %s", sc.ID, prev), "give each scenario and step its own id")
		} else {
			seen[sc.ID] = sp + ".id"
		}
		earlier := map[string]bool{}
		for j, st := range sc.Steps {
			path := fmt.Sprintf("%s.steps[%d]", sp, j)
			if prev, dup := seen[st.ID]; dup {
				add(path+".id", fmt.Sprintf("%q is already used at %s", st.ID, prev), "give each scenario and step its own id")
			} else {
				seen[st.ID] = path + ".id"
			}
			for _, f := range []struct {
				name string
				set  bool
			}{{"request", st.Request != nil}, {"ui", st.UI != nil}, {"cli", st.CLI != nil}, {"wait", st.Wait != nil}, {"native", st.Native != nil}, {"sql", st.SQL != nil}} {
				if f.set && kindField[st.Kind] != f.name {
					add(path+"."+f.name, fmt.Sprintf("is set, but the step's kind is %q", st.Kind),
						fmt.Sprintf("remove %q, or change kind to the one that uses it", f.name))
				}
			}
			if st.SQL != nil {
				for k, v := range p.Vars {
					if v.Name == st.SQL.Connection && v.Value != "" {
						add(fmt.Sprintf("$.vars[%d].value", k), fmt.Sprintf("holds the connection string for %s, which would put it in the test files", path),
							fmt.Sprintf("remove the value and set %s from the environment or a vars file when the tests run", v.Name))
					}
				}
				for _, e := range st.Expect {
					if e.Subject != "row_count" && e.Subject != "row" && e.Subject != "column" {
						add(path+".expect", fmt.Sprintf("a sql step has no %s to check", e.Subject), "check row_count, row or column")
						break
					}
				}
			}
			if st.Wait != nil && !earlier[st.Wait.Step] {
				add(path+".wait.step", fmt.Sprintf("%q is not an earlier step in this scenario", st.Wait.Step),
					"point it at a step above this one in the same scenario")
			}
			earlier[st.ID] = true
		}
	}
	return errs
}
