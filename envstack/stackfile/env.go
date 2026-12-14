package stackfile

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Modes a part can run in.
const (
	Real = "real"
	Mock = "mock"
	Stub = "stub"
)

// Choice is one part of a resolved environment.
type Choice struct {
	Name   string `json:"name"`
	Kind   string `json:"kind"` // dependency or service
	Mode   string `json:"mode"`
	Reason string `json:"reason"`
	// Stub is set or serve, for a stubbed part.
	Stub string `json:"stub,omitempty"`
}

// Environment is the shape a stack runs in: which parts start, each in
// which mode and why. A profile and a plan's requires block both resolve
// to one, and so does a plain up, as every part.
type Environment struct {
	Source    string    `json:"source"` // all, profile NAME or requires FILE
	UnderTest []string  `json:"under_test"`
	Parts     []*Choice `json:"parts"`             // dependencies, then services, by name
	NotNeeded []string  `json:"not_needed"`        // parts that don't start
	Surfaces  []string  `json:"surfaces"`          // surfaces that are checked
	Dataset   string    `json:"dataset,omitempty"` // from the requires block
	Warnings  []Problem `json:"warnings,omitempty"`
}

// Stale names the first part or surface of a saved environment that the
// stack file no longer has, or can no longer run in its mode, or "".
func (e *Environment) Stale(f *File) string {
	for _, c := range e.Parts {
		if f.Dependencies[c.Name] == nil && f.Services[c.Name] == nil {
			return c.Name + " is no longer in the stack file"
		}
		if !contains(f.SupportedModes(c.Name), c.Mode) {
			return c.Name + " can no longer run as " + c.Mode
		}
	}
	for _, n := range e.Surfaces {
		if f.Surfaces[n] == nil {
			return "surface " + n + " is no longer in the stack file"
		}
	}
	return ""
}

// Part returns the choice for a part, or nil when it doesn't start.
func (e *Environment) Part(name string) *Choice {
	for _, c := range e.Parts {
		if c.Name == name {
			return c
		}
	}
	return nil
}

// Same reports whether two environments start the same parts in the same
// modes and check the same surfaces.
func (e *Environment) Same(o *Environment) bool {
	if o == nil || len(e.Parts) != len(o.Parts) || strings.Join(e.Surfaces, ",") != strings.Join(o.Surfaces, ",") {
		return false
	}
	for i, c := range e.Parts {
		if c.Name != o.Parts[i].Name || c.Mode != o.Parts[i].Mode {
			return false
		}
	}
	return true
}

// SupportedModes lists the modes a part declares: real unless it is an
// outside API with only a mock, then mock and stub when it has them.
func (f *File) SupportedModes(part string) []string {
	var out []string
	if d := f.Dependencies[part]; d != nil {
		if !f.MockOnly(part) {
			out = append(out, Real)
		}
		if d.Mock != nil {
			out = append(out, Mock)
		}
		if d.Stub != nil {
			out = append(out, Stub)
		}
		return out
	}
	if s := f.Services[part]; s != nil {
		out = append(out, Real)
		if s.Mock != nil {
			out = append(out, Mock)
		}
		if s.Stub != nil {
			out = append(out, Stub)
		}
	}
	return out
}

// MockDir is the folder of WireMock mappings a part mocks with, or "".
func (f *File) MockDir(part string) string {
	var m map[string]any
	if d := f.Dependencies[part]; d != nil {
		m = d.Mock
	} else if s := f.Services[part]; s != nil {
		m = s.Mock
	}
	dir, _ := m["wiremock"].(string)
	return dir
}

// StubSpec is how a part is stubbed: keys to set, a listener to serve
// (tcp or http), or both.
func (f *File) StubSpec(part string) (set map[string]any, serve string) {
	var m map[string]any
	if d := f.Dependencies[part]; d != nil {
		m = d.Stub
	} else if s := f.Services[part]; s != nil {
		m = s.Stub
	}
	set, _ = m["set"].(map[string]any)
	serve, _ = m["serve"].(string)
	return set, serve
}

// checkModes stops profiles that name parts or modes the stack doesn't
// have, and mocks whose mappings folder is missing.
func (f *File) checkModes(name string) []Problem {
	var ps []Problem
	for _, part := range f.partNames() {
		dir := f.MockDir(part)
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(f.Dir, dir)); err != nil {
			p := "$.dependencies." + part + ".mock.wiremock"
			if f.Services[part] != nil {
				p = "$.services." + part + ".mock.wiremock"
			}
			f.Warnings = append(f.Warnings, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: "the WireMock folder " + dir + " isn't there, so " + part + " can't run as a mock",
				Fix:     "create " + dir + " with a mappings/ folder of WireMock stubs, or fix the path"})
		}
	}
	for _, pn := range sortedKeys(f.Profiles) {
		if _, err := f.resolveRequires(f.Profiles[pn], "profile "+pn, name, "$.profiles."+pn); err != nil {
			if e, ok := err.(*Error); ok {
				ps = append(ps, e.Problems...)
			} else {
				ps = append(ps, Problem{File: name, Path: "$.profiles." + pn, Message: err.Error(), Fix: "fix the profile"})
			}
		}
	}
	return ps
}

// Everything is the environment a plain up starts: every part, each in
// its first mode (real, or mock for an outside API), every surface.
func (f *File) Everything() *Environment {
	e, err := f.Resolve(nil, "all")
	if err != nil {
		// Load already checked everything Resolve could stop on.
		panic(err)
	}
	return e
}

// Profile resolves a named profile.
func (f *File) Profile(name string) (*Environment, error) {
	r := f.Profiles[name]
	if r == nil {
		names := sortedKeys(f.Profiles)
		fix := "the stack file has no profiles; add one under profiles:, or leave --profile out to start everything"
		if len(names) > 0 {
			fix = "use one of: " + strings.Join(names, ", ")
		}
		return nil, &Error{Problems: []Problem{{File: filepath.Base(f.Path), Line: f.lines.at("$.profiles"), Path: "$.profiles",
			Message: fmt.Sprintf("has no profile %q", name), Fix: fix}}}
	}
	return f.Resolve(r, "profile "+name)
}

// Resolve works out the environment for a profile or a plan's requires
// block. A nil block means every part.
func (f *File) Resolve(r *Requires, source string) (*Environment, error) {
	return f.resolveRequires(r, source, filepath.Base(f.Path), "")
}

func (f *File) resolveRequires(r *Requires, source, file, at string) (*Environment, error) {
	var ps []Problem
	bad := func(path, msg, fix string) {
		line := 0
		if at != "" {
			path = at + path
			line = f.lines.at(path)
		} else {
			file, path = source, strings.TrimPrefix(path, ".")
		}
		ps = append(ps, Problem{File: file, Line: line, Path: path, Message: msg, Fix: fix})
	}
	if r == nil {
		r = &Requires{UnderTest: "all"}
	}
	// A plan may start from a profile and change it.
	if r.Profile != "" {
		base := f.Profiles[r.Profile]
		if base == nil {
			bad(".profile", fmt.Sprintf("names profile %q, which the stack file doesn't have", r.Profile), fixName(r.Profile, sortedKeys(f.Profiles)))
			return nil, &Error{Problems: ps}
		}
		merged := *base
		merged.Modes = map[string]string{}
		for k, v := range base.Modes {
			merged.Modes[k] = v
		}
		for k, v := range r.Modes {
			merged.Modes[k] = v
		}
		if r.UnderTest != nil {
			merged.UnderTest = r.UnderTest
		}
		if r.Dataset != "" {
			merged.Dataset = r.Dataset
		}
		if r.Surfaces != nil {
			merged.Surfaces = r.Surfaces
		}
		merged.Stack, merged.Profile = r.Stack, ""
		r = &merged
	}
	if r.Stack != "" && r.Stack != f.Name {
		bad(".stack", fmt.Sprintf("is for stack %q, and this stack file is %q", r.Stack, f.Name), "pass the stack file for "+r.Stack+" with --file")
	}
	e := &Environment{Source: source, Dataset: r.Dataset}
	chosen := map[string]*Choice{}
	all := false
	switch u := r.UnderTest.(type) {
	case nil:
		bad(".under_test", "doesn't say what is under test", "add under_test: with service names, or all")
	case string:
		if u != "all" {
			bad(".under_test", fmt.Sprintf("is %q, not all or a list of services", u), "use all, or a list like [console]")
		}
		all = true
	case []any:
		if len(u) == 0 {
			bad(".under_test", "is an empty list, so nothing would start", "list the services under test, or use all")
		}
		for i, v := range u {
			n, _ := v.(string)
			if f.Services[n] == nil {
				msg, fix := fmt.Sprintf("names %q, which isn't a service", n), fixName(n, sortedKeys(f.Services))
				if f.Dependencies[n] != nil {
					msg, fix = fmt.Sprintf("names %q, a dependency; only the repo's own services are under test", n), "name the services that use "+n+"; it starts because they need it"
				}
				bad(fmt.Sprintf(".under_test[%d]", i), msg, fix)
				continue
			}
			e.UnderTest = append(e.UnderTest, n)
		}
	case []string:
		e.UnderTest = append(e.UnderTest, u...)
	}
	for _, part := range sortedKeys(r.Modes) {
		m := r.Modes[part]
		if f.Dependencies[part] == nil && f.Services[part] == nil {
			bad(".modes."+part, fmt.Sprintf("names %q, which is neither a dependency nor a service", part), fixName(part, f.partNames()))
			continue
		}
		if !contains(f.SupportedModes(part), m) {
			bad(".modes."+part, fmt.Sprintf("asks for %s as %s, and %s supports %s", part, m, part, strings.Join(f.SupportedModes(part), " and ")),
				modeFix(part, m))
		}
	}
	if len(ps) > 0 {
		return nil, &Error{Problems: ps}
	}

	add := func(n, mode, reason string) *Choice {
		c := &Choice{Name: n, Kind: "service", Mode: mode, Reason: reason}
		if f.Dependencies[n] != nil {
			c.Kind = "dependency"
		}
		if mode == Stub {
			set, serve := f.StubSpec(n)
			c.Stub = "set"
			if serve != "" {
				c.Stub = serve
			} else if set == nil {
				c.Stub = ""
			}
		}
		chosen[n] = c
		return c
	}
	defaultMode := func(n string) string {
		if m, ok := r.Modes[n]; ok {
			return m
		}
		if f.MockOnly(n) {
			return Mock
		}
		if all || f.Dependencies[n] != nil {
			return Real
		}
		if f.Services[n].Mock != nil {
			return Mock
		}
		return Real
	}
	var queue []string
	if all {
		// A service that modes puts in mock or stub isn't under test.
		for _, n := range sortedKeys(f.Services) {
			if defaultMode(n) == Real {
				e.UnderTest = append(e.UnderTest, n)
			}
		}
		for _, n := range f.partNames() {
			reason := "under test"
			if f.Dependencies[n] != nil {
				reason = "every part starts"
			}
			if _, ok := r.Modes[n]; ok {
				reason = "mode set by " + source
			}
			add(n, defaultMode(n), reason)
		}
	} else {
		for _, n := range e.UnderTest {
			if m, ok := r.Modes[n]; ok && m != Real {
				bad(".modes."+n, fmt.Sprintf("asks for %s as %s, but %s is under test, so it runs real", n, m, n), "take "+n+" out of modes, or out of under_test")
				continue
			}
			add(n, Real, "under test")
			queue = append(queue, n)
		}
		for len(queue) > 0 {
			n := queue[0]
			queue = queue[1:]
			s := f.Services[n]
			if s == nil || chosen[n].Mode != Real {
				continue // a dependency, or a part that doesn't run for real: its needs don't start
			}
			needs := append([]string{}, s.Needs...)
			sort.Strings(needs)
			for _, m := range needs {
				if chosen[m] != nil {
					continue
				}
				mode := defaultMode(m)
				reason := "needed by " + n
				if _, ok := r.Modes[m]; ok {
					reason += ", " + mode + " by " + source
				} else if f.MockOnly(m) {
					reason += ", mock: it has no real mode"
				} else if mode == Mock {
					reason += ", mock: services not under test run as their mock"
				}
				add(m, mode, reason)
				queue = append(queue, m)
			}
		}
		for _, part := range sortedKeys(r.Modes) {
			if chosen[part] == nil {
				e.Warnings = append(e.Warnings, Problem{File: source, Path: "modes." + part,
					Message: part + " is in modes, but nothing under test needs it, so it doesn't start",
					Fix:     "take " + part + " out of modes, or add the service that needs it to under_test"})
			}
		}
	}
	if len(ps) > 0 {
		return nil, &Error{Problems: ps}
	}
	for _, n := range sortedKeys(f.Dependencies) {
		if c := chosen[n]; c != nil {
			e.Parts = append(e.Parts, c)
		} else {
			e.NotNeeded = append(e.NotNeeded, n)
		}
	}
	for _, n := range sortedKeys(f.Services) {
		if c := chosen[n]; c != nil {
			e.Parts = append(e.Parts, c)
		} else {
			e.NotNeeded = append(e.NotNeeded, n)
		}
	}
	// Surfaces: the ones asked for, or each one whose url points only at
	// parts that run real.
	if r.Surfaces != nil {
		for i, s := range r.Surfaces {
			if f.Surfaces[s] == nil {
				bad(fmt.Sprintf(".surfaces[%d]", i), fmt.Sprintf("names %q, which isn't a surface", s), fixName(s, sortedKeys(f.Surfaces)))
				continue
			}
			for _, p := range f.surfaceParts(s) {
				if c := chosen[p]; c == nil || c.Mode != Real {
					bad(fmt.Sprintf(".surfaces[%d]", i), fmt.Sprintf("asks to check %s, which points at %s, and %s doesn't run real here", s, p, p),
						"add "+p+" to under_test, or leave "+s+" out of surfaces")
				}
			}
			e.Surfaces = append(e.Surfaces, s)
		}
		sort.Strings(e.Surfaces)
	} else {
		for _, s := range sortedKeys(f.Surfaces) {
			ok := true
			for _, p := range f.surfaceParts(s) {
				if c := chosen[p]; c == nil || c.Mode != Real {
					ok = false
				}
			}
			if ok {
				e.Surfaces = append(e.Surfaces, s)
			}
		}
	}
	if len(ps) > 0 {
		return nil, &Error{Problems: ps}
	}
	if e.UnderTest == nil {
		e.UnderTest = []string{}
	}
	if e.Surfaces == nil {
		e.Surfaces = []string{}
	}
	if e.NotNeeded == nil {
		e.NotNeeded = []string{}
	}
	return e, nil
}

func modeFix(part, mode string) string {
	switch mode {
	case Mock:
		return "add mock: { wiremock: DIR } to " + part + " in the stack file, or ask for another mode"
	case Stub:
		return "add stub: { set: {...} } or stub: { serve: tcp } to " + part + " in the stack file, or ask for another mode"
	}
	return part + " is an outside API with only a mock; ask for mock"
}

// surfaceParts lists the parts a surface's url refers to.
func (f *File) surfaceParts(name string) []string {
	var out []string
	seen := map[string]bool{}
	for _, m := range reRef.FindAllString(f.Surfaces[name].URL, -1) {
		if m == "$${" {
			continue
		}
		r, err := parseRef(m[2 : len(m)-1])
		if err != nil || r.Part == "" || seen[r.Part] {
			continue
		}
		seen[r.Part] = true
		out = append(out, r.Part)
	}
	sort.Strings(out)
	return out
}

// RequiresFile reads a requires block from a file: YAML or JSON, either
// the block itself or a document with a top-level requires key, like a
// Proofstack plan.
func RequiresFile(path string) (*Requires, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	v, _, err := parseYAML(b)
	if err != nil {
		return nil, fmt.Errorf("%s isn't valid YAML or JSON: %s", path, yamlMessage(err))
	}
	m, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("%s isn't a requires block: it should be a mapping with under_test, or a document with a requires key", path)
	}
	if inner, ok := m["requires"].(map[string]any); ok {
		m = inner
	}
	doc, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	dec := json.NewDecoder(strings.NewReader(string(doc)))
	dec.DisallowUnknownFields()
	var r Requires
	if err := dec.Decode(&r); err != nil {
		return nil, fmt.Errorf("%s has a requires block Envstack can't read: %s (fields: stack, profile, under_test, modes, dataset, surfaces)", path, strings.TrimPrefix(err.Error(), "json: "))
	}
	if r.UnderTest == nil && r.Profile == "" {
		return nil, fmt.Errorf("%s has no under_test and no profile, so it doesn't say what to start", path)
	}
	return &r, nil
}
