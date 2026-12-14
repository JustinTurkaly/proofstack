// Package compose runs one instance's Compose project: start the
// dependencies with up --wait, read their state and published ports,
// read their logs, and take the project down. Every call names the
// project, so instances never touch each other's containers.
package compose

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// Project is one instance's Compose project.
type Project struct {
	Name  string   // the Compose project name, like adtracer-main
	Dir   string   // the project directory, where the stack file is
	Files []string // the repo's compose files, relative to Dir, in order
	// Override is an extra compose file Envstack wrote for this instance,
	// such as the proxy settings for builds. Empty when there is none.
	Override string
	// Run runs docker with args in dir and returns stdout and stderr.
	// Tests replace it.
	Run func(ctx context.Context, dir string, args ...string) (stdout, stderr []byte, err error)
}

// Args are the docker arguments for a compose command on this project.
func (p *Project) Args(args ...string) []string {
	full := []string{"compose", "-p", p.Name, "--project-directory", p.Dir}
	for _, f := range p.Files {
		full = append(full, "-f", f)
	}
	if p.Override != "" {
		full = append(full, "-f", p.Override)
	}
	return append(full, args...)
}

func (p *Project) run(ctx context.Context, args ...string) ([]byte, []byte, error) {
	full := p.Args(args...)
	r := p.Run
	if r == nil {
		r = run
	}
	return r(ctx, p.Dir, full...)
}

func run(ctx context.Context, dir string, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, "docker", args...)
	cmd.Dir = dir
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	return out.Bytes(), errb.Bytes(), err
}

// UpError is a failed up, with what Compose said.
type UpError struct {
	Output string
}

func (e *UpError) Error() string { return "docker compose up failed: " + lastLines(e.Output, 3) }

// Up starts services and waits until each is healthy, running (when it
// has no healthcheck) or, for a one-shot container, exited.
func (p *Project) Up(ctx context.Context, services []string, timeout time.Duration) error {
	if len(services) == 0 {
		return nil
	}
	// Compose takes whole seconds and reads 0 as no limit: round up.
	secs := int((timeout + time.Second - 1) / time.Second)
	if secs < 1 {
		secs = 1
	}
	args := []string{"up", "--detach", "--wait", "--wait-timeout", strconv.Itoa(secs), "--remove-orphans"}
	args = append(args, services...)
	out, errb, err := p.run(ctx, args...)
	if err != nil {
		return &UpError{Output: strings.TrimSpace(string(out) + "\n" + string(errb))}
	}
	return nil
}

// StartOneShots starts one-shot services (init containers) without
// waiting, then waits until each has exited or timeout runs out. Compose's
// own --wait treats any exit as a failure, even exit 0, so one-shots are
// started apart from the rest. It returns their containers as they ended.
func (p *Project) StartOneShots(ctx context.Context, services []string, timeout time.Duration) (map[string]*Container, error) {
	if len(services) == 0 {
		return nil, nil
	}
	args := append([]string{"up", "--detach"}, services...)
	if out, errb, err := p.run(ctx, args...); err != nil {
		return nil, &UpError{Output: strings.TrimSpace(string(out) + "\n" + string(errb))}
	}
	deadline := time.Now().Add(timeout)
	for {
		ps, err := p.Ps(ctx)
		if err != nil {
			return nil, err
		}
		done := true
		for _, s := range services {
			if c := ps[s]; c == nil || c.State != "exited" {
				done = false
			}
		}
		if done || time.Now().After(deadline) {
			return ps, nil
		}
		select {
		case <-ctx.Done():
			return ps, ctx.Err()
		case <-time.After(500 * time.Millisecond):
		}
	}
}

// Container is one service's container as Compose reports it.
type Container struct {
	Service  string
	State    string // running, exited, created, restarting...
	Health   string // healthy, unhealthy, starting, or empty with no healthcheck
	ExitCode int
	// Ports maps each published container port to its host port.
	Ports map[int]int
	// Image is the image the container runs, as Compose names it, and
	// ID is the container's id.
	Image string
	ID    string
}

type psEntry struct {
	ID         string `json:"ID"`
	Image      string `json:"Image"`
	Service    string `json:"Service"`
	State      string `json:"State"`
	Health     string `json:"Health"`
	ExitCode   int    `json:"ExitCode"`
	Publishers []struct {
		URL           string `json:"URL"`
		TargetPort    int    `json:"TargetPort"`
		PublishedPort int    `json:"PublishedPort"`
		Protocol      string `json:"Protocol"`
	} `json:"Publishers"`
}

// Ps returns every container of the project, stopped ones too, by service.
func (p *Project) Ps(ctx context.Context) (map[string]*Container, error) {
	out, errb, err := p.run(ctx, "ps", "--all", "--format", "json")
	if err != nil {
		return nil, fmt.Errorf("docker compose ps failed: %s", lastLines(string(errb), 3))
	}
	return parsePs(out)
}

// parsePs reads ps --format json, which is one JSON object per line in
// current Compose and a JSON array in older releases.
func parsePs(out []byte) (map[string]*Container, error) {
	out = bytes.TrimSpace(out)
	var entries []psEntry
	if len(out) > 0 && out[0] == '[' {
		if err := json.Unmarshal(out, &entries); err != nil {
			return nil, fmt.Errorf("can't read docker compose ps: %w", err)
		}
	} else {
		for _, line := range bytes.Split(out, []byte("\n")) {
			line = bytes.TrimSpace(line)
			if len(line) == 0 {
				continue
			}
			var e psEntry
			if err := json.Unmarshal(line, &e); err != nil {
				return nil, fmt.Errorf("can't read docker compose ps: %w", err)
			}
			entries = append(entries, e)
		}
	}
	m := map[string]*Container{}
	for _, e := range entries {
		c := &Container{Service: e.Service, State: e.State, Health: e.Health, ExitCode: e.ExitCode, Ports: map[int]int{}, Image: e.Image, ID: e.ID}
		for _, pub := range e.Publishers {
			if pub.PublishedPort == 0 || (pub.Protocol != "" && pub.Protocol != "tcp") {
				continue
			}
			// Compose lists 0.0.0.0 and :: separately; either gives the port.
			if _, seen := c.Ports[pub.TargetPort]; !seen || !strings.Contains(pub.URL, ":") {
				c.Ports[pub.TargetPort] = pub.PublishedPort
			}
		}
		m[e.Service] = c
	}
	return m, nil
}

// ImageIDs returns the image id (sha256:...) each running container's
// image has, by service, so a run can say exactly what it ran against.
func (p *Project) ImageIDs(ctx context.Context, ps map[string]*Container) (map[string]string, error) {
	var ids, services []string
	for name, c := range ps {
		if c.ID != "" {
			ids = append(ids, c.ID)
			services = append(services, name)
		}
	}
	if len(ids) == 0 {
		return map[string]string{}, nil
	}
	cmd := exec.CommandContext(ctx, "docker", append([]string{"inspect", "--type", "container", "--format", "{{.Image}}"}, ids...)...)
	var errb bytes.Buffer
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("docker inspect failed: %s", lastLines(errb.String(), 3))
	}
	return imageIDs(services, out), nil
}

// imageIDs pairs docker inspect's lines, one per container, with the
// services they were asked for in.
func imageIDs(services []string, out []byte) map[string]string {
	m := map[string]string{}
	lines := strings.Split(strings.TrimSpace(string(out)), "\n")
	for i, svc := range services {
		if i < len(lines) && strings.TrimSpace(lines[i]) != "" {
			m[svc] = strings.TrimSpace(lines[i])
		}
	}
	return m
}

// Logs returns the last n lines a service's container wrote.
func (p *Project) Logs(ctx context.Context, service string, n int) ([]string, error) {
	args := []string{"logs", "--no-color", "--no-log-prefix", "--tail", strconv.Itoa(n), service}
	var out []byte
	var err error
	if p.Run != nil {
		var errb []byte
		out, errb, err = p.Run(ctx, p.Dir, p.Args(args...)...)
		out = append(out, errb...)
	} else {
		// Containers write to both streams and Compose passes each through,
		// so one buffer keeps the lines in the order they came.
		cmd := exec.CommandContext(ctx, "docker", p.Args(args...)...)
		cmd.Dir = p.Dir
		out, err = cmd.CombinedOutput()
	}
	if err != nil {
		return nil, fmt.Errorf("docker compose logs %s failed: %s", service, lastLines(string(out), 3))
	}
	all := strings.TrimRight(string(out), "\n")
	if all == "" {
		return []string{}, nil
	}
	lines := strings.Split(all, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return lines, nil
}

// Down stops and removes the project's containers and network, and its
// volumes unless keepData.
func (p *Project) Down(ctx context.Context, keepData bool) error {
	args := []string{"down", "--remove-orphans", "--timeout", "10"}
	if !keepData {
		args = append(args, "--volumes")
	}
	out, errb, err := p.run(ctx, args...)
	if err != nil {
		return fmt.Errorf("docker compose down failed: %s", lastLines(string(out)+string(errb), 3))
	}
	return nil
}

// Mock is a WireMock service Envstack adds for a part that runs as a mock.
type Mock struct {
	Service string // the Compose service name, like envstack-mock-billing
	Image   string
	Dir     string // the mappings folder on the host, absolute
	Port    int    // the host port for WireMock's 8080
	// Root says Dir holds mappings/ (and maybe __files/) rather than being
	// the mappings folder itself.
	Root bool
}

// OverrideSpec is what goes in an instance's own compose file.
type OverrideSpec struct {
	Built    []string          // services Compose builds, which get the proxy
	ProxyEnv map[string]string // the machine's proxy settings
	CADir    string            // a folder holding ca.crt, or ""
	Mocks    []Mock
	// Ports replaces the host ports a compose service publishes, as
	// "127.0.0.1:HOST:CONTAINER" with HOST empty for Compose to pick.
	// The list replaces the compose file's own (Compose's !override).
	Ports map[string][]string
}

// BuildOverride is the compose file that hands the machine's proxy
// settings and certificate bundle to each service Compose builds.
func BuildOverride(services []string, proxyEnv map[string]string, caDir string) ([]byte, error) {
	return Override(OverrideSpec{Built: services, ProxyEnv: proxyEnv, CADir: caDir})
}

// Override is the compose file Envstack writes for one instance. Builds
// get the machine's proxy and run on the host network so they reach a
// proxy on 127.0.0.1. The certificate bundle is an extra build context
// named envstack-ca, holding ca.crt; a Dockerfile trusts it with
//
//	COPY --from=envstack-ca ca.crt /usr/local/share/ca-certificates/envstack.crt
//	RUN update-ca-certificates
//
// and the ENVSTACK_CA_CERT build argument names that file. Each mock is a
// WireMock service with its mappings mounted read-only and port 8080
// published on 127.0.0.1.
func Override(o OverrideSpec) ([]byte, error) {
	svcs := map[string]any{}
	if len(o.ProxyEnv) > 0 || o.CADir != "" {
		for _, s := range o.Built {
			args := map[string]string{}
			for k, v := range o.ProxyEnv {
				args[k] = v
			}
			build := map[string]any{"network": "host", "args": args}
			if o.CADir != "" {
				args["ENVSTACK_CA_CERT"] = "/usr/local/share/ca-certificates/envstack.crt"
				build["additional_contexts"] = map[string]string{"envstack-ca": o.CADir}
			}
			svcs[s] = map[string]any{"build": build}
		}
	}
	for _, m := range o.Mocks {
		target := "/home/wiremock/mappings"
		if m.Root {
			target = "/home/wiremock"
		}
		svcs[m.Service] = map[string]any{
			"image":   m.Image,
			"ports":   []string{fmt.Sprintf("127.0.0.1:%d:8080", m.Port)},
			"volumes": []string{m.Dir + ":" + target + ":ro"},
			"command": []string{"--disable-banner"},
			"labels":  map[string]string{"dev.envstack.mock": "true"},
		}
	}
	for n, ports := range o.Ports {
		svc, _ := svcs[n].(map[string]any)
		if svc == nil {
			svc = map[string]any{}
			svcs[n] = svc
		}
		svc["ports"] = ports
	}
	// JSON is YAML, so Compose reads this as it is.
	b, err := json.MarshalIndent(map[string]any{"services": svcs}, "", "  ")
	if err != nil {
		return nil, err
	}
	if len(o.Ports) > 0 {
		// Compose merges a ports list with the compose file's own, so the
		// fixed ports would stay; the !override tag replaces them, and
		// JSON can't carry a tag.
		if b, err = tagOverride(b, o.Ports); err != nil {
			return nil, err
		}
	}
	return append([]byte("# Written by envstack for this instance. Not a file to edit.\n"), append(bytes.TrimRight(b, "\n"), '\n')...), nil
}

// tagOverride re-encodes the override as YAML with each replaced ports
// list tagged !override.
func tagOverride(b []byte, ports map[string][]string) ([]byte, error) {
	var doc yaml.Node
	if err := yaml.Unmarshal(b, &doc); err != nil {
		return nil, err
	}
	svcs := mapValue(doc.Content[0], "services")
	for n := range ports {
		if p := mapValue(mapValue(svcs, n), "ports"); p != nil {
			p.Tag, p.Style = "!override", 0
		}
	}
	clearStyle(doc.Content[0])
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(&doc); err != nil {
		return nil, err
	}
	return out.Bytes(), enc.Close()
}

func mapValue(m *yaml.Node, key string) *yaml.Node {
	if m == nil || m.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(m.Content); i += 2 {
		if m.Content[i].Value == key {
			return m.Content[i+1]
		}
	}
	return nil
}

// clearStyle drops the flow and quoting styles JSON parses as, so the
// file reads as plain YAML; the encoder still quotes what needs it.
func clearStyle(n *yaml.Node) {
	n.Style = 0
	for _, c := range n.Content {
		clearStyle(c)
	}
}

// Stop stops services and keeps their containers and data, for parts the
// instance no longer needs.
func (p *Project) Stop(ctx context.Context, services []string) error {
	if len(services) == 0 {
		return nil
	}
	out, errb, err := p.run(ctx, append([]string{"stop"}, services...)...)
	if err != nil {
		return fmt.Errorf("docker compose stop failed: %s", lastLines(string(out)+string(errb), 3))
	}
	return nil
}

func lastLines(s string, n int) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return "no output"
	}
	lines := strings.Split(s, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, " / ")
}
