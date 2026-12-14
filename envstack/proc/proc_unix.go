//go:build unix

package proc

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

func setGroup(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true} }

// Alive reports whether pid is running and still leads the process group
// Envstack gave it. A zombie is not running: once the envstack that
// started a service exits, the service's parent is the system's init,
// which in a container may never reap it.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && err != syscall.EPERM {
		return false
	}
	pg, err := syscall.Getpgid(pid)
	return err == nil && pg == pid && !zombie(pid)
}

// GroupAlive reports whether any process in the group pid leads is still
// running, zombies aside. Without /proc it asks the kernel, which counts
// a zombie leader too.
func GroupAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	ents, err := os.ReadDir("/proc")
	if err != nil {
		err := syscall.Kill(-pid, 0)
		return err == nil || err == syscall.EPERM
	}
	for _, e := range ents {
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		b, err := os.ReadFile("/proc/" + e.Name() + "/stat")
		if err != nil {
			continue
		}
		s := string(b)
		i := strings.LastIndexByte(s, ')')
		if i < 0 {
			continue
		}
		// After the name: state, ppid, pgrp.
		if f := strings.Fields(s[i+1:]); len(f) > 2 && f[2] == strconv.Itoa(pid) && f[0] != "Z" {
			return true
		}
	}
	return false
}

// zombie reads the process state from /proc on Linux. Elsewhere it says
// no, as before.
func zombie(pid int) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	s := string(b)
	if i := strings.LastIndexByte(s, ')'); i >= 0 {
		if f := strings.Fields(s[i+1:]); len(f) > 0 {
			return f[0] == "Z"
		}
	}
	return false
}

func terminate(pid int) { _ = syscall.Kill(-pid, syscall.SIGTERM) }

func kill(pid int) { _ = syscall.Kill(-pid, syscall.SIGKILL) }

// Identity is the process's start time: from /proc on Linux, from ps
// elsewhere. It is "" when neither can tell.
func Identity(pid int) string {
	if b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat"); err == nil {
		// Field 22 is the start time; fields count from after the
		// command name, which is in parentheses and may hold spaces.
		s := string(b)
		if i := strings.LastIndexByte(s, ')'); i >= 0 {
			if f := strings.Fields(s[i+1:]); len(f) > 19 {
				return "start:" + f[19]
			}
		}
		return ""
	}
	out, err := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid)).Output()
	if err != nil {
		return ""
	}
	if t := strings.TrimSpace(string(out)); t != "" {
		return "lstart:" + t
	}
	return ""
}
