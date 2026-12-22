package plan

import (
	"encoding/json"
	"fmt"
	"github.com/JustinTurkaly/proofstack/internal/storeplugin"
	"strings"

	"github.com/JustinTurkaly/proofstack/schema"
)

// kindField is the field each step kind must set.
var kindField = map[string]string{
	KindHTTP: "request", KindUI: "ui", KindCLI: "cli", KindWait: "wait", KindNative: "native", KindSQL: "sql", KindSeed: "seed", KindData: "data", KindLive: "live", KindSpeed: "speed", KindApp: "app",
}

// Check finds problems the schema can't see: repeated ids, waits that
// point at a missing step, and fields set for the wrong kind of step.
func Check(p *Plan) []schema.Error {
	errs := CheckBlocks(p)
	add := func(path, msg, fix string) { errs = append(errs, schema.Error{Path: path, Message: msg, Fix: fix}) }
	for i, b := range p.Blocks {
		// A block's step ids need only differ from each other: expanding
		// puts the scenario and block in front of them.
		checkSteps(p, fmt.Sprintf("$.blocks[%d]", i), b.Steps, map[string]string{}, true, add)
	}
	seen := map[string]string{}
	tests := map[string]string{} // which scenario each app test is
	for i, sc := range p.Scenarios {
		sp := fmt.Sprintf("$.scenarios[%d]", i)
		if len(sc.Steps) > 0 && sc.Steps[0].App != nil {
			if prev, dup := tests[sc.Steps[0].App.Test]; dup {
				add(sp+".steps[0].app.test", fmt.Sprintf("is already %s's test", prev), "give each scenario a test of its own")
			}
			tests[sc.Steps[0].App.Test] = sc.ID
		}
		if prev, dup := seen[sc.ID]; dup {
			add(sp+".id", fmt.Sprintf("%q is already used at %s", sc.ID, prev), "give each scenario and step its own id")
		} else {
			seen[sc.ID] = sp + ".id"
		}
		checkSteps(p, sp, sc.Steps, seen, len(sc.Setup) > 0, add)
	}
	return errs
}

// checkSteps checks one scenario's or block's steps. seen holds the ids
// used so far, which must not repeat. setup says other steps, from a block,
// may run before these, so a live client may already be connected.
func checkSteps(p *Plan, sp string, steps []Step, seen map[string]string, setup bool, add func(path, msg, fix string)) {
	earlier := map[string]bool{}
	kindOf := map[string]string{}
	lastSQL := map[string]int{} // for each step, how many sql steps came before it
	sqlCount := 0
	clients := map[string]*liveClient{}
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
		}{{"request", st.Request != nil}, {"ui", st.UI != nil}, {"cli", st.CLI != nil}, {"wait", st.Wait != nil}, {"native", st.Native != nil}, {"sql", st.SQL != nil}, {"seed", st.Seed != nil}, {"data", st.Data != nil}, {"live", st.Live != nil}, {"speed", st.Speed != nil}, {"app", st.App != nil}} {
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
				if !rowSubject(e.Subject) {
					add(path+".expect", fmt.Sprintf("a sql step has no %s to check", e.Subject), "check rows, row_count, row or column")
					break
				}
			}
			if st.SQL.Write && st.Eventually != nil {
				add(path+".eventually", "would run the write again on every read", "wait only in read-only sql steps; split the write and the check into two steps")
			}
		}
		checkRows(path, st, add)
		if st.Seed != nil {
			checkSeed(path, st, add)
		}
		if st.Data != nil {
			checkData(path, st, p, add)
		}
		if st.Live != nil {
			checkLive(path, st, clients, setup, add)
		}
		checkSpeed(path, st, clients, setup, add)
		checkApp(path, st, steps[0], add)
		if !readsRows(st.Kind) {
			for _, e := range st.Expect {
				if rowSubject(e.Subject) {
					add(path+".expect", fmt.Sprintf("%s is checked only on a sql, data or live step", e.Subject), "check it in a sql, data or live step")
					break
				}
			}
			for _, c := range st.Capture {
				if c.Subject == "row_count" || c.Subject == "row" || c.Subject == "column" {
					add(path+".capture", fmt.Sprintf("%s is captured only by a sql, data or live step", c.Subject), "capture it in a sql, data or live step")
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
		} else if st.Wait != nil && kindOf[st.Wait.Step] == KindData {
			add(path+".wait.step", fmt.Sprintf("%q is a data step, which a wait can't repeat", st.Wait.Step),
				"give the data step a retry instead")
		} else if st.Wait != nil && kindOf[st.Wait.Step] == KindSeed {
			add(path+".wait.step", fmt.Sprintf("%q is a seed step, which a wait can't repeat", st.Wait.Step),
				"point the wait at a step that reads something back")
		} else if st.Wait != nil && kindOf[st.Wait.Step] == KindLive {
			add(path+".wait.step", fmt.Sprintf("%q is a live step, which a wait can't repeat", st.Wait.Step),
				"give the live step a timeout_ms instead; its checks wait for that long")
		} else if st.Wait != nil && kindOf[st.Wait.Step] == KindSpeed {
			add(path+".wait.step", fmt.Sprintf("%q is a speed step, which a wait can't repeat", st.Wait.Step),
				"wait for the thing to be ready before the speed step")
		} else if st.Wait != nil && lastSQL[st.Wait.Step] != sqlCount {
			add(path+".wait.step", fmt.Sprintf("a sql, seed, data, live or speed step stands between %q and this wait", st.Wait.Step),
				"move the wait above it, or retry the sql or data step instead")
		}
		earlier[st.ID] = true
		kindOf[st.ID] = st.Kind
		lastSQL[st.ID] = sqlCount
		if Own(st.Kind) {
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

// checkData checks a data step: a store it can read, a connection that
// names a var, and the fields that store's read needs, and no others.
func checkData(path string, st Step, p *Plan, add func(path, msg, fix string)) {
	d := st.Data
	if !ConnectionName.MatchString(d.Connection) {
		// Never quote it: it may be an address with a password pasted in.
		add(path+".data.connection", "is not a var name", "name the var that holds the store's address (letters, digits and _), and set that var when the tests run")
	}
	for k, v := range p.Vars {
		// An address with no password in it may sit in the plan; one with
		// a password would put the password in the test files.
		if v.Name == d.Connection && (strings.Contains(v.Value, "@") || strings.Contains(strings.ToLower(v.Value), "password")) {
			add(fmt.Sprintf("$.vars[%d].value", k), fmt.Sprintf("holds a password in the address for %s, which would put it in the test files", path),
				fmt.Sprintf("remove the value and set %s from the environment or a vars file when the tests run", v.Name))
		}
	}
	need := map[string]bool{}
	switch d.Store {
	case StoreRedis:
		need["command"] = true
		if len(d.Command) == 0 {
			add(path+".data.command", "is empty", `give one read, such as ["HGETALL", "order:{{id}}"] or ["SCAN", "order:*"]`)
		} else if n, ok := RedisReads[strings.ToUpper(d.Command[0])]; !ok {
			add(path+".data.command", fmt.Sprintf("%q is not a read a data step sends", d.Command[0]), "use GET, HGET, HGETALL, SMEMBERS, LRANGE, ZRANGE, or SCAN with a key pattern")
		} else if len(d.Command) != n {
			add(path+".data.command", fmt.Sprintf("%s takes %d words, not %d", strings.ToUpper(d.Command[0]), n, len(d.Command)), "give the command and its arguments, such as [\"LRANGE\", \"queue\", \"0\", \"-1\"]")
		}
	case StoreAerospike:
		need["namespace"], need["set"], need["key"] = true, true, true
		if d.Namespace == "" || d.Set == "" {
			add(path+".data", "an Aerospike read needs namespace and set", "set namespace and set, and key to look one record up")
		}
	case StorePulsar:
		need["topic"] = true
		if d.Topic == "" {
			add(path+".data.topic", "is empty", "name the topic: orders, or tenant/namespace/topic")
		}
	case StoreWireMock:
		need["method"], need["path"] = true, true
	default:
		if !storeplugin.Valid(d.Store) {
			add(path+".data.store", fmt.Sprintf("%q is not a store a data step reads", d.Store), "use redis, aerospike, pulsar or wiremock, or a store plugin's name (lowercase letters, digits and -); read Postgres with a sql step")
			return
		}
		// Any other name is a store plugin, envstack-store-NAME on PATH
		// when the step runs. It reads a path, or one key.
		need["path"], need["key"] = true, true
	}
	for _, f := range []struct {
		name string
		set  bool
	}{{"command", len(d.Command) > 0}, {"namespace", d.Namespace != ""}, {"set", d.Set != ""}, {"key", d.Key != ""}, {"topic", d.Topic != ""}, {"method", d.Method != ""}, {"path", d.Path != ""}} {
		if f.set && !need[f.name] {
			add(path+".data."+f.name, fmt.Sprintf("is set, but the %s read doesn't use it", d.Store), "remove it")
		}
	}
	for _, e := range st.Expect {
		if !rowSubject(e.Subject) {
			add(path+".expect", fmt.Sprintf("a data step has no %s to check", e.Subject), "check rows, row_count, row or column")
			break
		}
	}
}

// readsRows says whether a kind of step gives rows to check.
func readsRows(kind string) bool { return kind == KindSQL || kind == KindData || kind == KindLive }

// rowSubject says whether a subject is one only a sql, data or live step has.
func rowSubject(s string) bool {
	return s == "rows" || s == "row_count" || s == "row" || s == "column"
}

// checkRows checks a step's rows checks and its eventually.
func checkRows(path string, st Step, add func(path, msg, fix string)) {
	if ev := st.Eventually; ev != nil {
		switch {
		case st.Kind == KindSpeed:
			add(path+".eventually", "would try until a lucky run passes", "remove it; the step already judges its middle round")
		case st.Kind == KindLive:
			add(path+".eventually", "isn't used by a live step", "set live.timeout_ms: the checks wait that long to pass")
		case st.Kind != KindSQL && st.Kind != KindData:
			add(path+".eventually", "waits only in a sql or data step", "give this step a retry instead")
		case st.Retry != nil:
			add(path+".eventually", "is set with retry, and a step waits one way", "keep eventually, which waits for a time, or retry, which counts tries")
		case ev.TimeoutMs <= 0:
			add(path+".eventually.timeout_ms", "must be more than 0", "say how long to keep reading, in milliseconds, such as 10000")
		case ev.IntervalMs < 0 || ev.IntervalMs > ev.TimeoutMs:
			add(path+".eventually.interval_ms", "must be between 0 and timeout_ms", "read again every few hundred milliseconds, such as 500")
		}
	}
	for i, c := range st.Capture {
		if len(c.Where) > 0 && c.Subject != "row_count" && c.Subject != "row" && c.Subject != "column" {
			add(fmt.Sprintf("%s.capture[%d].where", path, i), "narrows rows only for row_count, row and column", "drop where")
		}
	}
	for i, e := range st.Expect {
		ep := fmt.Sprintf("%s.expect[%d]", path, i)
		if len(e.Where) > 0 && e.Subject != "rows" {
			add(ep+".where", "narrows rows only for subject rows", "check subject rows, or drop where")
		}
		if e.Subject != "rows" {
			if e.Op == "match" || e.Op == "absent" || e.Op == "in_order" {
				add(ep+".op", fmt.Sprintf("%s checks only subject rows", e.Op), "check subject rows")
			}
			continue
		}
		if !contains(RowsOps, e.Op) {
			add(ep+".op", fmt.Sprintf("%q is not a check on rows", e.Op), "use match, in_order, exists, absent, count or is_empty")
			continue
		}
		if e.Column != "" {
			add(ep+".column", "is not used by a rows check", "name the fields in value (match) or where")
		}
		if e.Row != nil && e.Op != "match" {
			add(ep+".row", "is used only by match", "drop row, or narrow with where")
		}
		if e.Row != nil && *e.Row < 0 {
			add(ep+".row", "must be 0 or more", "count rows from 0")
		}
		switch e.Op {
		case "match":
			var obj map[string]json.RawMessage
			if json.Unmarshal(e.Value, &obj) != nil || len(obj) == 0 {
				add(ep+".value", "must be an object of the fields a row holds", `give the fields, such as {"status": "sent"}`)
			}
		case "in_order":
			var list []map[string]json.RawMessage
			ok := json.Unmarshal(e.Value, &list) == nil && len(list) >= 2
			for _, o := range list {
				ok = ok && len(o) > 0
			}
			if !ok {
				add(ep+".value", "must be a list of two or more objects, each the fields one row holds", `give them in the order they must come, such as [{"event": "joined"}, {"event": "new_msg"}]`)
			}
		case "count":
			var n float64
			if json.Unmarshal(e.Value, &n) != nil || n < 0 || n != float64(int(n)) {
				add(ep+".value", "must be a whole number of rows", "give the number of rows, such as 1")
			}
		case "exists", "absent":
			if len(e.Value) > 0 {
				add(ep+".value", fmt.Sprintf("is not used by %s", e.Op), "narrow the rows with where instead")
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
