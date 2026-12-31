package curl

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"

	"github.com/JustinTurkaly/proofstack/core"
	"github.com/JustinTurkaly/proofstack/core/backend"
	"github.com/JustinTurkaly/proofstack/core/plan"
)

// SourceFile holds a source-only folder's scenarios as Plan IR. Such a
// folder has no scripts: reading and running it makes them, the same ones
// Emit would have written there.
const SourceFile = "proofstack.plan.json"

// ErrBadSource means a folder's SourceFile can't be made into scripts.
var ErrBadSource = errors.New("cannot make curl test scripts")

// ErrBoth means a folder holds a SourceFile and scripts, so it doesn't say
// which of them are the tests.
var ErrBoth = errors.New("holds both " + SourceFile + " and saved test scripts")

// ErrSavedScripts means a folder has scripts saved in it already, so writing
// a SourceFile beside them would leave it with two sets of tests.
var ErrSavedScripts = errors.New("has test scripts saved in it")

// ErrOtherRuntime means a folder's runtime isn't the one this build writes.
var ErrOtherRuntime = errors.New("isn't the runtime this version writes")

// IsSourceOnly reports whether a folder keeps its plan in place of scripts.
func IsSourceOnly(dir string) bool {
	st, err := os.Stat(filepath.Join(dir, SourceFile))
	return err == nil && !st.IsDir()
}

// SourceOnly swaps the scripts and runtime among the files Emit wrote for p
// with one SourceFile that makes them again.
func SourceOnly(p *plan.Plan, files []File) ([]File, error) {
	src := plan.Plan{Schema: plan.Schema, Title: p.Title}
	var out []File
	for _, f := range files {
		switch {
		case f.Name == Runtime:
		case f.Exec:
			sc, err := readScenario(f.Name, f.Data)
			if err != nil {
				return nil, err
			}
			// The file name stays, so the script made from it is the same
			// one even when the title changes. The lines follow from it.
			sc.Source = &plan.Source{File: f.Name}
			for i := range sc.Steps {
				sc.Steps[i].Source = nil
			}
			src.Scenarios = append(src.Scenarios, *sc)
		default:
			out = append(out, f)
		}
	}
	if len(src.Scenarios) == 0 {
		return out, nil
	}
	return append([]File{{Name: SourceFile, Data: writeSource(src)}}, out...), nil
}

// writeSource writes Plan IR with one line for each step, so the file stays
// short and a diff shows the steps that changed.
func writeSource(p plan.Plan) []byte {
	var b bytes.Buffer
	line := func(v any) string {
		var l bytes.Buffer
		enc := json.NewEncoder(&l)
		enc.SetEscapeHTML(false)
		_ = enc.Encode(v) // it came from JSON
		return strings.TrimSuffix(l.String(), "\n")
	}
	list := func(n int, indent string, item func(i int)) {
		b.WriteString("[")
		for i := range n {
			b.WriteString("\n" + indent + "  ")
			item(i)
			if i < n-1 {
				b.WriteString(",")
			}
		}
		b.WriteString("\n" + indent + "]")
	}
	fmt.Fprintf(&b, "{\n  \"schema\": %s,\n  \"title\": %s,\n  \"scenarios\": ", line(p.Schema), line(p.Title))
	list(len(p.Scenarios), "  ", func(i int) {
		sc := p.Scenarios[i]
		steps := sc.Steps
		sc.Steps = nil
		head, _ := strings.CutSuffix(line(sc), `"steps":null}`)
		b.WriteString(head + `"steps":`)
		if len(steps) == 0 {
			b.WriteString("[]}")
			return
		}
		list(len(steps), "    ", func(j int) { b.WriteString(line(steps[j])) })
		b.WriteString("}")
	})
	b.WriteString("\n}\n")
	return b.Bytes()
}

// ToSource puts a SourceFile in place of the scripts and runtime saved in
// dir, and returns the names of those it removed. proofstack.json and every
// other file stay as they are. It refuses edited scripts, and changes nothing
// unless the SourceFile makes each script again exactly.
func ToSource(dir string) ([]string, error) {
	if IsSourceOnly(dir) {
		return nil, fmt.Errorf("%s already keeps %s", dir, SourceFile)
	}
	p, err := ReadPlan(dir)
	if err != nil {
		return nil, err
	}
	names, err := Scripts(dir)
	if err != nil {
		return nil, err
	}
	var saved []File
	for _, name := range names {
		b, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, err
		}
		saved = append(saved, File{Name: name, Data: b, Exec: true})
	}
	if b, err := os.ReadFile(filepath.Join(dir, Runtime)); err == nil {
		if !bytes.Equal(b, runtime) {
			return nil, fmt.Errorf("%s %w", filepath.Join(dir, Runtime), ErrOtherRuntime)
		}
		names = append(names, Runtime)
	}
	src, err := SourceOnly(p, saved)
	if err != nil {
		return nil, err
	}
	made, err := scriptsFrom(filepath.Join(dir, SourceFile), src[0].Data)
	if err != nil {
		return nil, err
	}
	again := map[string][]byte{}
	for _, f := range made {
		again[f.Name] = f.Data
	}
	for _, f := range saved {
		if !bytes.Equal(again[f.Name], f.Data) {
			return nil, fmt.Errorf("%w: %s would come out different", ErrBadSource, f.Name)
		}
	}
	if err := backend.Write(dir, src); err != nil {
		return nil, err
	}
	for _, name := range names {
		if err := os.Remove(filepath.Join(dir, name)); err != nil {
			return nil, err
		}
	}
	return names, nil
}

// makeScripts makes the scripts, sorted by name, and runtime of a
// source-only folder.
func makeScripts(dir string) ([]File, error) {
	if _, err := Scripts(dir); err == nil {
		return nil, fmt.Errorf("%s %w", dir, ErrBoth)
	}
	path := filepath.Join(dir, SourceFile)
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	return scriptsFrom(path, b)
}

// scriptsFrom makes the scripts and runtime from the SourceFile b. People may
// edit it, so it is checked as emit checks a plan.
func scriptsFrom(path string, b []byte) ([]File, error) {
	errs, err := core.Validate(b)
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrBadSource, path, err)
	}
	if len(errs) > 0 {
		return nil, fmt.Errorf("%w: %s: %s: %s", ErrBadSource, path, errs[0].Path, errs[0].Message)
	}
	var p plan.Plan
	if err := json.Unmarshal(b, &p); err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrBadSource, path, err)
	}
	// Only the scenarios come from this file, so anything else in it would be
	// ignored without a word, and a setup block left out can hide a failure.
	bare := plan.Plan{Schema: p.Schema, Title: p.Title, Scenarios: p.Scenarios}
	if !reflect.DeepEqual(p, bare) {
		return nil, fmt.Errorf("%w: %s may hold only the title and scenarios; the rest goes in %s, and setup blocks are written out by proofstack emit", ErrBadSource, path, plan.MetaFile)
	}
	for _, sc := range p.Scenarios {
		if len(sc.Setup) > 0 {
			return nil, fmt.Errorf("%w: %s: scenario %s uses setup blocks, which proofstack emit has to write out", ErrBadSource, path, sc.ID)
		}
	}
	all, gaps := Emit(&p)
	if len(gaps) > 0 {
		return nil, fmt.Errorf("%w: %s: %s", ErrBadSource, path, gaps[0])
	}
	var files []File
	for _, f := range all {
		if strings.HasSuffix(f.Name, ".sh") {
			files = append(files, f)
		}
	}
	sort.Slice(files, func(i, j int) bool { return files[i].Name < files[j].Name })
	return files, nil
}
