// Package proc builds and runs the repo's own services as host processes.
// Each runs in its own process group with its output in a log file, and
// is tracked by pid so a later envstack down can stop it even after the
// envstack that started it has exited.
package proc

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// Build runs go build for one package in dir.
func Build(ctx context.Context, dir, pkg, out string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "go", "build", "-o", out, pkg)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// Shell runs a shell script in dir, such as a build_first step.
func Shell(ctx context.Context, dir, script string) ([]byte, error) {
	cmd := exec.CommandContext(ctx, "sh", "-c", script)
	cmd.Dir = dir
	return cmd.CombinedOutput()
}

// Proc is a started host process.
type Proc struct {
	Pid int
	// Exited is closed when the process ends; ExitErr then says how.
	Exited  chan struct{}
	ExitErr error
}

// Start runs argv in dir with env (on top of the environment Envstack
// runs in), its stdout and stderr going to logPath, in its own process
// group so Stop can end everything it spawned.
func Start(dir string, argv []string, env map[string]string, logPath string) (*Proc, error) {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(argv[0], argv[1:]...)
	cmd.Dir = dir
	cmd.Env = os.Environ()
	for k, v := range env {
		cmd.Env = append(cmd.Env, k+"="+v)
	}
	cmd.Stdout, cmd.Stderr = f, f
	setGroup(cmd)
	if err := cmd.Start(); err != nil {
		f.Close()
		return nil, err
	}
	p := &Proc{Pid: cmd.Process.Pid, Exited: make(chan struct{})}
	go func() {
		p.ExitErr = cmd.Wait()
		f.Close()
		close(p.Exited)
	}()
	return p, nil
}

// ExitCode is the process's exit code once it has exited, or -1.
func (p *Proc) ExitCode() int {
	select {
	case <-p.Exited:
	default:
		return -1
	}
	if p.ExitErr == nil {
		return 0
	}
	if ee, ok := p.ExitErr.(*exec.ExitError); ok {
		return ee.ExitCode()
	}
	return -1
}

// Stop ends the process group led by pid: SIGTERM, then SIGKILL after
// grace. It reports whether anything was running. A pid that no longer
// leads its own group belongs to something else now, so it is left alone.
func Stop(pid int, grace time.Duration) bool {
	if !Alive(pid) {
		return false
	}
	terminate(pid)
	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) {
		if !Alive(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	kill(pid)
	for i := 0; i < 20 && Alive(pid); i++ {
		time.Sleep(50 * time.Millisecond)
	}
	return true
}

// ArgvString shows a command line for logs and reports.
func ArgvString(argv []string) string {
	q := make([]string, len(argv))
	for i, a := range argv {
		if a == "" || strings.ContainsAny(a, " \t\"'") {
			a = "'" + strings.ReplaceAll(a, "'", `'\''`) + "'"
		}
		q[i] = a
	}
	return strings.Join(q, " ")
}
