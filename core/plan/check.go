package plan

import (
	"fmt"

	"github.com/JustinTurkaly/proofstack/schema"
)

// kindField is the field each step kind must set.
var kindField = map[string]string{
	KindHTTP: "request", KindUI: "ui", KindCLI: "cli", KindWait: "wait", KindNative: "native", KindSQL: "sql", KindSeed: "seed",
}

// Check finds problems the schema can't see: repeated ids, waits that
// point at a missing step, and fields set for the wrong kind of step.
func Check(p *Plan) []schema.Error {
	errs := CheckBlocks(p)
	add := func(path, msg, fix string) { errs = append(errs, schema.Error{Path: path, Message: msg, Fix: fix}) }
	for i, b := range p.Blocks {
		// A block's step ids need only differ from each other: expanding
		// puts the scenario and block in front of them.
		checkSteps(p, fmt.Sprintf("$.blocks[%d]", i), b.Steps, map[string]string{}, add)
	}
	seen := map[string]string{}
	for i, sc := range p.Scenarios {
		sp := fmt.Sprintf("$.scenarios[%d]", i)
		if prev, dup := seen[sc.ID]; dup {
			add(sp+".id", fmt.Sprintf("%q is already used at %s", sc.ID, prev), "give each scenario and step its own id")
		} else {
			seen[sc.ID] = sp + ".id"
		}
		checkSteps(p, sp, sc.Steps, seen, add)
	}
	return errs
}

// checkSteps checks one scenario's or block's steps. seen holds the ids
// used so far, which must not repeat.
func checkSteps(p *Plan, sp string, steps []Step, seen map[string]string, add func(path, msg, fix string)) {
	earlier := map[string]bool{}
	kindOf := map[string]string{}
	lastSQL := map[string]int{} // for each step, how many sql steps came before it
	sqlCount := 0
	for j, st := range steps {
		path := fmt.Sprintf("%s.steps[%d]", sp, j)
		if prev, dup := seen[st.ID]; dup {
			add(path+".id", fmt.Sprintf("%q is already used at %s", st.ID, prev), "give each scenario and step its own id")
		} else {
			seen[st.ID] = path + ".id"
		}
		for _, f := range []struct {
			name string
			set  bool
		}{{"request", st.Request != nil}, {"ui", st.UI != nil}, {"cli", st.CLI != nil}, {"wait", st.Wait != nil}, {"native", st.Native != nil}, {"sql", st.SQL != nil}, {"seed", st.Seed != nil}} {
			if f.set && kindField[st.Kind] != f.name {
				add(path+"."+f.name, fmt.Sprintf("is set, but the step's kind is %q", st.Kind),
					fmt.Sprintf("remove %q, or change kind to the one that uses it", f.name))
			}
		}
		if st.SQL != nil {
			if !ConnectionName.MatchString(st.SQL.Connection) {
				// Never quote it: it may be a connection string pasted in.
				add(path+".sql.connection", "is not a var name", "name the var that holds the connection string (letters, digits and _), and set that var when the tests run")
			}
			if st.SQL.Write && st.Retry != nil {
				add(path+".retry", "would run the write again on every try", "retry only read-only sql steps; split the write and the check into two steps")
			}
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
		if st.Seed != nil {
			checkSeed(path, st, add)
		}
		if st.Kind != KindSQL {
			for _, e := range st.Expect {
				if e.Subject == "row_count" || e.Subject == "row" || e.Subject == "column" {
					add(path+".expect", fmt.Sprintf("%s is checked only on a sql step", e.Subject), "check it in a sql step")
					break
				}
			}
			for _, c := range st.Capture {
				if c.Subject == "row_count" || c.Subject == "row" || c.Subject == "column" {
					add(path+".capture", fmt.Sprintf("%s is captured only by a sql step", c.Subject), "capture it in a sql step")
					break
				}
			}
		}
		if st.Wait != nil && !earlier[st.Wait.Step] {
			add(path+".wait.step", fmt.Sprintf("%q is not an earlier step in this scenario", st.Wait.Step),
				"point it at a step above this one in the same scenario")
		} else if st.Wait != nil && kindOf[st.Wait.Step] == KindSQL {
			add(path+".wait.step", fmt.Sprintf("%q is a sql step, which a wait can't repeat", st.Wait.Step),
				"give the sql step a retry instead")
		} else if st.Wait != nil && kindOf[st.Wait.Step] == KindSeed {
			add(path+".wait.step", fmt.Sprintf("%q is a seed step, which a wait can't repeat", st.Wait.Step),
				"point the wait at a step that reads something back")
		} else if st.Wait != nil && lastSQL[st.Wait.Step] != sqlCount {
			add(path+".wait.step", fmt.Sprintf("a sql or seed step stands between %q and this wait", st.Wait.Step),
				"move the wait above the sql or seed step, or retry the sql step instead")
		}
		earlier[st.ID] = true
		kindOf[st.ID] = st.Kind
		lastSQL[st.ID] = sqlCount
		if st.Kind == KindSQL || st.Kind == KindSeed {
			sqlCount++
		}
	}
}

// checkSeed checks a seed step: a factory or a dataset, and nothing a
// seed step can't do.
func checkSeed(path string, st Step, add func(path, msg, fix string)) {
	sd := st.Seed
	switch {
	case sd.Factory == "" && sd.Dataset == "":
		add(path+".seed", "names neither a factory nor a dataset", "set factory (envstack data factories lists them) or dataset (envstack data datasets)")
	case sd.Factory != "" && sd.Dataset != "":
		add(path+".seed", "names both a factory and a dataset", "use one seed step for each")
	case sd.Dataset != "" && (sd.Count != 0 || len(sd.Set) > 0 || sd.As != ""):
		add(path+".seed", "gives count, set or as with a dataset, which only a factory takes", "remove them, or make records from a factory instead")
	}
	if sd.Count < 0 {
		add(path+".seed.count", "is below zero", "make 1 or more records")
	}
	if sd.As != "" && !SeedName.MatchString(sd.As) {
		add(path+".seed.as", "is not usable in a var name", "use letters, digits and _, starting with a letter")
	}
	if len(st.Expect) > 0 {
		add(path+".expect", "a seed step passes when Envstack makes the data, so it has nothing to check", "check what was written in a sql step after it")
	}
	if len(st.Capture) > 0 {
		add(path+".capture", "a seed step hands on its record's fields itself", "use {{AS_FIELD}} in later steps, and set as to name them")
	}
	if st.Retry != nil {
		add(path+".retry", "would make the data again on every try", "remove the retry")
	}
}
