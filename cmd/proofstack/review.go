package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/sqlrun"
	"github.com/JustinTurkaly/proofstack/formats/test/hurl"
)

// reviewPlan loads the plan page's model for a test folder. The page draws
// each request the same way whatever runs it, so a curl or plugin folder is
// shown through its Plan IR written out as Hurl in a temporary folder. A
// scenario Hurl can't hold, such as one with browser steps, is drawn
// straight from the Plan IR instead, with each step's action in words.
func reviewPlan(dir string) (*hurl.Plan, error) {
	format, err := folderFormat(dir)
	if err != nil {
		return nil, err
	}
	ir, err := readTestPlan(dir, format)
	if err != nil {
		return nil, err
	}
	if format == "hurl" && !sqlrun.Has(ir) {
		return hurl.LoadPlan(dir)
	}
	_, gaps := hurl.Emit(ir)
	notHurl := map[string]bool{}
	for _, g := range gaps {
		notHurl[g.Scenario] = true
	}
	// Hurl keeps a sql or seed step as a comment block, which the page's
	// Hurl reader skips, so a scenario with one is drawn from the Plan IR.
	for _, sc := range ir.Scenarios {
		for _, st := range sc.Steps {
			if plan.Own(st.Kind) {
				notHurl[sc.ID] = true
			}
		}
	}
	sub := *ir
	sub.Scenarios = nil
	for _, sc := range ir.Scenarios {
		if !notHurl[sc.ID] {
			sub.Scenarios = append(sub.Scenarios, sc)
		}
	}
	var drawn *hurl.Plan
	if len(sub.Scenarios) > 0 {
		if drawn, err = loadAsHurl(dir, &sub); err != nil {
			return nil, err
		}
	} else {
		drawn = planHead(dir, ir)
	}
	p := *drawn
	p.Dir = filepath.ToSlash(dir)
	p.Target = targetOf(dir, ir)
	p.Scenarios, p.Steps = nil, 0
	next := 0
	for i, sc := range ir.Scenarios {
		var hs hurl.Scenario
		if !notHurl[sc.ID] {
			hs = drawn.Scenarios[next]
			next++
		} else {
			hs = irScenario(sc)
		}
		hs.N = i + 1
		p.Steps += len(hs.Steps)
		p.Scenarios = append(p.Scenarios, hs)
	}
	return &p, nil
}

// loadAsHurl writes the plan out as Hurl in a temporary folder and loads
// the page model from there, keeping the names of the folder's own files.
func loadAsHurl(dir string, ir *plan.Plan) (*hurl.Plan, error) {
	files, _ := hurl.Emit(ir)
	tmp, err := os.MkdirTemp("", "proofstack-review-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmp)
	scripts := map[string]string{} // emitted .hurl name -> the folder's file
	order := map[string]int{}      // emitted .hurl name -> the scenario's place in the plan
	for i, f := range files {
		if err := os.WriteFile(filepath.Join(tmp, f.Name), f.Data, 0o600); err != nil {
			return nil, err
		}
		if i < len(ir.Scenarios) {
			order[f.Name] = i
			if src := ir.Scenarios[i].Source; src != nil {
				scripts[f.Name] = filepath.Base(src.File)
			}
		}
	}
	if vf := plan.VarsFile(dir); vf != "" {
		if b, err := os.ReadFile(vf); err == nil {
			if err := os.WriteFile(filepath.Join(tmp, "vars.env"), b, 0o600); err != nil {
				return nil, err
			}
		}
	}
	p, err := hurl.LoadPlan(tmp)
	if err != nil {
		return nil, err
	}
	// Files load in name order, which isn't the plan's order once numbers
	// pass two digits; put the scenarios back in the plan's order.
	sort.SliceStable(p.Scenarios, func(a, b int) bool {
		return order[p.Scenarios[a].File] < order[p.Scenarios[b].File]
	})
	for i := range p.Scenarios {
		p.Scenarios[i].N = i + 1
		if s, ok := scripts[p.Scenarios[i].File]; ok {
			p.Scenarios[i].File = s
		}
	}
	return p, nil
}

// planHead is the top of the page for a plan with no scenario Hurl can hold:
// title and ticket from the Plan IR, values from the folder's vars file.
func planHead(dir string, ir *plan.Plan) *hurl.Plan {
	p := &hurl.Plan{Title: ir.Title, Ticket: ir.Ticket}
	if p.Title == "" {
		p.Title = "Test plan"
	}
	if m, err := plan.ReadMeta(dir); err == nil {
		p.Status, p.Note = m.Status, m.Note
	}
	if vf := plan.VarsFile(dir); vf != "" {
		if vars, err := plan.ReadVarsFile(vf); err == nil {
			p.Vars = vars
		}
	}
	return p
}

// targetOf is where the tests run, without the scheme: base_url from the
// folder's vars file, else from the Plan IR.
func targetOf(dir string, ir *plan.Plan) string {
	base := ""
	if ir.Target != nil {
		base = ir.Target.BaseURL
	}
	for _, v := range ir.Vars {
		if v.Name == "base_url" && v.Value != "" {
			base = v.Value
		}
	}
	if vf := plan.VarsFile(dir); vf != "" {
		if vars, err := plan.ReadVarsFile(vf); err == nil {
			for _, kv := range vars {
				if kv[0] == "base_url" {
					base = kv[1]
				}
			}
		}
	}
	return strings.TrimPrefix(strings.TrimPrefix(base, "https://"), "http://")
}

// irScenario draws a scenario straight from the Plan IR.
func irScenario(sc plan.Scenario) hurl.Scenario {
	hs := hurl.Scenario{Title: sc.Title, Summary: sc.Summary}
	if sc.Source != nil {
		hs.File = filepath.Base(sc.Source.File)
	}
	for i, st := range sc.Steps {
		hs.Steps = append(hs.Steps, irStep(st, i+1))
	}
	return hs
}

func irStep(st plan.Step, n int) hurl.Step {
	hs := hurl.Step{N: n, What: st.Name, Asserts: []hurl.Check{}}
	if st.Source != nil {
		hs.Line = st.Source.Line
	}
	src := sqlrun.HidePlan(st)
	src.Source = nil
	if b, err := json.MarshalIndent(src, "", "  "); err == nil {
		hs.Source = string(b) // what the Copy button copies
	}
	switch {
	case st.Request != nil:
		hs.Method, hs.URL = st.Request.Method, st.Request.URL
		for _, h := range st.Request.Headers {
			hs.Headers = append(hs.Headers, [2]string{h.Name, h.Value})
		}
		if b := st.Request.Body; b != nil {
			if len(b.JSON) > 0 {
				hs.Body, hs.BodyKind = prettyJSON(b.JSON), "json"
			} else {
				hs.Body, hs.BodyKind = b.Text, "text"
			}
		}
	case st.UI != nil:
		hs.Action = st.UI.Describe()
		hs.Details = uiDetails(st.UI)
	case st.App != nil:
		hs.Action = "UI test " + st.App.Test
	case st.Native != nil:
		hs.Action = "Code written for " + st.Native.Format
		hs.Body, hs.BodyKind = st.Native.Code, st.Native.Format
	case st.CLI != nil:
		hs.Action = strings.TrimSpace("Run " + st.CLI.Command + " " + strings.Join(st.CLI.Args, " "))
	case st.Wait != nil:
		hs.Action = fmt.Sprintf("Repeat step %s for up to %d ms until its checks pass", st.Wait.Step, st.Wait.TimeoutMs)
	case st.SQL != nil:
		mode := "read-only"
		if st.SQL.Write {
			mode = "may write"
		}
		hs.Action = fmt.Sprintf("Query the %s database (%s)", st.SQL.Connection, mode)
		hs.Body, hs.BodyKind = st.SQL.Query, "sql"
		for i, p := range st.SQL.Params {
			hs.Details = append(hs.Details, [2]string{fmt.Sprintf("$%d", i+1), string(p)})
		}
	case st.Data != nil:
		hs.Action = fmt.Sprintf("Read %s (%s, read-only)", st.Data.Store, st.Data.Connection)
		hs.Body, hs.BodyKind = sqlrun.Describe(*st.Data), "text"
	case st.Live != nil:
		hs.Action = "Live: " + sqlrun.LiveLine(*st.Live)
		hs.Body, hs.BodyKind = strings.Join(sqlrun.DescribeLive(*st.Live), "\n"), "text"
	case st.Speed != nil:
		hs.Action = "Measure " + sqlrun.DescribeSpeed(*st.Speed)
	case st.Seed != nil:
		if st.Seed.Dataset != "" {
			hs.Action = "Load dataset " + st.Seed.Dataset + " with Envstack"
		} else {
			n := st.Seed.Count
			if n < 1 {
				n = 1
			}
			hs.Action = fmt.Sprintf("Make %d from factory %s with Envstack", n, st.Seed.Factory)
			for _, kv := range st.Seed.Set {
				hs.Details = append(hs.Details, [2]string{kv.Name, kv.Value})
			}
			hs.Details = append(hs.Details, [2]string{"later steps use", "{{" + sqlrun.SeedPrefix(st.Seed) + "_FIELD}}"})
		}
	default:
		hs.Action = st.Kind + " step"
	}
	for _, e := range st.Expect {
		if e.Subject == "status" && e.Op == "equals" && !e.Not && hs.Method != "" {
			hs.Status = string(e.Value)
		}
		hs.Asserts = append(hs.Asserts, irCheck(e))
	}
	for _, c := range st.Capture {
		from := c.Subject
		if c.Path != "" {
			from += " " + c.Path
		}
		hs.Captures = append(hs.Captures, hurl.Capture{Name: c.Name, From: from, Raw: c.Raw})
	}
	if st.Retry != nil {
		hs.Retry = fmt.Sprint(st.Retry.Count)
		if st.Retry.IntervalMs > 0 {
			hs.Interval = fmt.Sprintf("%dms", st.Retry.IntervalMs)
		}
	}
	return hs
}

// uiDetails lists a browser step's parts for the open step.
func uiDetails(u *plan.UI) [][2]string {
	d := [][2]string{{"Action", u.Action}}
	if u.URL != "" {
		d = append(d, [2]string{"URL", u.URL})
	}
	if t := u.Target; t != nil {
		for _, kv := range [][2]string{{"Role", t.Role}, {"Name", t.Name}, {"Text", t.Text}, {"Test id", t.TestID}} {
			if kv[1] != "" {
				d = append(d, kv)
			}
		}
	}
	if u.Value != "" {
		d = append(d, [2]string{"Value", u.Value})
	}
	return d
}

// irCheck puts a check in the page's words: what it looks at, how, and the value.
func irCheck(e plan.Expect) hurl.Check {
	c := hurl.Check{Raw: e.Raw, Target: subjectOf(e.Subject, e.Name, e.Path), Op: e.Op}
	switch e.Subject {
	case "status":
		c.Target = "Status"
	case "shown":
		c.Target = e.Name
	case "text":
		c.Target = "Body"
	case "native":
		c.Target, c.Op = "Code check", ""
		c.Value, c.Kind = e.Raw, "other"
		return c
	case "row_count":
		c.Target = "Row count"
	case "p50", "p95", "p99", "mean", "max", "error_rate", "per_second":
		c.Target = strings.ReplaceAll(e.Subject, "_", " ") + " (ms)"
		if e.Subject == "error_rate" || e.Subject == "per_second" {
			c.Target = strings.ReplaceAll(e.Subject, "_", " ")
		}
	case "rows":
		c.Target = "Rows"
		if len(e.Where) > 0 {
			c.Target += " " + sqlrun.WhereText(e.Where)
		}
	case "row", "column":
		c.Target = sqlrun.Where(e.Subject, e.Row, e.Column)
	}
	// The words for each op, and for each op turned around.
	words := map[string][2]string{
		"equals":   {"is", "is not"},
		"contains": {"contains", "does not contain"},
		"exists":   {"exists", "does not exist"},
		"count":    {"count is", "count is not"},
	}
	if e.Subject == "element" {
		words["exists"] = [2]string{"is on the page", "is not on the page"}
		words["count"] = [2]string{"appears", "does not appear"}
	}
	if w, ok := words[e.Op]; ok {
		c.Op = w[0]
		if e.Not {
			c.Op = w[1]
		}
	} else if e.Not {
		c.Op = "not " + c.Op
	}
	if len(e.Value) > 0 {
		var s string
		switch {
		case json.Unmarshal(e.Value, &s) == nil:
			c.Value, c.Kind = fmt.Sprintf("%q", s), "string"
			if strings.Contains(s, "{{") {
				c.Kind = "var"
			}
		default:
			c.Value, c.Kind = string(e.Value), "number"
			if e.Subject == "element" && e.Op == "count" {
				if c.Value == "1" {
					c.Value = "once"
				} else {
					c.Value += " times"
				}
			}
		}
	}
	return c
}

// prettyJSON indents a JSON body, keeping its keys in order.
func prettyJSON(b json.RawMessage) string {
	var buf bytes.Buffer
	if json.Indent(&buf, b, "", "  ") != nil {
		return string(b)
	}
	return buf.String()
}
