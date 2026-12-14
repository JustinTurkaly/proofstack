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
// Envstack gave it. A zombie that Envstack itself hasn't reaped yet still
// counts, which only matters for a moment.
func Alive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && err != syscall.EPERM {
		return false
	}
	pg, err := syscall.Getpgid(pid)
	return err == nil && pg == pid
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
