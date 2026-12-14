package docker

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fake is a machine: which tools exist and how many tries before the
// daemon answers (-1: never).
type fake struct {
	tools     map[string]bool
	compose   bool
	answerAt  int
	tries     int
	started   int
	exitEarly bool
	// alive is how many times Running reports a dockerd process (-1: always).
	alive     int
	checks    int
	startedAt int
}

func (f *fake) opts(t *testing.T) Options {
	return Options{
		LogDir: t.TempDir(),
		Wait:   2 * time.Second,
		LookPath: func(n string) (string, error) {
			if f.tools[n] {
				return "/usr/bin/" + n, nil
			}
			return "", errors.New("not found")
		},
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			if args[0] == "compose" {
				if !f.compose {
					return []byte("docker: 'compose' is not a docker command."), errors.New("exit 1")
				}
				return []byte("Docker Compose version v5.8.1"), nil
			}
			f.tries++
			if f.answerAt == -2 && f.started > 0 {
				return []byte("29.1.0\n"), nil
			}
			if f.answerAt >= 0 && f.tries >= f.answerAt {
				return []byte("29.1.0\n"), nil
			}
			return []byte("Cannot connect to the Docker daemon"), errors.New("exit 1")
		},
		Running: func() bool {
			f.checks++
			return f.alive < 0 || f.checks <= f.alive
		},
		StartDaemon: func(path, log string) (<-chan error, error) {
			f.started++
			f.startedAt = f.checks
			_ = os.WriteFile(log, []byte("level=info msg=\"starting\"\nlevel=error msg=\"failed to mount overlay\"\n"), 0o644)
			ch := make(chan error, 1)
			if f.exitEarly {
				ch <- errors.New("exit status 1")
			}
			return ch, nil
		},
		GOOS: "linux",
	}
}

func TestEnsure(t *testing.T) {
	all := map[string]bool{"docker": true, "dockerd": true}
	t.Run("answers", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: 1}
		info, err := Ensure(context.Background(), f.opts(t))
		if err != nil || info.Version != "29.1.0" || info.StartedByEnvstack || f.started != 0 {
			t.Fatalf("info %+v, err %v, started %d", info, err, f.started)
		}
	})
	t.Run("starts dockerd as root", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: 3}
		info, err := Ensure(context.Background(), f.opts(t))
		if err != nil || !info.StartedByEnvstack || f.started != 1 || !strings.HasSuffix(info.Log, "dockerd.log") {
			t.Fatalf("info %+v, err %v, started %d", info, err, f.started)
		}
	})
	t.Run("waits for a daemon that is stopping, then starts one", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: -2, alive: 3}
		info, err := Ensure(context.Background(), f.opts(t))
		if err != nil || !info.StartedByEnvstack || f.started != 1 || f.startedAt != 4 {
			t.Fatalf("info %+v, err %v, started %d after %d checks", info, err, f.started, f.startedAt)
		}
	})
	t.Run("waits for a daemon that is starting", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: 3, alive: -1}
		info, err := Ensure(context.Background(), f.opts(t))
		if err != nil || info.StartedByEnvstack || f.started != 0 {
			t.Fatalf("info %+v, err %v, started %d", info, err, f.started)
		}
	})
	t.Run("a daemon that is running but never answers", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: -1, alive: -1}
		o := f.opts(t)
		o.Wait = 700 * time.Millisecond
		_, err := Ensure(context.Background(), o)
		var de *DaemonError
		if !errors.As(err, &de) || f.started != 0 || !strings.Contains(de.Message, "is running but didn't answer") {
			t.Fatalf("err %v, started %d", err, f.started)
		}
	})
	t.Run("not root", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: -1}
		o := f.opts(t)
		o.Euid = 1000
		_, err := Ensure(context.Background(), o)
		var de *DaemonError
		if !errors.As(err, &de) || f.started != 0 || !strings.Contains(de.Fix, "systemctl start docker") {
			t.Fatalf("err %v, started %d", err, f.started)
		}
	})
	t.Run("mac", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: -1}
		o := f.opts(t)
		o.GOOS = "darwin"
		_, err := Ensure(context.Background(), o)
		var de *DaemonError
		if !errors.As(err, &de) || f.started != 0 || !strings.Contains(de.Fix, "colima start") {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("dockerd exits", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: -1, exitEarly: true}
		_, err := Ensure(context.Background(), f.opts(t))
		var de *DaemonError
		if !errors.As(err, &de) || !strings.Contains(de.Message, "stopped right after") || len(de.LogTail) != 2 {
			t.Fatalf("err %#v", err)
		}
	})
	t.Run("dockerd never answers", func(t *testing.T) {
		f := &fake{tools: all, compose: true, answerAt: -1}
		o := f.opts(t)
		o.Wait = 700 * time.Millisecond
		_, err := Ensure(context.Background(), o)
		var de *DaemonError
		if !errors.As(err, &de) || !strings.Contains(de.Message, "didn't answer within") {
			t.Fatalf("err %v", err)
		}
	})
	t.Run("no docker", func(t *testing.T) {
		for goos, hint := range map[string]string{"linux": "get.docker.com", "darwin": "OrbStack", "windows": "Docker Desktop"} {
			f := &fake{tools: map[string]bool{}}
			o := f.opts(t)
			o.GOOS = goos
			_, err := Ensure(context.Background(), o)
			var me *MissingError
			if !errors.As(err, &me) || me.Tool != "docker" || !strings.Contains(me.Fix, hint) {
				t.Fatalf("%s: err %v", goos, err)
			}
		}
	})
	t.Run("no compose plugin", func(t *testing.T) {
		f := &fake{tools: all}
		_, err := Ensure(context.Background(), f.opts(t))
		var me *MissingError
		if !errors.As(err, &me) || me.Tool != "docker compose" || !strings.Contains(me.Fix, "not a docker command") {
			t.Fatalf("err %v", err)
		}
	})
}

func TestFindProxy(t *testing.T) {
	ca := filepath.Join(t.TempDir(), "ca.crt")
	if err := os.WriteFile(ca, []byte("cert"), 0o644); err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"https_proxy": "http://127.0.0.1:3128", "NO_PROXY": "localhost", "SSL_CERT_FILE": "/nope", "CURL_CA_BUNDLE": ca}
	p := FindProxy(func(k string) (string, bool) { v, ok := env[k]; return v, ok })
	if p == nil || p.Env["HTTPS_PROXY"] != "http://127.0.0.1:3128" || p.Env["https_proxy"] == "" || p.Env["no_proxy"] != "localhost" || p.CAFile != ca {
		t.Fatalf("got %+v", p)
	}
	if _, has := p.Env["HTTP_PROXY"]; has {
		t.Fatal("HTTP_PROXY isn't set, so it shouldn't be passed")
	}
	if FindProxy(func(string) (string, bool) { return "", false }) != nil {
		t.Fatal("no proxy and no bundle should give nil")
	}
}

func TestIsCertProblem(t *testing.T) {
	if !IsCertProblem("go: downloading x: tls: failed to verify certificate: x509: certificate signed by unknown authority") {
		t.Fatal("x509 not caught")
	}
	if IsCertProblem("connection refused") {
		t.Fatal("false positive")
	}
}

func TestTailLines(t *testing.T) {
	if got := TailLines([]byte("a\nb\nc\n"), 2); strings.Join(got, ",") != "b,c" {
		t.Fatalf("got %v", got)
	}
	if got := TailLines(nil, 2); got == nil || len(got) != 0 {
		t.Fatalf("got %#v", got)
	}
	if Tail("/no/such/file", 3) != nil {
		t.Fatal("a missing file should give nil")
	}
}
