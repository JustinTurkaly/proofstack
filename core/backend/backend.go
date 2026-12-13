// Package backend is what every test format implements, built in or
// outside: say what it can do, write a plan as native tests, read them
// back, and run them.
package backend

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// ErrToolMissing is matched, with errors.Is, by the error Run returns when
// a program the back end needs is not installed.
var ErrToolMissing = errors.New("a tool the back end needs is missing")

// MissingTool is an error saying which tool is missing that also matches
// ErrToolMissing.
func MissingTool(message string) error { return missingTool(message) }

type missingTool string

func (m missingTool) Error() string        { return string(m) }
func (m missingTool) Is(target error) bool { return target == ErrToolMissing }

// File is one file Emit writes.
type File struct {
	Name string
	Data []byte
	Exec bool // a script to mark executable
}

// Gap is something in a plan the back end can't express.
type Gap struct {
	Scenario string `json:"scenario"`
	Step     string `json:"step,omitempty"`
	Message  string `json:"message"`
}

func (g Gap) String() string {
	where := g.Scenario
	if g.Step != "" {
		where = g.Step
	}
	return where + ": " + g.Message
}

// Backend is one test format.
type Backend interface {
	Name() string
	Caps() plan.Caps
	// Emit writes each scenario it can express; the gaps say why the
	// others got no file.
	Emit(p *plan.Plan) ([]File, []Gap)
	// Read parses native test files back into Plan IR.
	Read(dir string) (*plan.Plan, error)
	// Run runs a folder with vars set or overridden. The error means the
	// run could not finish, not that tests failed.
	Run(ctx context.Context, dir string, vars map[string]string) (*run.Report, error)
}

// Write saves emitted files into dir.
func Write(dir string, files []File) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	for _, f := range files {
		mode := os.FileMode(0o644)
		if f.Exec {
			mode = 0o755
		}
		path := filepath.Join(dir, f.Name)
		if err := os.WriteFile(path, f.Data, mode); err != nil {
			return err
		}
		if err := os.Chmod(path, mode); err != nil { // WriteFile keeps an existing file's mode
			return err
		}
	}
	return nil
}
