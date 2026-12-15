// Package proc builds and runs the repo's own services as host processes.
// Each runs in its own process group with its output in a log file, and
// is tracked by pid so a later envstack down can stop it even after the
// envstack that started it has exited.
package proc

import (
	"context"
	"os"
	"os/exec"
	"strconv"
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
	// Ident tells this process apart from a later one given the same pid
	// (its start time); saved with the pid, checked before any signal.
	Ident string
	// Exited is closed when the process ends; ExitErr then says how.
	Exited  chan struct{}
	ExitErr error
}

// Start runs argv in dir with env (on top of the environment Envstack
// runs in), its stdout and stderr going to logPath, in its own process
// group so Stop can end everything it spawned.
func Start(dir string, argv []string, env map[string]string, logPath string) (*Proc, error) {
	f, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|os.O_APPEND, 0o644)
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
	p := &Proc{Pid: cmd.Process.Pid, Ident: Identity(cmd.Process.Pid), Exited: make(chan struct{})}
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

// Running reports whether pid is still the process Envstack started:
// alive, leading its own group, and with the same Ident. A pid reused
// after a reboot or a long time belongs to something else.
func Running(pid int, ident string) bool {
	if !Alive(pid) {
		return false
	}
	return ident == "" || Identity(pid) == ident
}

// Stop ends the process group led by pid: SIGTERM, then SIGKILL after
// grace. It reports whether anything was running. A pid that is no
// longer the process Envstack started (see Running) is left alone.
//
// The whole group counts, not only its leader: a leader that has exited
// (a zombie no one reaps) can leave a child behind that still holds the
// service's port.
func Stop(pid int, ident string, grace time.Duration) bool {
	if pid <= 0 || ident != "" && Identity(pid) != "" && Identity(pid) != ident {
		return false
	}
	if !GroupAlive(pid) {
		return false
	}
	terminate(pid)
	deadline := time.Now().Add(grace)
	for time.Now().Before(deadline) {
		if !GroupAlive(pid) {
			return true
		}
		time.Sleep(100 * time.Millisecond)
	}
	kill(pid)
	for i := 0; i < 20 && GroupAlive(pid); i++ {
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

// StartRecorded is Start with the exit code written to exitPath when the
// process ends, so a later envstack that didn't start it can still say
// how it ended. sh runs argv and leads the process group, so Stop still
// ends everything it spawned.
func StartRecorded(dir string, argv []string, env map[string]string, logPath, exitPath string) (*Proc, error) {
	if err := os.Remove(exitPath); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	const script = `f=$1; shift; "$@"; c=$?; echo "$c" > "$f"; exit "$c"`
	full := append([]string{"sh", "-c", script, "envstack-native", exitPath}, argv...)
	return Start(dir, full, env, logPath)
}

// ReadExit returns the exit code StartRecorded wrote to path, and false
// when the process hasn't ended or was stopped by a signal.
func ReadExit(path string) (int, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	return n, err == nil
}
