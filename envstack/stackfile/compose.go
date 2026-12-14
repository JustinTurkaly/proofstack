package stackfile

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// ComposeService is what Envstack needs to know about one service in the
// repo's compose files. Envstack only reads these files; it never writes them.
type ComposeService struct {
	Name string
	File string // the compose file that last defined it, relative to the repo
	Line int
	// Ports maps a container port to the host port Compose publishes it on.
	// 0 means Compose picks the host port at start.
	Ports       map[int]int
	Healthcheck bool // the service has a healthcheck that isn't disabled
	// PortProblems are ports Envstack couldn't read. They only matter when
	// the stack uses the service.
	PortProblems []Problem
	OneShot      bool // restart: "no" with no ports, likely an init container
	Build        bool // Compose builds its image, so a proxy certificate may matter
}

// ContainerPorts lists the published container ports, smallest first.
func (c *ComposeService) ContainerPorts() []int {
	out := make([]int, 0, len(c.Ports))
	for p := range c.Ports {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}

// loadCompose reads the compose files the stack file names and checks the
// dependencies against them.
func (f *File) loadCompose(name string) []Problem {
	if len(f.Compose) == 0 {
		return nil
	}
	f.ComposeServices = map[string]*ComposeService{}
	dotenv := readDotEnv(filepath.Join(f.Dir, ".env"))
	var ps []Problem
	for i, c := range f.Compose {
		p := "$.compose"
		if len(f.Compose) > 1 {
			p = fmt.Sprintf("$.compose[%d]", i)
		}
		where := Problem{File: name, Line: f.lines.at(p), Path: p}
		if filepath.IsAbs(c) || strings.HasPrefix(filepath.Clean(c), "..") {
			where.Message = fmt.Sprintf("names %q, which is outside the repo", c)
			where.Fix = "name a compose file inside the repo, relative to the stack file"
			ps = append(ps, where)
			continue
		}
		b, err := os.ReadFile(filepath.Join(f.Dir, c))
		if err != nil {
			where.Message = fmt.Sprintf("names %q, which can't be read: %v", c, unwrapPathErr(err))
			where.Fix = "check the path; it is relative to the stack file"
			ps = append(ps, where)
			continue
		}
		ps = append(ps, readCompose(c, b, dotenv, f.ComposeServices)...)
	}
	if len(ps) > 0 {
		return ps
	}
	known := sortedKeys(f.ComposeServices)
	for _, n := range sortedKeys(f.Dependencies) {
		d := f.Dependencies[n]
		cs := f.ComposeServices[n]
		p := "$.dependencies." + n
		if cs == nil {
			if f.MockOnly(n) {
				continue // an outside API Envstack mocks: it isn't in compose
			}
			ps = append(ps, Problem{File: name, Line: f.lines.at(p), Path: p,
				Message: fmt.Sprintf("is not a service in %s", strings.Join(f.Compose, ", ")),
				Fix:     fixName(n, known) + "; or, for an outside API with no compose service, give it only mock: { wiremock: DIR }"})
			continue
		}
		ps = append(ps, cs.PortProblems...)
		if d.Wait != "completed" && !cs.Healthcheck {
			f.Warnings = append(f.Warnings, Problem{File: cs.File, Line: cs.Line, Path: p,
				Message: n + " has no healthcheck in " + cs.File + ", so Envstack can only wait for it to start, not to be ready",
				Fix:     "add a healthcheck to " + n + " in " + cs.File + ", or wait: completed if it's a one-shot container"})
		}
	}
	return ps
}

// readCompose adds the services of one compose file to into. Later files
// override earlier ones, as Compose does with -f a -f b.
func readCompose(file string, b []byte, dotenv map[string]string, into map[string]*ComposeService) []Problem {
	v, l, err := parseYAML(b)
	if err != nil {
		return []Problem{{File: file, Line: yamlLine(err), Message: "isn't valid YAML: " + yamlMessage(err),
			Fix: "fix the compose file; docker compose config shows what Compose makes of it"}}
	}
	doc, _ := v.(map[string]any)
	svcs, ok := doc["services"].(map[string]any)
	if !ok {
		return []Problem{{File: file, Line: 1, Message: "has no services", Fix: "name a compose file with a services: section"}}
	}
	var ps []Problem
	for _, n := range sortedKeys(svcs) {
		m, _ := svcs[n].(map[string]any)
		path := "$.services." + n
		cs := into[n]
		if cs == nil {
			cs = &ComposeService{Name: n, Ports: map[int]int{}}
			into[n] = cs
		}
		cs.File, cs.Line = file, l.at(path)
		if hc, ok := m["healthcheck"].(map[string]any); ok {
			cs.Healthcheck = hc["disable"] != true && hc["test"] != nil
			if t, ok := hc["test"].([]any); ok && len(t) > 0 && t[0] == "NONE" {
				cs.Healthcheck = false
			}
		}
		if r, ok := m["restart"].(string); ok && r == "no" {
			cs.OneShot = true
		}
		if _, ok := m["build"]; ok {
			cs.Build = true
		}
		ports, _ := m["ports"].([]any)
		for i, p := range ports {
			target, published, err := composePortEnv(p, dotenv)
			if err != nil {
				pp := fmt.Sprintf("%s.ports[%d]", path, i)
				cs.PortProblems = append(cs.PortProblems, Problem{File: file, Line: l.at(pp), Message: fmt.Sprintf("service %s: port %v %s", n, p, err),
					Fix: `use "HOST:CONTAINER", "CONTAINER", or { target: CONTAINER, published: HOST }`})
				continue
			}
			cs.Ports[target] = published
		}
	}
	return ps
}

var reInlineComment = regexp.MustCompile(`\s#`)

var composeVar = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?::?-([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// interpolate expands ${VAR}, ${VAR:-default} and $VAR the way Compose does
// for the values Envstack reads (only ports): from the environment first,
// then the repo's .env file.
func interpolate(s string, dotenv map[string]string) string {
	return composeVar.ReplaceAllStringFunc(s, func(m string) string {
		g := composeVar.FindStringSubmatch(m)
		name := g[1] + g[3]
		if v, ok := os.LookupEnv(name); ok && v != "" {
			return v
		}
		if v := dotenv[name]; v != "" {
			return v
		}
		return g[2]
	})
}

// readDotEnv reads the KEY=VALUE lines of a .env file, as Compose does.
// A missing file is no error.
func readDotEnv(path string) map[string]string {
	out := map[string]string{}
	b, err := os.ReadFile(path)
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(b), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "export "))
		k, v, ok := strings.Cut(line, "=")
		if !ok || strings.HasPrefix(k, "#") {
			continue
		}
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		} else if i := reInlineComment.FindStringIndex(v); i != nil {
			v = strings.TrimSpace(v[:i[0]])
		}
		out[strings.TrimSpace(k)] = v
	}
	return out
}

// composePort reads one entry of a compose service's ports list and returns
// the container port and the host port (0 when Compose picks it).
func composePort(p any) (target, published int, err error) { return composePortEnv(p, nil) }

func composePortEnv(p any, dotenv map[string]string) (target, published int, err error) {
	switch v := p.(type) {
	case map[string]any:
		t, err := portNum(v["target"], dotenv)
		if err != nil || t == 0 {
			return 0, 0, fmt.Errorf("has no usable target")
		}
		pub := 0
		if v["published"] != nil {
			if pub, err = portNum(v["published"], dotenv); err != nil {
				return 0, 0, err
			}
		}
		return t, pub, nil
	default:
		s := interpolate(fmt.Sprint(v), dotenv)
		s = strings.TrimSuffix(strings.TrimSuffix(s, "/tcp"), "/udp")
		parts := strings.Split(s, ":")
		// [IP:]HOST:CONTAINER or CONTAINER; ranges aren't supported.
		cont := parts[len(parts)-1]
		host := ""
		if len(parts) >= 2 {
			host = parts[len(parts)-2]
		}
		if strings.Contains(cont, "-") || strings.Contains(host, "-") {
			return 0, 0, fmt.Errorf("is a port range, which Envstack doesn't read")
		}
		t, err := strconv.Atoi(cont)
		if err != nil || t <= 0 {
			return 0, 0, fmt.Errorf("has no container port")
		}
		pub := 0
		if host != "" {
			if pub, err = strconv.Atoi(host); err != nil {
				return 0, 0, fmt.Errorf("has a host port that isn't a number")
			}
		}
		return t, pub, nil
	}
}

func portNum(v any, dotenv map[string]string) (int, error) {
	if v == nil {
		return 0, nil
	}
	s := interpolate(fmt.Sprint(v), dotenv)
	n, err := strconv.Atoi(s)
	if err != nil || n < 0 || n > 65535 {
		return 0, fmt.Errorf("has a port that isn't a number: %v", v)
	}
	return n, nil
}

func unwrapPathErr(err error) error {
	if pe, ok := err.(*os.PathError); ok {
		return pe.Err
	}
	return err
}

// fixName suggests the closest of names to n.
func fixName(n string, names []string) string {
	best, bestD := "", 1<<30
	for _, c := range names {
		if d := distance(n, c); d < bestD {
			best, bestD = c, d
		}
	}
	if best != "" && bestD <= max(2, len(n)/3) {
		return fmt.Sprintf("did you mean %q?", best)
	}
	if len(names) == 0 {
		return "add it first"
	}
	return "use one of: " + strings.Join(names, ", ")
}

// distance is the Levenshtein distance between a and b.
func distance(a, b string) int {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)]
}
