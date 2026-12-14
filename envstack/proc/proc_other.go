//go:build !unix

package proc

import (
	"os"
	"os/exec"
)

func setGroup(cmd *exec.Cmd) {}

// GroupAlive is Alive where there are no process groups.
func GroupAlive(pid int) bool { return Alive(pid) }

// Alive reports whether pid is running.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	_, err := os.FindProcess(pid)
	return err == nil
}

func terminate(pid int) { kill(pid) }

func kill(pid int) {
	if p, err := os.FindProcess(pid); err == nil {
		_ = p.Kill()
	}
}

// Identity can't tell processes apart here.
func Identity(pid int) string { return "" }
