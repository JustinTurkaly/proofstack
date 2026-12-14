package main

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
	"github.com/JustinTurkaly/proofstack/envstack/svcconfig"
)

// writeConfig writes a service's config file for this instance from
// the committed one. A service that runs from its own folder gets a
// copy of the committed file's folder first, so files it reads beside
// its config are there too. The committed file is never changed.
func writeConfig(f *stackfile.File, sv *stackfile.PlannedService) error {
	c := sv.Config
	src, err := os.ReadFile(filepath.Join(f.Dir, c.From))
	if err != nil {
		return err
	}
	if w, _ := c.Pass["workdir"].(bool); w {
		run := filepath.Join(f.Dir, sv.Dir)
		if err := os.RemoveAll(run); err != nil {
			return err
		}
		// A config file at the top of the stack folder brings only itself;
		// copying the whole repo would be too much.
		if d := filepath.Dir(c.From); d != "." {
			if err := copyDir(filepath.Join(f.Dir, d), filepath.Join(run, d)); err != nil {
				return err
			}
		}
	}
	out, err := svcconfig.Render(src, c.Set, c.Header)
	if err != nil {
		return fmt.Errorf("%s: %w", c.From, err)
	}
	dst := filepath.Join(f.Dir, c.Out)
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, out, 0o600)
}

func copyDir(from, to string) error {
	return filepath.WalkDir(from, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		r, _ := filepath.Rel(from, p)
		t := filepath.Join(to, r)
		if d.IsDir() {
			if d.Name() == ".envstack" {
				return filepath.SkipDir
			}
			return os.MkdirAll(t, 0o755)
		}
		if d.Type()&fs.ModeSymlink != 0 {
			target, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(target, t)
		}
		if !d.Type().IsRegular() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(t, b, info.Mode().Perm())
	})
}

// configCmd handles envstack config show NAME [--diff].
func (a *app) configCmd(args []string) error {
	if len(args) == 0 || args[0] != "show" {
		return badInput("run envstack config show NAME [--diff]", "config takes one subcommand, show")
	}
	fs := newFlags("config show")
	file := fs.String("file", defaultFile(), "the stack file")
	name := fs.String("instance", defaultInstance(), "the instance")
	diff := fs.Bool("diff", false, "also print what changed from the committed file")
	pos, err := a.flags(fs, args[1:])
	if err != nil {
		return err
	}
	if len(pos) != 1 {
		return badInput("name one service: envstack config show NAME [--diff]", "config show takes one service name")
	}
	svc := pos[0]
	t, err := a.target(*file, *name, true)
	if err != nil {
		return err
	}
	if t.f.Services[svc] == nil {
		return badInput("envstack profiles and the stack file's services: block list the services", "%s isn't a service in %s", svc, t.f.Name)
	}
	c := t.f.ConfigOf(svc)
	if c == nil {
		return badInput("add a config: block to "+svc+" in the stack file to have Envstack write its config file", "%s has no config: block, so Envstack writes no config file for it", svc)
	}
	workdir, _ := c.Pass["workdir"].(bool)
	out := stackfile.ConfigOut(*name, svc, c.File, workdir)
	gen, err := os.ReadFile(filepath.Join(t.dir, out))
	if err != nil {
		return badInput("run envstack up --instance "+*name+" to start "+svc+"; Envstack writes its config file just before it starts",
			"%s has no config file on instance %s yet", svc, *name)
	}
	src, err := os.ReadFile(filepath.Join(t.dir, c.File))
	if err != nil {
		return err
	}
	doc := struct {
		Service   string `json:"service"`
		From      string `json:"from"`
		File      string `json:"file"`
		Generated string `json:"generated"`
		Diff      string `json:"diff,omitempty"`
	}{Service: svc, From: c.File, File: out, Generated: string(gen)}
	if *diff {
		doc.Diff = svcconfig.Diff(c.File, out, src, gen)
	}
	return a.result(doc, func(w io.Writer) {
		if *diff {
			if doc.Diff == "" {
				fmt.Fprintf(w, "%s is the same as %s.\n", out, c.File)
				return
			}
			fmt.Fprint(w, doc.Diff)
			return
		}
		fmt.Fprint(w, doc.Generated)
	})
}

// readyDir is the folder a service's ready command runs in.
func readyDir(sv *stackfile.PlannedService) string {
	if sv.ReadyDir != "" {
		return sv.ReadyDir
	}
	return sv.Dir
}
