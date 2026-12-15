//go:build windows

package main

import "os/exec"

// killGroup leaves cmd as it is: a timeout stops proofstack run itself.
func killGroup(cmd *exec.Cmd) {}
