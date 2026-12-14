package compose

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

const psLines = `{"Service":"postgres","State":"running","Health":"healthy","ExitCode":0,"Publishers":[{"URL":"0.0.0.0","TargetPort":5432,"PublishedPort":55432,"Protocol":"tcp"},{"URL":"::","TargetPort":5432,"PublishedPort":55432,"Protocol":"tcp"}]}
{"Service":"pulsar-init","State":"exited","Health":"","ExitCode":0,"Publishers":[]}
{"Service":"pulsar","State":"running","Health":"starting","ExitCode":0,"Publishers":[{"URL":"0.0.0.0","TargetPort":8080,"PublishedPort":8079,"Protocol":"tcp"},{"URL":"0.0.0.0","TargetPort":6650,"PublishedPort":0,"Protocol":"tcp"},{"URL":"0.0.0.0","TargetPort":53,"PublishedPort":5353,"Protocol":"udp"}]}
`

func TestParsePs(t *testing.T) {
	for name, in := range map[string]string{"lines": psLines, "array": "[" + strings.ReplaceAll(strings.TrimSpace(psLines), "\n", ",") + "]"} {
		t.Run(name, func(t *testing.T) {
			m, err := parsePs([]byte(in))
			if err != nil {
				t.Fatal(err)
			}
			if len(m) != 3 || m["postgres"].Ports[5432] != 55432 || m["postgres"].Health != "healthy" {
				t.Fatalf("postgres: %+v", m["postgres"])
			}
			if c := m["pulsar-init"]; c.State != "exited" || c.ExitCode != 0 {
				t.Fatalf("pulsar-init: %+v", c)
			}
			if p := m["pulsar"].Ports; len(p) != 1 || p[8080] != 8079 {
				t.Fatalf("unpublished and udp ports should be left out: %v", p)
			}
		})
	}
	if m, err := parsePs(nil); err != nil || len(m) != 0 {
		t.Fatalf("empty: %v %v", m, err)
	}
	if _, err := parsePs([]byte("{oops")); err == nil {
		t.Fatal("bad JSON should fail")
	}
}

// recorder is a fake docker that records each call and answers from a
// script.
type recorder struct {
	calls [][]string
	ps    []string // ps answers in turn; the last repeats
	fail  string   // the subcommand that fails
}

func (r *recorder) run(ctx context.Context, dir string, args ...string) ([]byte, []byte, error) {
	r.calls = append(r.calls, args)
	sub := ""
	for _, a := range args {
		if a == "up" || a == "ps" || a == "logs" || a == "down" {
			sub = a
			break
		}
	}
	if sub == r.fail {
		return []byte("Container x Error"), []byte("dependency failed to start: container x is unhealthy"), errors.New("exit 1")
	}
	switch sub {
	case "ps":
		out := r.ps[0]
		if len(r.ps) > 1 {
			r.ps = r.ps[1:]
		}
		return []byte(out), nil, nil
	case "logs":
		return []byte("line 1\nline 2\nline 3\n"), []byte("err line\n"), nil
	}
	return nil, nil, nil
}

func TestCommands(t *testing.T) {
	r := &recorder{ps: []string{psLines}}
	p := &Project{Name: "adtracer-main", Dir: "/repo", Files: []string{"compose.yaml", "compose.dev.yaml"}, Override: ".envstack/main/compose.override.yaml", Run: r.run}
	ctx := context.Background()
	if err := p.Up(ctx, []string{"postgres", "pulsar"}, 90*time.Second); err != nil {
		t.Fatal(err)
	}
	want := "compose -p adtracer-main --project-directory /repo -f compose.yaml -f compose.dev.yaml -f .envstack/main/compose.override.yaml up --detach --wait --wait-timeout 90 --remove-orphans postgres pulsar"
	if got := strings.Join(r.calls[0], " "); got != want {
		t.Fatalf("up:\n got %s\nwant %s", got, want)
	}
	lines, err := p.Logs(ctx, "postgres", 2)
	if err != nil || strings.Join(lines, ",") != "line 3,err line" {
		t.Fatalf("logs %v %v", lines, err)
	}
	if err := p.Down(ctx, false); err != nil || !strings.HasSuffix(strings.Join(r.calls[len(r.calls)-1], " "), "down --remove-orphans --timeout 10 --volumes") {
		t.Fatalf("down: %v %v", err, r.calls[len(r.calls)-1])
	}
	if err := p.Down(ctx, true); err != nil || strings.Contains(strings.Join(r.calls[len(r.calls)-1], " "), "--volumes") {
		t.Fatalf("down --keep-data removes volumes: %v", r.calls[len(r.calls)-1])
	}
	if err := p.Up(ctx, nil, time.Second); err != nil || len(r.calls) != 4 {
		t.Fatal("up with nothing to start should run nothing")
	}

	// Compose reads 0 as no limit, so part of a second rounds up.
	if err := p.Up(ctx, []string{"postgres"}, 500*time.Millisecond); err != nil || !strings.Contains(strings.Join(r.calls[len(r.calls)-1], " "), "--wait-timeout 1 ") {
		t.Fatalf("short wait: %v %v", err, r.calls[len(r.calls)-1])
	}
	r.fail = "up"
	err = p.Up(ctx, []string{"postgres"}, time.Second)
	var ue *UpError
	if !errors.As(err, &ue) || !strings.Contains(ue.Output, "is unhealthy") || !strings.Contains(err.Error(), "is unhealthy") {
		t.Fatalf("got %v", err)
	}
}

func TestStartOneShots(t *testing.T) {
	running := `{"Service":"init","State":"running","ExitCode":0}`
	done := `{"Service":"init","State":"exited","ExitCode":3}`
	r := &recorder{ps: []string{running, running, done}}
	p := &Project{Name: "x-main", Dir: "/repo", Files: []string{"compose.yaml"}, Run: r.run}
	ps, err := p.StartOneShots(context.Background(), []string{"init"}, 10*time.Second)
	if err != nil || ps["init"].ExitCode != 3 {
		t.Fatalf("got %+v %v", ps["init"], err)
	}
	if got := strings.Join(r.calls[0], " "); !strings.HasSuffix(got, "up --detach init") || strings.Contains(got, "--wait") {
		t.Fatalf("one-shots start without --wait: %s", got)
	}
	// Still running when the time is up: returned as it is.
	r = &recorder{ps: []string{running}}
	p.Run = r.run
	ps, err = p.StartOneShots(context.Background(), []string{"init"}, 600*time.Millisecond)
	if err != nil || ps["init"].State != "running" {
		t.Fatalf("got %+v %v", ps["init"], err)
	}
}

func TestBuildOverride(t *testing.T) {
	b, err := BuildOverride([]string{"web", "api"}, map[string]string{"HTTPS_PROXY": "http://127.0.0.1:3128", "https_proxy": "http://127.0.0.1:3128"}, ".envstack/main/ca")
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if !strings.HasPrefix(s, "# Written by envstack") {
		t.Fatalf("no header:\n%s", s)
	}
	var doc struct {
		Services map[string]struct {
			Build struct {
				Network            string            `json:"network"`
				Args               map[string]string `json:"args"`
				AdditionalContexts map[string]string `json:"additional_contexts"`
			} `json:"build"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(s[strings.Index(s, "{"):]), &doc); err != nil {
		t.Fatal(err)
	}
	api := doc.Services["api"].Build
	if len(doc.Services) != 2 || api.Network != "host" || api.Args["HTTPS_PROXY"] == "" || api.Args["ENVSTACK_CA_CERT"] == "" || api.AdditionalContexts["envstack-ca"] != ".envstack/main/ca" {
		t.Fatalf("got %+v", doc)
	}
	b, _ = BuildOverride([]string{"api"}, map[string]string{"HTTPS_PROXY": "x"}, "")
	if strings.Contains(string(b), "envstack-ca") || strings.Contains(string(b), "ENVSTACK_CA_CERT") {
		t.Fatalf("no bundle, no context:\n%s", b)
	}
}
