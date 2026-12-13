package main

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/formats/test/plugin"
)

// formatInfo is one test format for proofstack formats.
type formatInfo struct {
	Name   string     `json:"name"`
	Source string     `json:"source"` // built-in or plugin
	Path   string     `json:"path,omitempty"`
	Caps   *plan.Caps `json:"caps,omitempty"`
	// Shadowed means a built-in format has the same name, so the plugin
	// is never used.
	Shadowed bool   `json:"shadowed,omitempty"`
	Error    string `json:"error,omitempty"`
}

// formats lists the spec formats and every test format, built in or found
// on PATH, with the caps each one reports.
func (a *app) formats(args []string) error {
	rest, err := a.flags(newFlags("formats"), args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return badInput("proofstack formats takes no arguments", "unexpected argument %q", rest[0])
	}
	var tests []formatInfo
	for _, name := range testFormats {
		caps := backends[name].Caps()
		tests = append(tests, formatInfo{Name: name, Source: "built-in", Caps: &caps})
	}
	for _, f := range plugin.List() {
		info := formatInfo{Name: f.Name, Source: "plugin", Path: f.Path}
		if _, builtIn := backends[f.Name]; builtIn {
			info.Shadowed = true
		} else if p, err := plugin.Load(context.Background(), f.Name, f.Path); err != nil {
			info.Error = err.Error()
		} else {
			caps := p.Caps()
			info.Caps = &caps
		}
		tests = append(tests, info)
	}
	var specs []string
	for _, f := range specFormats {
		specs = append(specs, f.Name())
	}
	return a.result(map[string]any{"spec": specs, "test": tests}, func(w io.Writer) {
		fmt.Fprintf(w, "spec formats: %s\n\ntest formats:\n", strings.Join(specs, ", "))
		for _, t := range tests {
			line := fmt.Sprintf("  %-10s %s", t.Name, t.Source)
			if t.Path != "" {
				line += " " + t.Path
			}
			switch {
			case t.Shadowed:
				line += " (not used: the built-in " + t.Name + " has the same name)"
			case t.Error != "":
				line += " (broken: " + t.Error + ")"
			default:
				line += fmt.Sprintf(" (%s)", plural(len(t.Caps.Claims()), "claim"))
			}
			fmt.Fprintln(w, line)
		}
	})
}
