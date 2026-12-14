package plan

import (
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/JustinTurkaly/proofstack/schema"
)

// Block is a named run of setup steps, defined once in a plan and used by
// any scenario, such as "make an advertiser and a live campaign". Its steps
// are ordinary plan steps. They may write {{param.NAME}} wherever a value
// goes, and a block may run other blocks first (Setup).
type Block struct {
	ID     string  `json:"id"`
	Title  string  `json:"title"`
	Params []Param `json:"params,omitempty"`
	Setup  []Use   `json:"setup,omitempty"`
	Steps  []Step  `json:"steps"`
}

// Param is a value a block takes. A param with no default must be given;
// a default may be "".
type Param struct {
	Name    string  `json:"name"`
	Default *string `json:"default,omitempty"`
}

// Use runs a block, with values for its params.
type Use struct {
	Block string `json:"block"`
	Args  []Pair `json:"args,omitempty"`
}

// Group records that a scenario's steps came from one setup block, so the
// evidence page can show them together under the block's title.
type Group struct {
	Scenario string   `json:"scenario"`
	Block    string   `json:"block"`
	Title    string   `json:"title"`
	Steps    []string `json:"steps"`
}

// paramRef matches a param in a block's step: {{param.NAME}}.
var paramRef = regexp.MustCompile(`\{\{\s*param\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}`)

// UsesBlocks reports whether a plan has setup blocks to expand.
func (p *Plan) UsesBlocks() bool {
	if len(p.Blocks) > 0 {
		return true
	}
	for _, sc := range p.Scenarios {
		if len(sc.Setup) > 0 {
			return true
		}
	}
	return false
}

// CheckBlocks finds what would stop a plan's setup blocks from expanding:
// a block named twice, a use of a block that isn't there, a block that uses
// itself (directly or through others), and params that are missing, unknown
// or never given a value.
func CheckBlocks(p *Plan) []schema.Error {
	var errs []schema.Error
	add := func(path, msg, fix string) { errs = append(errs, schema.Error{Path: path, Message: msg, Fix: fix}) }
	at := map[string]int{}
	for i, b := range p.Blocks {
		if _, dup := at[b.ID]; dup {
			add(fmt.Sprintf("$.blocks[%d].id", i), fmt.Sprintf("block %q is defined twice", b.ID), "give each block its own id, or remove the copy")
			continue
		}
		at[b.ID] = i
	}
	checkUse := func(path string, u Use, outer map[string]bool) {
		i, ok := at[u.Block]
		if !ok {
			add(path+".block", fmt.Sprintf("there is no block %q", u.Block), "define it under blocks, or fix the name")
			return
		}
		b := p.Blocks[i]
		declared := map[string]bool{}
		for _, prm := range b.Params {
			declared[prm.Name] = true
		}
		given := map[string]bool{}
		for k, a := range u.Args {
			if !declared[a.Name] {
				add(fmt.Sprintf("%s.args[%d].name", path, k), fmt.Sprintf("block %q has no param %q", u.Block, a.Name), "use one of the block's params, or add it to the block")
			}
			given[a.Name] = true
			for _, m := range paramRef.FindAllStringSubmatch(a.Value, -1) {
				if outer == nil {
					add(fmt.Sprintf("%s.args[%d].value", path, k), fmt.Sprintf("uses {{param.%s}}, but a scenario has no params", m[1]), "write the value itself")
				} else if !outer[m[1]] {
					add(fmt.Sprintf("%s.args[%d].value", path, k), fmt.Sprintf("uses {{param.%s}}, which this block doesn't take", m[1]), "add the param to this block, or write the value itself")
				}
			}
		}
		for _, prm := range b.Params {
			if prm.Default == nil && !given[prm.Name] {
				add(path+".args", fmt.Sprintf("block %q needs a value for %q", u.Block, prm.Name), fmt.Sprintf("add {\"name\": %q, \"value\": ...} to args, or give the param a default", prm.Name))
			}
		}
	}
	for i, sc := range p.Scenarios {
		for j, u := range sc.Setup {
			checkUse(fmt.Sprintf("$.scenarios[%d].setup[%d]", i, j), u, nil)
		}
	}
	for i, b := range p.Blocks {
		declared := map[string]bool{}
		for k, prm := range b.Params {
			declared[prm.Name] = true
			if prm.Default != nil && paramRef.MatchString(*prm.Default) {
				add(fmt.Sprintf("$.blocks[%d].params[%d].default", i, k), "a default can't use another param", "write the default value itself")
			}
		}
		for j, u := range b.Setup {
			checkUse(fmt.Sprintf("$.blocks[%d].setup[%d]", i, j), u, declared)
		}
		raw, _ := json.Marshal(b.Steps)
		for _, m := range paramRef.FindAllStringSubmatch(string(raw), -1) {
			if !declared[m[1]] {
				add(fmt.Sprintf("$.blocks[%d].steps", i), fmt.Sprintf("uses {{param.%s}}, which block %q doesn't take", m[1], b.ID), "add the param to the block, or write the value itself")
				break
			}
		}
	}
	// A block that runs itself would never end: report each cycle once, at
	// the use that closes it.
	state := map[string]int{} // 1: being visited, 2: done
	var visit func(id string)
	visit = func(id string) {
		i, ok := at[id]
		if !ok || state[id] != 0 {
			return
		}
		state[id] = 1
		for j, u := range p.Blocks[i].Setup {
			if state[u.Block] == 1 {
				msg := fmt.Sprintf("block %q uses itself", id)
				if u.Block != id {
					msg = fmt.Sprintf("block %q uses %q, which leads back to %q", id, u.Block, id)
				}
				add(fmt.Sprintf("$.blocks[%d].setup[%d].block", i, j), msg, "take this use out, so no block runs itself")
				continue
			}
			visit(u.Block)
		}
		state[id] = 2
	}
	for _, b := range p.Blocks {
		visit(b.ID)
	}
	return errs
}

// Expand returns the plan with every scenario's setup blocks written out as
// ordinary steps before its own steps, so any back end can run it alone.
// A block's step gets the id SCENARIO.BLOCK.STEP (with each block it ran
// inside in between), its params filled in, and its waits pointed at the
// new ids. Captures keep their names, so the scenario's own steps can use
// them. Groups records which steps came from which block. A plan without
// blocks comes back unchanged. Check the plan with CheckBlocks first.
func Expand(p *Plan) (*Plan, error) {
	if !p.UsesBlocks() {
		return p, nil
	}
	if errs := CheckBlocks(p); len(errs) > 0 {
		return nil, fmt.Errorf("%s: %s", errs[0].Path, errs[0].Message)
	}
	blocks := map[string]Block{}
	for _, b := range p.Blocks {
		blocks[b.ID] = b
	}
	out := *p
	out.Blocks, out.Groups = nil, nil
	out.Scenarios = make([]Scenario, len(p.Scenarios))
	for i, sc := range p.Scenarios {
		var steps []Step
		used := map[string]int{}
		for _, u := range sc.Setup {
			prefix := sc.ID + "." + useName(u.Block, used, blocks)
			got, err := expandUse(blocks, u, nil, prefix)
			if err != nil {
				return nil, fmt.Errorf("scenario %s: %w", sc.ID, err)
			}
			g := Group{Scenario: sc.ID, Block: u.Block, Title: blocks[u.Block].Title}
			for _, st := range got {
				g.Steps = append(g.Steps, st.ID)
			}
			out.Groups = append(out.Groups, g)
			steps = append(steps, got...)
		}
		sc.Setup = nil
		sc.Steps = append(steps, sc.Steps...)
		out.Scenarios[i] = sc
	}
	// The new ids must not meet a scenario's own: check what came out.
	if errs := Check(&out); len(errs) > 0 {
		return nil, fmt.Errorf("after expanding setup blocks, %s: %s", errs[0].Path, errs[0].Message)
	}
	return &out, nil
}

// useName names one use of a block within its parent: the block's id, then
// BLOCK-2, BLOCK-3 for later uses of the same block, skipping any name that
// is already taken or is another block's id.
func useName(id string, used map[string]int, blocks map[string]Block) string {
	if used[id] == 0 {
		used[id] = 1
		return id
	}
	for n := 2; ; n++ {
		name := fmt.Sprintf("%s-%d", id, n)
		if _, isBlock := blocks[name]; isBlock || used[name] > 0 {
			continue
		}
		used[name] = 1
		return name
	}
}

func expandUse(blocks map[string]Block, u Use, outer map[string]string, prefix string) ([]Step, error) {
	b := blocks[u.Block]
	vals := map[string]string{}
	for _, prm := range b.Params {
		if prm.Default != nil {
			vals[prm.Name] = *prm.Default
		}
	}
	for _, a := range u.Args {
		vals[a.Name] = fillParams(a.Value, outer)
	}
	var steps []Step
	used := map[string]int{}
	for _, inner := range b.Setup {
		got, err := expandUse(blocks, inner, vals, prefix+"."+useName(inner.Block, used, blocks))
		if err != nil {
			return nil, err
		}
		steps = append(steps, got...)
	}
	// Fill the params in the steps' JSON, so every field gets them, and
	// escape each value for the JSON string it lands in.
	raw, err := json.Marshal(b.Steps)
	if err != nil {
		return nil, err
	}
	filled := paramRef.ReplaceAllStringFunc(string(raw), func(m string) string {
		q, _ := json.Marshal(vals[paramRef.FindStringSubmatch(m)[1]])
		return string(q[1 : len(q)-1])
	})
	var own []Step
	if err := json.Unmarshal([]byte(filled), &own); err != nil {
		return nil, fmt.Errorf("block %s: %w", b.ID, err)
	}
	for k := range own {
		own[k].ID = prefix + "." + own[k].ID
		if own[k].Wait != nil {
			own[k].Wait.Step = prefix + "." + own[k].Wait.Step
		}
	}
	return append(steps, own...), nil
}

// fillParams puts outer params into a value given to an inner block.
func fillParams(s string, vals map[string]string) string {
	return paramRef.ReplaceAllStringFunc(s, func(m string) string { return vals[paramRef.FindStringSubmatch(m)[1]] })
}
