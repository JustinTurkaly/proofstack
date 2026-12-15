package main

import (
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// composeCmd is envstack compose write|show|eject: the compose file
// Envstack generates for a stack file with no compose: of its own.
func (a *app) composeCmd(args []string) error {
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		return badInput("run envstack compose show, write or eject", "compose needs show, write or eject")
	}
	sub, rest := args[0], args[1:]
	if sub != "show" && sub != "write" && sub != "eject" {
		return badInput("run envstack compose show, write or eject", "unknown compose subcommand %q", sub)
	}
	fs := newFlags("compose " + sub)
	file := fs.String("file", defaultFile(), "the stack file")
	pos, err := a.flags(fs, rest)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("compose "+sub+" takes flags only", "compose %s doesn't take %q", sub, pos[0])
	}
	f, err := stackfile.Load(*file)
	if err != nil {
		return err
	}
	if !f.Generated() {
		return &cliError{Code: exitBadInput,
			Message: f.Path + " names its own compose file, so envstack doesn't generate one",
			Fix:     "remove compose: and give each dependency a preset or an image to have envstack write it"}
	}
	switch sub {
	case "show":
		b, err := f.GenerateCompose()
		if err != nil {
			return err
		}
		doc := struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}{stackfile.GeneratedFile, string(b)}
		return a.result(doc, func(w io.Writer) { w.Write(b) })
	case "write":
		st, err := f.WriteGenerated()
		var ee *stackfile.EditedError
		if errors.As(err, &ee) {
			return editedError(ee)
		}
		if err != nil {
			return err
		}
		what := map[stackfile.GeneratedState]string{
			stackfile.GeneratedMissing: "written",
			stackfile.GeneratedStale:   "updated",
			stackfile.GeneratedSame:    "unchanged",
		}[st]
		doc := struct {
			Path   string `json:"path"`
			Result string `json:"result"`
		}{stackfile.GeneratedFile, what}
		return a.result(doc, func(w io.Writer) { fmt.Fprintf(w, "%s %s\n", stackfile.GeneratedFile, what) })
	case "eject":
		trimmed, err := f.Eject()
		if err != nil {
			return err
		}
		if trimmed == nil {
			trimmed = []string{}
		}
		doc := struct {
			Path    string   `json:"path"`
			Trimmed []string `json:"trimmed"`
		}{stackfile.GeneratedFile, trimmed}
		return a.result(doc, func(w io.Writer) {
			fmt.Fprintf(w, "%s is the repo's own now, and %s names it with compose:\n", stackfile.GeneratedFile, f.Path)
			if len(trimmed) > 0 {
				fmt.Fprintf(w, "moved the container settings of %v into it\n", trimmed)
			}
		})
	}
	return nil
}

// editedError says a generated compose file was changed by hand, so
// envstack won't write over it.
func editedError(ee *stackfile.EditedError) error {
	return &cliError{Code: exitBadInput,
		Message: ee.Error() + ", so envstack won't write over it",
		Fix:     "run envstack compose eject to keep the edits and own the file, or delete " + ee.Path + " to have envstack write it again"}
}
