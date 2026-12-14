package plan

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// MetaFile sits next to a back end's test files and carries what the files
// can't: the plan's title, ticket, spec, target and variables. The plan page
// also reads its status and note.
const MetaFile = "proofstack.json"

// Meta is the content of proofstack.json.
type Meta struct {
	Title  string  `json:"title"`
	Ticket string  `json:"ticket,omitempty"`
	Spec   string  `json:"spec,omitempty"`
	Target *Target `json:"target,omitempty"`
	Vars   []Var   `json:"vars,omitempty"`
	Groups []Group `json:"groups,omitempty"` // steps that came from setup blocks
	// Requires is the plan's environment, and ScenarioRequires each
	// scenario's changes to it, by scenario id.
	Requires         *Requires            `json:"requires,omitempty"`
	ScenarioRequires map[string]*Requires `json:"scenario_requires,omitempty"`
	Status           string               `json:"status,omitempty"`
	Note             string               `json:"note,omitempty"`
}

// MetaOf is the proofstack.json for a plan. Secret values never go into it.
func MetaOf(p *Plan) Meta {
	m := Meta{Title: p.Title, Ticket: p.Ticket, Spec: p.Spec, Target: p.Target, Groups: p.Groups, Requires: p.Requires}
	for _, sc := range p.Scenarios {
		if sc.Requires != nil {
			if m.ScenarioRequires == nil {
				m.ScenarioRequires = map[string]*Requires{}
			}
			m.ScenarioRequires[sc.ID] = sc.Requires
		}
	}
	for _, v := range p.Vars {
		if v.Secret {
			v.Value = ""
		}
		m.Vars = append(m.Vars, v)
	}
	return m
}

// ApplyRequires puts the requires blocks from proofstack.json back on a
// plan read from a folder, once its scenarios are read.
func (m Meta) ApplyRequires(p *Plan) {
	p.Requires = m.Requires
	for i := range p.Scenarios {
		if r := m.ScenarioRequires[p.Scenarios[i].ID]; r != nil {
			p.Scenarios[i].Requires = r
		}
	}
}

// ReadMeta reads proofstack.json, or the older plan.json, if either is there.
// A folder with neither gives an empty Meta.
func ReadMeta(dir string) (Meta, error) {
	var m Meta
	for _, name := range []string{MetaFile, "plan.json"} {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return m, err
		}
		if err := json.Unmarshal(b, &m); err != nil {
			return m, fmt.Errorf("%s: %w", name, err)
		}
		return m, nil
	}
	return m, nil
}

// Hash is a short fingerprint of a plan, saved with each run so a later
// look can tell whether the tests changed since.
func Hash(p *Plan) string {
	b, _ := json.Marshal(p)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:6])
}

// VarsFile returns a folder's variables file (vars.env or .env.test), or "".
func VarsFile(dir string) string {
	for _, n := range []string{"vars.env", ".env.test"} {
		f := filepath.Join(dir, n)
		if _, err := os.Stat(f); err == nil {
			return f
		}
	}
	return ""
}

// ReadVarsFile reads name=value lines, skipping blanks and # comments.
func ReadVarsFile(path string) ([][2]string, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var out [][2]string
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		if k, v, ok := strings.Cut(l, "="); ok {
			out = append(out, [2]string{strings.TrimSpace(k), strings.TrimSpace(v)})
		}
	}
	return out, nil
}

// RunVar is one variable a run uses.
type RunVar struct {
	Name, Value string
	Secret      bool
}

// ResolveVars collects the variables for a run: the vars file (if any),
// then the plan's own non-secret defaults, then PROOFSTACK_VAR_<name> from
// the environment, then overrides. A variable is secret when the plan says
// so or isSecretName says its name looks like one.
func ResolveVars(p *Plan, varsFile string, overrides map[string]string, isSecretName func(string) bool) ([]RunVar, error) {
	values := map[string]string{}
	var order []string
	set := func(k, v string) {
		if _, ok := values[k]; !ok {
			order = append(order, k)
		}
		values[k] = v
	}
	if varsFile != "" {
		kv, err := ReadVarsFile(varsFile)
		if err != nil {
			return nil, err
		}
		for _, x := range kv {
			set(x[0], x[1])
		}
	}
	secret := map[string]bool{}
	for _, v := range p.Vars {
		secret[v.Name] = v.Secret
		if _, ok := values[v.Name]; !ok && v.Value != "" && !v.Secret {
			set(v.Name, v.Value)
		}
		if env, ok := os.LookupEnv("PROOFSTACK_VAR_" + v.Name); ok {
			set(v.Name, env)
		}
	}
	for k, v := range overrides {
		set(k, v)
	}
	var out []RunVar
	for _, k := range order {
		out = append(out, RunVar{Name: k, Value: values[k], Secret: secret[k] || isSecretName(k)})
	}
	return out, nil
}

// Approved reports whether the plan's review status says it was approved.
// Agents set "status": "Approved" once the ticket gets its approval label.
func (m Meta) Approved() bool {
	return strings.HasPrefix(strings.ToLower(strings.TrimSpace(m.Status)), "approved")
}
