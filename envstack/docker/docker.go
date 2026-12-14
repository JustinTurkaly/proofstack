// Package docker makes sure the Docker daemon answers before Envstack
// starts anything with Compose: it finds the docker CLI and its compose
// plugin, starts dockerd when it may, and knows the install command for
// each kind of machine.
package docker

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

// Info is what the report says about Docker.
type Info struct {
	Version           string `json:"version,omitempty"`
	StartedByEnvstack bool   `json:"started_by_envstack"`
	// Log is where dockerd writes when Envstack started it.
	Log string `json:"-"`
}

// MissingError is a tool that isn't installed.
type MissingError struct {
	Tool, Fix string
}

func (e *MissingError) Error() string { return e.Tool + " is not installed or not on PATH" }

// DaemonError is a daemon that doesn't answer and that Envstack couldn't
// or mustn't start.
type DaemonError struct {
	Message, Fix string
	LogTail      []string
}

func (e *DaemonError) Error() string { return e.Message }

// Options are what Ensure needs from the machine. Tests replace them.
type Options struct {
	// LogDir is where dockerd's log goes when Envstack starts it.
	LogDir string
	// Wait is how long to wait for a started daemon to answer (default 30s).
	Wait     time.Duration
	LookPath func(string) (string, error)
	// Run runs a command and returns its combined output.
	Run func(ctx context.Context, name string, args ...string) ([]byte, error)
	// StartDaemon starts dockerd in the background, writing to log.
	StartDaemon func(path, log string) (exited <-chan error, err error)
	// Running reports whether a dockerd process is alive (its pid file
	// names a live process), for a daemon that is starting or stopping.
	Running func() bool
	GOOS    string
	Euid    int
}

func (o *Options) defaults() {
	if o.Wait == 0 {
		o.Wait = 30 * time.Second
	}
	if o.LookPath == nil {
		o.LookPath = exec.LookPath
	}
	if o.Run == nil {
		o.Run = run
	}
	if o.StartDaemon == nil {
		o.StartDaemon = startDaemon
	}
	if o.Running == nil {
		o.Running = daemonRunning
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
}

// Ensure returns once the daemon answers, starting it if it may.
func Ensure(ctx context.Context, o Options) (*Info, error) {
	o.defaults()
	if _, err := o.LookPath("docker"); err != nil {
		return nil, &MissingError{Tool: "docker", Fix: InstallHint(o.GOOS)}
	}
	if out, err := o.Run(ctx, "docker", "compose", "version"); err != nil {
		return nil, &MissingError{Tool: "docker compose",
			Fix: "install the Docker Compose v2 plugin (docker compose, not docker-compose); " + composeHint(o.GOOS) + " (docker said: " + firstLine(out) + ")"}
	}
	if v, ok := serverVersion(ctx, o); ok {
		return &Info{Version: v}, nil
	}
	dockerd, err := o.LookPath("dockerd")
	if o.GOOS != "linux" || err != nil || o.Euid != 0 {
		return nil, &DaemonError{Message: "the Docker daemon isn't answering", Fix: StartHint(o.GOOS)}
	}
	// A daemon that is still starting or shutting down holds its pid
	// file, and a second dockerd would refuse to start: wait it out.
	deadline := time.Now().Add(o.Wait)
	for o.Running() {
		if v, ok := serverVersion(ctx, o); ok {
			return &Info{Version: v}, nil
		}
		if time.Now().After(deadline) {
			return nil, &DaemonError{Message: fmt.Sprintf("a dockerd process is running but didn't answer within %s", o.Wait),
				Fix: "wait for it to finish starting or stopping, or stop it and run envstack again; " + StartHint(o.GOOS)}
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
	if err := os.MkdirAll(o.LogDir, 0o755); err != nil {
		return nil, err
	}
	log := filepath.Join(o.LogDir, "dockerd.log")
	exited, err := o.StartDaemon(dockerd, log)
	if err != nil {
		return nil, &DaemonError{Message: "couldn't start dockerd: " + err.Error(), Fix: StartHint(o.GOOS)}
	}
	deadline = time.Now().Add(o.Wait)
	for {
		if v, ok := serverVersion(ctx, o); ok {
			return &Info{Version: v, StartedByEnvstack: true, Log: log}, nil
		}
		select {
		case err := <-exited:
			msg := "dockerd stopped right after Envstack started it"
			if err != nil {
				msg += ": " + err.Error()
			}
			return nil, &DaemonError{Message: msg, Fix: "read " + log + "; " + StartHint(o.GOOS), LogTail: Tail(log, 20)}
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			return nil, &DaemonError{Message: fmt.Sprintf("Envstack started dockerd but it didn't answer within %s", o.Wait),
				Fix: "read " + log + "; " + StartHint(o.GOOS), LogTail: Tail(log, 20)}
		}
	}
}

// Answers reports whether the daemon answers, without starting it.
func Answers(ctx context.Context) bool {
	o := Options{}
	o.defaults()
	_, ok := serverVersion(ctx, o)
	return ok
}

func serverVersion(ctx context.Context, o Options) (string, bool) {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	out, err := o.Run(ctx, "docker", "version", "--format", "{{.Server.Version}}")
	v := strings.TrimSpace(string(out))
	if err != nil || v == "" || strings.Contains(v, " ") {
		return "", false
	}
	return v, true
}

// InstallHint is the install command for a machine without Docker.
func InstallHint(goos string) string {
	switch goos {
	case "darwin":
		return "install Docker Desktop (brew install --cask docker), OrbStack (brew install orbstack) or Colima (brew install colima docker docker-compose && colima start)"
	case "linux":
		return "install Docker Engine with the compose plugin: curl -fsSL https://get.docker.com | sh (or your distribution's docker-ce and docker-compose-plugin packages)"
	}
	return "install Docker Desktop from https://docs.docker.com/get-docker/"
}

func composeHint(goos string) string {
	if goos == "linux" {
		return "apt-get install docker-compose-plugin, or your distribution's package"
	}
	return "it comes with Docker Desktop and OrbStack; with Colima, brew install docker-compose"
}

// StartHint is how to start a daemon Envstack can't start itself.
func StartHint(goos string) string {
	switch goos {
	case "darwin":
		return "start Docker Desktop, OrbStack or Colima (colima start), then run envstack up again"
	case "linux":
		return "start the daemon (sudo systemctl start docker, or sudo dockerd &), or run envstack as root so it can start dockerd itself"
	}
	return "start Docker Desktop, then run envstack up again"
}

// IsCertProblem reports whether output looks like a TLS failure on an
// unknown certificate authority, the usual sign of a proxy with its own
// certificate.
func IsCertProblem(out string) bool {
	for _, s := range []string{"x509:", "certificate signed by unknown authority", "CERTIFICATE_VERIFY_FAILED", "certificate verify failed", "unable to get local issuer certificate"} {
		if strings.Contains(out, s) {
			return true
		}
	}
	return false
}

// Proxy is the machine's proxy and certificate bundle, when it has them.
type Proxy struct {
	Env    map[string]string // HTTP_PROXY, HTTPS_PROXY and NO_PROXY, both cases
	CAFile string            // the certificate bundle the machine trusts
}

// FindProxy reads the proxy settings and certificate bundle from the
// environment. It returns nil when there are neither.
func FindProxy(lookup func(string) (string, bool)) *Proxy {
	p := &Proxy{Env: map[string]string{}}
	for _, k := range []string{"HTTP_PROXY", "HTTPS_PROXY", "NO_PROXY"} {
		v, ok := lookup(k)
		if !ok {
			v, ok = lookup(strings.ToLower(k))
		}
		if ok && v != "" {
			p.Env[k] = v
			p.Env[strings.ToLower(k)] = v
		}
	}
	for _, k := range []string{"SSL_CERT_FILE", "CURL_CA_BUNDLE", "REQUESTS_CA_BUNDLE", "NODE_EXTRA_CA_CERTS"} {
		if v, ok := lookup(k); ok && v != "" {
			if st, err := os.Stat(v); err == nil && !st.IsDir() {
				p.CAFile = v
				break
			}
		}
	}
	if len(p.Env) == 0 && p.CAFile == "" {
		return nil
	}
	return p
}

// Tail returns the last n lines of a file, or nil if it can't be read.
func Tail(path string, n int) []string {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return TailLines(b, n)
}

// TailLines returns the last n lines of b.
func TailLines(b []byte, n int) []string {
	b = bytes.TrimRight(b, "\n")
	if len(b) == 0 {
		return []string{}
	}
	lines := strings.Split(string(b), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines
}

func run(ctx context.Context, name string, args ...string) ([]byte, error) {
	return exec.CommandContext(ctx, name, args...).CombinedOutput()
}

func firstLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return "nothing"
	}
	return s
}
