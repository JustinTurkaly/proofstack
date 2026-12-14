//go:build unix

package docker

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
	"syscall"
)

// pidFile is where dockerd writes its pid while it runs.
const pidFile = "/var/run/docker.pid"

// daemonRunning reports whether the pid in dockerd's pid file is alive.
func daemonRunning() bool {
	b, err := os.ReadFile(pidFile)
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || pid <= 0 {
		return false
	}
	return syscall.Kill(pid, 0) == nil
}

// startDaemon starts dockerd in its own session, so it outlives Envstack
// and isn't stopped by a Ctrl-C meant for Envstack.
func startDaemon(path, log string) (<-chan error, error) {
	f, err := os.OpenFile(log, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(path)
	cmd.Stdout, cmd.Stderr = f, f
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, err
	}
	exited := make(chan error, 1)
	go func() {
		exited <- cmd.Wait()
		f.Close()
	}()
	return exited, nil
}
