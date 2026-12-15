package main

import (
	"fmt"
	"os/exec"

	"github.com/JustinTurkaly/proofstack/internal/storeplugin"
)

// conformance runs conformance store NAME --url URL [--path P]: the suite
// every store passes, against the store plugin envstack-store-NAME.
func (a *app) conformance(args []string) error {
	fs := newFlags("conformance")
	addr := fs.String("url", "", "the address the plugin's store is at")
	path := fs.String("path", "", "the path inside the store to test, which the suite clears")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	usage := "run envstack conformance store NAME --url ADDRESS [--path PATH]"
	if len(pos) != 2 || pos[0] != "store" {
		return badInput(usage, "conformance takes store and a plugin's name")
	}
	name := pos[1]
	if !storeplugin.Valid(name) {
		return badInput("a store plugin's name is lowercase letters, digits and -", "%q is not a store plugin's name", name)
	}
	if *addr == "" {
		return badInput(usage, "conformance needs --url, the address the store is at")
	}
	if _, err := exec.LookPath(storeplugin.Prefix + name); err != nil {
		return &cliError{Code: exitToolMissing, Message: fmt.Sprintf("no %s%s on PATH", storeplugin.Prefix, name),
			Fix: fmt.Sprintf("put an executable named %s%s on PATH; docs/store-plugins.md is the protocol", storeplugin.Prefix, name)}
	}
	ctx, stop := signalContext()
	defer stop()
	cases := storeplugin.Conformance(ctx, name, *addr, *path)
	failed := 0
	for _, c := range cases {
		if c.Status == "failed" {
			failed++
		}
	}
	if a.json {
		if err := a.writeJSON(map[string]any{"plugin": storeplugin.Prefix + name, "passed": failed == 0, "cases": cases}); err != nil {
			return err
		}
	} else {
		for _, c := range cases {
			line := fmt.Sprintf("%-7s %s  %s", c.Status, c.ID, c.Name)
			if c.Message != "" {
				line += "\n          " + c.Message
			}
			fmt.Fprintln(a.out, line)
		}
		fmt.Fprintf(a.out, "%s%s: %d of %d cases failed\n", storeplugin.Prefix, name, failed, len(cases))
	}
	if failed > 0 {
		return &cliError{Code: exitUnhealthy, shown: true}
	}
	return nil
}
