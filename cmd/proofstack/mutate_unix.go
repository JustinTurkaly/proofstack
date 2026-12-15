//go:build !windows

package main

import (
	"os/exec"
	"syscall"
)

// killGroup runs cmd in its own process group, so a timeout stops the
// test scripts it started too.
func killGroup(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}
