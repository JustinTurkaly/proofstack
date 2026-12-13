package hurl

import (
	"os"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// VarsFile returns the variables file to pass to hurl, if the folder has one.
func VarsFile(dir string) string { return plan.VarsFile(dir) }

func readVars(dir string) ([][2]string, error) {
	f := plan.VarsFile(dir)
	if f == "" {
		return nil, os.ErrNotExist
	}
	return plan.ReadVarsFile(f)
}
