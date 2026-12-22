package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/JustinTurkaly/proofstack/conformance"
)

// conformance holds one back end to the kitchen-sink suite: emit, read
// back, run against the mock API in both modes, and confirm every claim in
// its caps.
func (a *app) conformance(args []string) error {
	fs := newFlags("conformance")
	format := fs.String("format", "", "test format to check, such as hurl or curl")
	keep := fs.String("keep", "", "folder to keep the emitted tests in, under a subfolder named for the format (default: a temporary folder)")
	rest, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(rest) > 0 {
		return badInput("give the format with --format, such as proofstack conformance --format hurl", "unexpected argument %q", rest[0])
	}
	if *format == "" {
		return badInput("give the format with --format; this build knows "+strings.Join(testFormats, ", "), "no format given")
	}
	b, err := testFormat(*format)
	if err != nil {
		return err
	}
	if *format == "xcuitest" {
		return badInput("its own tests hold it to saved results: go test ./formats/test/xcuitest", "the suite can't run xcuitest, whose tests need a Mac")
	}
	work := *keep
	if work == "" {
		if work, err = os.MkdirTemp("", "proofstack-conformance-"); err != nil {
			return err
		}
		defer os.RemoveAll(work)
	}
	rep, err := conformance.Run(context.Background(), b, work)
	if err != nil {
		return err
	}
	err = a.result(rep, func(w io.Writer) {
		for _, s := range rep.Scenarios {
			line := fmt.Sprintf("%-7s %s %s", s.Status, s.ID, s.Title)
			if len(s.Missing) == 1 && strings.HasPrefix(s.Missing[0], "a database") {
				line += " (needs " + s.Missing[0] + ")"
			} else if len(s.Missing) > 0 {
				line += " (caps don't claim " + strings.Join(s.Missing, ", ") + ")"
			}
			fmt.Fprintln(w, line)
		}
		fmt.Fprintf(w, "\n%s confirmed", plural(len(rep.Confirmed), "claim"))
		if len(rep.Unconfirmed) > 0 {
			fmt.Fprintf(w, ", %d not", len(rep.Unconfirmed))
		}
		if len(rep.Untested) > 0 {
			fmt.Fprintf(w, ", %d untested without a database (%s)", len(rep.Untested), strings.Join(rep.Untested, ", "))
		}
		fmt.Fprintln(w)
		for _, p := range rep.Problems {
			fmt.Fprintf(w, "problem: %s\n", p)
		}
		if rep.Passed {
			fmt.Fprintf(w, "%s passes conformance\n", rep.Format)
		} else {
			fmt.Fprintf(w, "%s fails conformance (%s)\n", rep.Format, plural(len(rep.Problems), "problem"))
		}
	})
	if err == nil && !rep.Passed {
		return done(1)
	}
	return err
}
