package stackfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/envstack/svcconfig"
)

// ConfigSpec is a service's config: block.
type ConfigSpec struct {
	File string         `json:"file"`
	Pass map[string]any `json:"pass"`
	Set  map[string]any `json:"set"`
}

// ConfigOf returns a service's config: block, or nil.
func (f *File) ConfigOf(svc string) *ConfigSpec {
	s := f.Services[svc]
	if s == nil || len(s.Config) == 0 {
		return nil
	}
	var c ConfigSpec
	if json.Unmarshal(s.Config, &c) != nil {
		return nil
	}
	return &c
}

// ConfigOut is where Envstack writes a service's config file for an
// instance, from the stack file's folder.
func ConfigOut(instance, svc, file string, workdir bool) string {
	if workdir {
		return filepath.ToSlash(filepath.Join(RunDir(instance, svc), file))
	}
	return filepath.ToSlash(filepath.Join(".envstack", instance, "config", svc, filepath.Base(file)))
}

// RunDir is the folder a service with pass: { workdir: true } runs in.
func RunDir(instance, svc string) string {
	return filepath.ToSlash(filepath.Join(".envstack", instance, "run", svc))
}

// checkConfigs refuses config files Envstack can't write or can't find.
func (f *File) checkConfigs(name string) []Problem {
	var ps []Problem
	for _, n := range sortedKeys(f.Services) {
		c := f.ConfigOf(n)
		if c == nil {
			continue
		}
		p := "$.services." + n + ".config.file"
		if c.File == "" {
			p = "$.services." + n + ".config"
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: "has no file:, so Envstack doesn't know which config file to write",
				Fix:     "add file: with the path of the committed config file, from the stack file's folder"})
			continue
		}
		if clean := filepath.ToSlash(filepath.Clean(c.File)); filepath.IsAbs(c.File) || clean == ".." || strings.HasPrefix(clean, "../") {
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: fmt.Sprintf("is %s, which is outside the stack file's folder", c.File),
				Fix:     "keep the config file in the stack file's folder or below it, so each instance's copy stays in its own place"})
			continue
		}
		if !svcconfig.Supported(c.File) {
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: fmt.Sprintf("is %s, and Envstack writes only %s config files in v0.1", c.File, strings.Join(svcconfig.Formats, " and ")),
				Fix:     "pass the values as env: instead for now; JSON, TOML and .env config files come later"})
			continue
		}
		if _, err := os.Stat(filepath.Join(f.Dir, c.File)); err != nil {
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: fmt.Sprintf("names %s, which isn't there", c.File),
				Fix:     "give the path of the committed config file, from the stack file's folder"})
		}
	}
	return ps
}

// placeConfig adds what a service's config needs to its plan: the stub
// keys of the parts it needs, where the file goes and how the service
// finds it. It warns about set keys the committed file doesn't have.
func (f *File) placeConfig(r *resolver, n string, ps *PlannedService, o PlanOptions) ([]Problem, error) {
	pc := ps.Config
	for _, m := range ps.Needs {
		if c := o.Env.Part(m); c != nil && c.Mode == Stub {
			set, _ := f.StubSpec(m)
			// A key the stack file sets to a real address wins; a key left
			// at its committed value because the part has no address takes
			// the stub's value.
			for _, k := range sortedKeys(set) {
				if _, ok := pc.Set[k]; ok {
					continue
				}
				v, err := r.resolveAny(n, k, set[k])
				var na *noAddressError
				if errors.As(err, &na) {
					continue
				}
				if err != nil {
					return nil, err
				}
				pc.Set[k] = v
				pc.Kept = remove(pc.Kept, k)
			}
		}
	}
	workdir, _ := pc.Pass["workdir"].(bool)
	pc.Out = ConfigOut(o.Instance, n, pc.From, workdir)
	pc.Header = fmt.Sprintf("Written by envstack for stack %s, instance %s (%s).\nThe source is %s; changes here are lost on the next up.",
		f.Name, o.Instance, o.Env.Source, pc.From)
	// The path the service is given: from the stack file's folder, or
	// from its run folder when it runs from one.
	given := pc.Out
	if workdir {
		given = filepath.ToSlash(filepath.Clean(pc.From))
		// The ready command still runs where it would have.
		if ps.ReadyDir == "" {
			ps.ReadyDir = ps.Dir
		}
		ps.Dir = RunDir(o.Instance, n)
		// A command given as a path from the stack file's folder still
		// names the same program from the run folder.
		if c := ps.Command; len(c) > 0 && strings.Contains(c[0], "/") && !filepath.IsAbs(c[0]) {
			if rel, err := filepath.Rel(ps.Dir, c[0]); err == nil {
				c[0] = filepath.ToSlash(rel)
			}
		}
	}
	if env, ok := pc.Pass["env"].(string); ok && env != "" {
		ps.Env[env] = given
	}
	if arg, ok := pc.Pass["arg"].(string); ok && arg != "" {
		ps.Command = append(ps.Command, arg, given)
	}
	src, err := os.ReadFile(filepath.Join(f.Dir, pc.From))
	if err != nil {
		return nil, nil // Load has already said so
	}
	spec := f.ConfigOf(n)
	missing, err := svcconfig.Missing(src, sortedKeys(spec.Set))
	if err != nil {
		return []Problem{{File: pc.From, Message: err.Error(), Fix: "fix " + pc.From + " so it is a YAML mapping"}}, nil
	}
	var out []Problem
	for _, k := range missing {
		out = append(out, Problem{File: filepath.Base(f.Path), Line: f.lines.at("$.services." + n + ".config.set"), Path: "$.services." + n + ".config.set." + k,
			Message: fmt.Sprintf("sets %s, which %s doesn't have; Envstack adds it, but %s may not read it", k, pc.From, n),
			Fix:     "check the key's name in " + pc.From + "; a key renamed there needs renaming here too"})
	}
	return out, nil
}

func remove(list []string, s string) []string {
	out := list[:0]
	for _, x := range list {
		if x != s {
			out = append(out, x)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
