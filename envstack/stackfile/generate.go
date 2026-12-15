package stackfile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"go.yaml.in/yaml/v3"
)

// GeneratedFile is the compose file Envstack writes for a stack file that
// defines its dependencies itself.
const GeneratedFile = "compose.envstack.yaml"

// Header lines of the generated file. The stack line ties the file to the
// stack file it came from; the body line lets up tell a hand edit.
const (
	stackHashLine = "# envstack-stack-sha256: "
	bodyHashLine  = "# envstack-body-sha256: "
)

// preset is what a preset fills in. Every part can be set in the stack
// file instead.
type preset struct {
	image   string // without the tag
	tag     string // the default tag; version: replaces it
	env     map[string]string
	command []string
	test    []string // the healthcheck
	every   string   // the healthcheck interval
	retries int
	data    string // the folder the data volume mounts on
}

var presets = map[string]preset{
	"postgres": {image: "postgres", tag: "16-alpine", env: map[string]string{"POSTGRES_PASSWORD": "postgres"},
		test: []string{"CMD", "pg_isready", "-h", "127.0.0.1"}, every: "1s", retries: 60, data: "/var/lib/postgresql/data"},
	"pulsar": {image: "apachepulsar/pulsar", tag: "4.0.4", command: []string{"bin/pulsar", "standalone", "-nfw", "-nss"},
		test:  []string{"CMD-SHELL", "curl -fs localhost:8080/admin/v2/namespaces/public | grep -q public/default"},
		every: "2s", retries: 90, data: "/pulsar/data"},
	"aerospike": {image: "aerospike/aerospike-server", tag: "7.2",
		test: []string{"CMD-SHELL", "asinfo -v status | grep -q ok"}, every: "1s", retries: 60, data: "/opt/aerospike/data"},
	"redis": {image: "redis", tag: "7-alpine",
		test: []string{"CMD", "redis-cli", "ping"}, every: "1s", retries: 30, data: "/data"},
	"wiremock": {image: "wiremock/wiremock", tag: "3.9.1",
		test:  []string{"CMD-SHELL", "curl -fs localhost:8080/__admin/health || wget -qO- localhost:8080/__admin/health"},
		every: "1s", retries: 60, data: ""},
}

// Presets lists the preset names.
func Presets() []string {
	out := make([]string, 0, len(presets))
	for n := range presets {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// GeneratedPath is where the generated compose file goes.
func (f *File) GeneratedPath() string { return filepath.Join(f.Dir, GeneratedFile) }

// GenerateCompose returns the compose file for a generated stack: a
// header naming the stack file and its hash, then one service for each
// dependency with an image or preset. Plain docker compose -f
// compose.envstack.yaml up runs it.
func (f *File) GenerateCompose() ([]byte, error) {
	src, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	body, err := f.composeBody()
	if err != nil {
		return nil, err
	}
	return withHeader(filepath.Base(f.Path), sum(src), body), nil
}

func withHeader(stackName, stackSum string, body []byte) []byte {
	var b bytes.Buffer
	fmt.Fprintf(&b, "# Written by envstack from %s. Don't edit it here: change %s and run\n", stackName, stackName)
	fmt.Fprintf(&b, "# envstack up again, or run envstack compose eject to keep this file as your own.\n")
	fmt.Fprintf(&b, "# It runs as it is: docker compose -f %s up\n", GeneratedFile)
	b.WriteString(stackHashLine + stackSum + "\n")
	b.WriteString(bodyHashLine + sum(body) + "\n")
	b.Write(body)
	return b.Bytes()
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// composeBody is the generated file without its header.
func (f *File) composeBody() ([]byte, error) {
	svcs := map[string]any{}
	vols := map[string]any{}
	for _, n := range sortedKeys(f.Dependencies) {
		d := f.Dependencies[n]
		if d.Image == "" && d.Preset == "" {
			continue // a mock-only API: the instance's override adds it
		}
		svc, named, err := f.composeService(n, d)
		if err != nil {
			return nil, err
		}
		svcs[n] = svc
		for _, v := range named {
			vols[v] = map[string]any{}
		}
	}
	doc := map[string]any{"services": svcs}
	if len(vols) > 0 {
		doc["volumes"] = vols
	}
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if err := enc.Encode(doc); err != nil {
		return nil, err
	}
	if err := enc.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// composeService is one dependency's compose service, and the name of its
// data volume if it has one.
func (f *File) composeService(n string, d *Dependency) (map[string]any, []string, error) {
	p := presets[d.Preset]
	svc := map[string]any{}
	image := d.Image
	if image == "" {
		tag := p.tag
		if d.Version != "" {
			tag = d.Version
		}
		image = p.image + ":" + tag
	}
	svc["image"] = image

	env := map[string]string{}
	for k, v := range p.env {
		env[k] = v
	}
	for k, v := range d.Env {
		cv, err := composeValue(plainValue(v))
		if err != nil {
			return nil, nil, fmt.Errorf("dependencies.%s.env.%s: %w", n, k, err)
		}
		env[k] = cv
	}
	if len(env) > 0 {
		svc["environment"] = env
	}

	var ports []string
	seen := map[int]bool{}
	for _, cp := range f.DepPorts(n) {
		if hp := f.FixedDepPort(n, cp); hp != 0 {
			ports = append(ports, fmt.Sprintf("%d:%d", hp, cp))
		} else {
			ports = append(ports, strconv.Itoa(cp)) // Compose picks the host port
		}
		seen[cp] = true
	}
	if len(ports) > 0 {
		svc["ports"] = ports
	}

	cmd := p.command
	if len(d.Command) > 0 {
		cmd = d.Command
	}
	if len(cmd) > 0 {
		svc["command"] = cmd
	}

	var named, volumes []string
	if p.data != "" {
		named = append(named, n+"-data")
		volumes = append(volumes, n+"-data:"+p.data)
	}
	for _, v := range d.Volumes {
		volumes = append(volumes, v)
		if src, _, ok := strings.Cut(v, ":"); ok && namedVolume(src) {
			named = append(named, src) // compose needs it declared at the top
		}
	}
	if len(volumes) > 0 {
		svc["volumes"] = volumes
	}

	if hc, err := healthcheck(d.Healthcheck, p, f.DepPorts(n)); err != nil {
		return nil, nil, fmt.Errorf("dependencies.%s.healthcheck: %w", n, err)
	} else if hc != nil {
		svc["healthcheck"] = hc
	}
	if len(d.DependsOn) > 0 {
		dep := map[string]any{}
		for _, o := range d.DependsOn {
			cond := "service_started"
			if od := f.Dependencies[o]; od != nil && (od.Healthcheck != nil || presets[od.Preset].test != nil) {
				cond = "service_healthy"
			}
			dep[o] = map[string]string{"condition": cond}
		}
		svc["depends_on"] = dep
	}
	svc["labels"] = map[string]string{"dev.envstack.generated": "true"}
	return svc, named, nil
}

// namedVolume reports whether a volume source is a name, not a host path.
func namedVolume(src string) bool {
	return src != "" && !strings.HasPrefix(src, "/") && !strings.HasPrefix(src, ".") &&
		!strings.HasPrefix(src, "~") && !strings.HasPrefix(src, "$")
}

// composeValue writes a dependency env value for Compose: ${env.NAME}
// becomes Compose's own ${NAME} (with its :-default), a lone $ is doubled
// so Compose keeps it, and any other reference is refused, since only
// Envstack can fill those and Compose reads this file alone.
func composeValue(s string) (string, error) {
	var b strings.Builder
	last := 0
	esc := func(t string) string { return strings.ReplaceAll(t, "$", "$$") }
	for _, m := range reRef.FindAllStringSubmatchIndex(s, -1) {
		b.WriteString(esc(s[last:m[0]]))
		last = m[1]
		if s[m[0]:m[1]] == "$${" {
			b.WriteString("$${")
			continue
		}
		r, err := parseRef(s[m[2]:m[3]])
		if err != nil {
			return "", err
		}
		if r.Field != "env" {
			return "", fmt.Errorf("${%s} can't go in a generated compose file; only ${env.NAME} can", r.Raw)
		}
		if r.Default != nil {
			b.WriteString("${" + r.Env + ":-" + esc(*r.Default) + "}")
		} else {
			b.WriteString("${" + r.Env + "}")
		}
	}
	b.WriteString(esc(s[last:]))
	return b.String(), nil
}

func plainValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return fmt.Sprint(x)
	}
}

// healthcheck turns a stack-file check into a compose healthcheck, or
// gives the preset's.
func healthcheck(c *Check, p preset, ports []int) (map[string]any, error) {
	if c == nil {
		if p.test == nil {
			return nil, nil
		}
		return map[string]any{"test": p.test, "interval": p.every, "retries": p.retries}, nil
	}
	port := 0
	if len(ports) > 0 {
		port = ports[0]
	}
	var test []string
	switch {
	case c.HTTP != "":
		target := c.HTTP
		if i := strings.IndexByte(target, ' '); i > 0 {
			target = strings.TrimSpace(target[i+1:]) // compose checks only GET
		}
		if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
			if port == 0 {
				return nil, fmt.Errorf("an http check needs a published port")
			}
			target = fmt.Sprintf("http://localhost:%d%s", port, target)
		}
		test = []string{"CMD-SHELL", fmt.Sprintf("curl -fs %s >/dev/null || wget -qO- %s >/dev/null", target, target)}
	case c.TCP:
		if port == 0 {
			return nil, fmt.Errorf("a tcp check needs a published port")
		}
		// /dev/tcp is bash's, so the fallback runs bash, not sh.
		test = []string{"CMD-SHELL", fmt.Sprintf("nc -z localhost %d || bash -c 'exec 3<>/dev/tcp/localhost/%d'", port, port)}
	case len(c.Command) == 1:
		test = []string{"CMD-SHELL", c.Command[0]}
	case len(c.Command) > 1:
		test = append([]string{"CMD"}, c.Command...)
	default:
		return nil, fmt.Errorf("names no http, tcp or command check")
	}
	every := time.Second
	if c.Interval != "" {
		d, err := time.ParseDuration(c.Interval)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("interval %q isn't a duration", c.Interval)
		}
		every = d
	}
	within := time.Minute
	if c.Timeout != "" {
		d, err := time.ParseDuration(c.Timeout)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("timeout %q isn't a duration", c.Timeout)
		}
		within = d
	}
	retries := int(within / every)
	if retries < 1 {
		retries = 1
	}
	return map[string]any{"test": test, "interval": every.String(), "retries": retries}, nil
}

// EditedError says the generated file was changed by hand since Envstack
// wrote it, so writing it again would lose the change.
type EditedError struct{ Path string }

func (e *EditedError) Error() string {
	return e.Path + " was changed by hand since envstack wrote it"
}

// GeneratedState says how the file on disk compares with what Envstack
// would write now.
type GeneratedState int

const (
	GeneratedMissing GeneratedState = iota // not there yet
	GeneratedSame                          // already what Envstack would write
	GeneratedStale                         // Envstack's, from an older stack file
	GeneratedEdited                        // changed by hand, or not Envstack's
)

// CheckGenerated compares the file on disk with want.
func CheckGenerated(path string, want []byte) (GeneratedState, error) {
	have, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return GeneratedMissing, nil
	}
	if err != nil {
		return 0, err
	}
	if bytes.Equal(have, want) {
		return GeneratedSame, nil
	}
	_, bodySum, body, ok := splitHeader(have)
	if !ok || sum(body) != bodySum {
		return GeneratedEdited, nil
	}
	return GeneratedStale, nil
}

// splitHeader reads the hash lines and the body of a generated file.
func splitHeader(b []byte) (stackSum, bodySum string, body []byte, ok bool) {
	rest := b
	for len(rest) > 0 && rest[0] == '#' {
		i := bytes.IndexByte(rest, '\n')
		if i < 0 {
			return "", "", nil, false
		}
		line := string(rest[:i])
		switch {
		case strings.HasPrefix(line, stackHashLine):
			stackSum = strings.TrimPrefix(line, stackHashLine)
		case strings.HasPrefix(line, bodyHashLine):
			bodySum = strings.TrimPrefix(line, bodyHashLine)
		}
		rest = rest[i+1:]
	}
	return stackSum, bodySum, rest, stackSum != "" && bodySum != ""
}

// WriteGenerated writes the generated compose file when it's missing or
// came from an older stack file. It returns what it found, and an
// EditedError, writing nothing, when the file was changed by hand.
func (f *File) WriteGenerated() (GeneratedState, error) {
	want, err := f.GenerateCompose()
	if err != nil {
		return 0, err
	}
	path := f.GeneratedPath()
	st, err := CheckGenerated(path, want)
	if err != nil {
		return 0, err
	}
	switch st {
	case GeneratedEdited:
		return st, &EditedError{Path: GeneratedFile}
	case GeneratedSame:
		return st, nil
	}
	return st, os.WriteFile(path, want, 0o644)
}

// UseGenerated points a generated stack at its compose file, once it is
// written, so the rest of up runs it as it runs a named compose file.
func (f *File) UseGenerated() error {
	if !f.Generated() {
		return nil
	}
	f.Compose = StrList{GeneratedFile}
	f.fromGenerated = true
	if ps := f.loadCompose(filepath.Base(f.Path)); len(ps) > 0 {
		return &Error{Problems: ps}
	}
	return nil
}

// FromGenerated reports whether the compose file is the one Envstack wrote.
func (f *File) FromGenerated() bool { return f.fromGenerated }
