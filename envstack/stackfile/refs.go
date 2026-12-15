package stackfile

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// A reference is ${...} in a stack file value:
//
//	${host}             the host every part listens on (127.0.0.1)
//	${port}             this service's own port (services only)
//	${port.N}           the host port published for container port N (dependencies only)
//	${NAME.url}         a service's or dependency's url; also host and port
//	${NAME.admin_url}   a dependency's admin_url
//	${NAME.port.N}      a dependency's published port for container port N
//	${env.NAME}         a variable from the environment; ${env.NAME:-default}
//
// $${ writes a literal ${.
var reRef = regexp.MustCompile(`\$\$\{|\$\{([^}]*)\}`)

// Ref is one parsed reference.
type Ref struct {
	Raw     string // the text inside ${}
	Part    string // the component named, or "" for host, port and port.N on itself
	Field   string // url, admin_url, host, port, env
	Port    int    // N in port.N
	Env     string // the variable for env
	Default *string
}

// refContext says where a value is, which decides what it may reference.
type refContext struct {
	self      string // the component the value belongs to, if any
	selfIsDep bool
	path      string // JSON path, for problems
}

// refs returns the references in s, or an error naming a malformed one.
func parseRefs(s string) ([]Ref, error) {
	var out []Ref
	for _, m := range reRef.FindAllStringSubmatch(s, -1) {
		if m[0] == "$${" {
			continue
		}
		r, err := parseRef(m[1])
		if err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, nil
}

func parseRef(raw string) (Ref, error) {
	r := Ref{Raw: raw}
	bad := func(why string) (Ref, error) { return r, fmt.Errorf("${%s} %s", raw, why) }
	if strings.HasPrefix(raw, "env.") {
		name := strings.TrimPrefix(raw, "env.")
		if i := strings.Index(name, ":-"); i >= 0 {
			d := name[i+2:]
			r.Default, name = &d, name[:i]
		}
		if !regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`).MatchString(name) {
			return bad("names no variable")
		}
		r.Field, r.Env = "env", name
		return r, nil
	}
	parts := strings.Split(raw, ".")
	switch {
	case raw == "host":
		r.Field = "host"
		return r, nil
	case raw == "port":
		r.Field = "port"
		return r, nil
	case len(parts) == 2 && parts[0] == "port":
		n, err := strconv.Atoi(parts[1])
		if err != nil || n <= 0 || n > 65535 {
			return bad("needs a container port number after port.")
		}
		r.Field, r.Port = "port", n
		return r, nil
	case len(parts) == 2:
		r.Part, r.Field = parts[0], parts[1]
		return r, nil
	case len(parts) == 3 && parts[1] == "port":
		n, err := strconv.Atoi(parts[2])
		if err != nil || n <= 0 || n > 65535 {
			return bad("needs a container port number after port.")
		}
		r.Part, r.Field, r.Port = parts[0], "port", n
		return r, nil
	case raw == "":
		return bad("is empty")
	}
	return bad("isn't a reference Envstack knows")
}

// refFix is the fix every unknown reference gets.
const refFix = "use ${host}, ${port}, ${port.N}, ${NAME.url}, ${NAME.host}, ${NAME.port}, ${NAME.admin_url} or ${env.NAME}"

// checkRefs checks every reference in the stack file.
func (f *File) checkRefs(name string) []Problem {
	var ps []Problem
	check := func(ctx refContext, s string) {
		rs, err := parseRefs(s)
		if err != nil {
			ps = append(ps, Problem{File: name, Line: f.lines.at(ctx.path), Path: ctx.path, Message: err.Error(), Fix: refFix})
			return
		}
		for _, r := range rs {
			if msg, fix := f.checkRef(ctx, r); msg != "" {
				ps = append(ps, Problem{File: name, Line: f.lines.at(ctx.path), Path: ctx.path, Message: msg, Fix: fix})
			}
		}
	}
	for _, n := range sortedKeys(f.Dependencies) {
		d := f.Dependencies[n]
		ctx := refContext{self: n, selfIsDep: true}
		ctx.path = "$.dependencies." + n + ".url"
		check(ctx, d.URL)
		ctx.path = "$.dependencies." + n + ".admin_url"
		check(ctx, d.AdminURL)
	}
	for _, n := range sortedKeys(f.Services) {
		s := f.Services[n]
		base := "$.services." + n
		for _, k := range sortedKeys(s.Env) {
			check(refContext{self: n, path: base + ".env." + k}, fmt.Sprint(s.Env[k]))
		}
		for i, c := range s.Command {
			check(refContext{self: n, path: fmt.Sprintf("%s.command[%d]", base, i)}, c)
		}
		if s.Ready != nil {
			check(refContext{self: n, path: base + ".ready.http"}, s.Ready.HTTP)
			for i, c := range s.Ready.Command {
				check(refContext{self: n, path: fmt.Sprintf("%s.ready.command[%d]", base, i)}, c)
			}
		}
		if len(s.Config) > 0 {
			walkStrings(base+".config", jsonAny(s.Config), func(p, v string) { check(refContext{self: n, path: p}, v) })
		}
		// A service that uses another service it doesn't need may start first.
		used := map[string]bool{}
		for _, k := range sortedKeys(s.Env) {
			rs, _ := parseRefs(fmt.Sprint(s.Env[k]))
			for _, r := range rs {
				if r.Part != "" && f.Services[r.Part] != nil && r.Part != n {
					used[r.Part] = true
				}
			}
		}
		for _, u := range sortedKeys(used) {
			if !contains(s.Needs, u) {
				f.Warnings = append(f.Warnings, Problem{File: name, Line: f.lines.at(base + ".env"), Path: base + ".env",
					Message: fmt.Sprintf("%s uses %s but doesn't need it, so it may start before %s is ready", n, u, u),
					Fix:     fmt.Sprintf("add %s to %s's needs", u, n)})
			}
		}
	}
	for _, n := range sortedKeys(f.Surfaces) {
		check(refContext{path: "$.surfaces." + n + ".url"}, f.Surfaces[n].URL)
	}
	for _, n := range sortedKeys(f.Outputs) {
		check(refContext{path: "$.outputs." + n}, f.Outputs[n])
	}
	return ps
}

// checkRef returns a message and a fix when r can't be resolved where it is.
func (f *File) checkRef(ctx refContext, r Ref) (string, string) {
	ref := "${" + r.Raw + "}"
	if r.Field == "env" || (r.Part == "" && r.Field == "host") {
		return "", ""
	}
	if r.Part == "" { // ${port} or ${port.N} on the component itself
		switch {
		case ctx.self == "":
			return ref + " belongs to a component, and this value belongs to none", "name the component, like ${web." + strings.TrimPrefix(r.Raw, "") + "}"
		case r.Port == 0 && ctx.selfIsDep:
			return ref + " is a service's own port; a dependency has one per container port", "use ${port.N} with the container port, like ${port.5432}"
		case r.Port != 0 && !ctx.selfIsDep:
			return ref + " is a dependency's published port; a service has one port", "use ${port}"
		case r.Port != 0:
			return f.checkDepPort(ctx.self, r.Port, ref)
		}
		return "", ""
	}
	if s := f.Services[r.Part]; s != nil {
		switch r.Field {
		case "url", "host":
			return "", ""
		case "port":
			if r.Port != 0 {
				return ref + " gives a container port, but " + r.Part + " is a service with one port", "use ${" + r.Part + ".port}"
			}
			return "", ""
		}
		return fmt.Sprintf("%s: a service has url, host and port, not %s", ref, r.Field), "use ${" + r.Part + ".url}, ${" + r.Part + ".host} or ${" + r.Part + ".port}"
	}
	if d := f.Dependencies[r.Part]; d != nil {
		if r.Part == ctx.self {
			return ref + " refers to " + r.Part + " from inside it", "use ${host} and ${port.N} inside a dependency's own url"
		}
		if ctx.selfIsDep {
			return ref + ": a dependency's url can't use another part", "use ${host} and ${port.N}; put the other part's address in the service that needs both"
		}
		switch r.Field {
		case "url":
			if d.URL == "" && !f.MockOnly(r.Part) {
				return ref + ": " + r.Part + " has no url", "give " + r.Part + " a url in the stack file"
			}
			return "", ""
		case "admin_url":
			if d.AdminURL == "" {
				return ref + ": " + r.Part + " has no admin_url", "give " + r.Part + " an admin_url in the stack file"
			}
			return "", ""
		case "host":
			return "", ""
		case "port":
			if r.Port == 0 {
				return ref + ": a dependency has a port per container port", "use ${" + r.Part + ".port.N}, like ${" + r.Part + ".port.5432}"
			}
			return f.checkDepPort(r.Part, r.Port, ref)
		}
		return fmt.Sprintf("%s: a dependency has url, admin_url, host and port.N, not %s", ref, r.Field), refFix
	}
	return ref + " names " + r.Part + ", which is neither a dependency nor a service", fixName(r.Part, f.partNames())
}

// MockOnly reports whether a dependency is an outside API that Envstack
// always mocks: it has mock: and nothing else to run.
func (f *File) MockOnly(dep string) bool {
	d := f.Dependencies[dep]
	return d != nil && d.Mock != nil && d.Image == "" && d.Preset == "" && f.ComposeServices[dep] == nil
}

// FixedDepPort returns the host port a generated-mode dependency fixes for
// a container port in its ports list, or 0.
func (f *File) FixedDepPort(dep string, container int) int {
	for _, p := range f.depPortSpecs(dep) {
		if t, pub, err := composePort(p); err == nil && t == container {
			return pub
		}
	}
	return 0
}

// presetPorts are the container ports each preset publishes.
var presetPorts = map[string][]int{
	"postgres":  {5432},
	"pulsar":    {6650, 8080},
	"aerospike": {3000},
	"redis":     {6379},
	"wiremock":  {8080},
}

// DepPorts lists the container ports a dependency publishes.
func (f *File) DepPorts(dep string) []int {
	if cs := f.ComposeServices[dep]; cs != nil {
		return cs.ContainerPorts()
	}
	d := f.Dependencies[dep]
	if d == nil {
		return nil
	}
	if f.MockOnly(dep) {
		return []int{8080} // the WireMock Envstack adds
	}
	ports := append([]int{}, presetPorts[d.Preset]...)
	for _, p := range f.depPortSpecs(dep) {
		if t, _, err := composePort(p); err == nil && !containsInt(ports, t) {
			ports = append(ports, t)
		}
	}
	sort.Ints(ports)
	return ports
}

func (f *File) checkDepPort(dep string, port int, ref string) (string, string) {
	ports := f.DepPorts(dep)
	if containsInt(ports, port) {
		return "", ""
	}
	where := "the stack file"
	if cs := f.ComposeServices[dep]; cs != nil {
		where = cs.File
	}
	if len(ports) == 0 {
		return fmt.Sprintf("%s: %s publishes no ports in %s", ref, dep, where), "publish container port " + strconv.Itoa(port) + " for " + dep + " in " + where
	}
	ss := make([]string, len(ports))
	for i, p := range ports {
		ss[i] = strconv.Itoa(p)
	}
	return fmt.Sprintf("%s: %s doesn't publish container port %d in %s (it publishes %s)", ref, dep, port, where, strings.Join(ss, ", ")),
		"use one of the published ports, or publish " + strconv.Itoa(port) + " in " + where
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

func containsInt(xs []int, x int) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// EnvNeeded lists the ${env.NAME} references in the stack file that have
// no default, so the stack can't start without them. Each name once,
// sorted.
func (f *File) EnvNeeded() ([]string, error) {
	b, err := os.ReadFile(f.Path)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		if t := strings.TrimSpace(line); strings.HasPrefix(t, "#") {
			continue // a comment, not a value
		}
		if i := reInlineComment.FindStringIndex(line); i != nil {
			line = line[:i[0]] // drop a comment after the value
		}
		refs, err := parseRefs(line)
		if err != nil {
			continue // Load reports malformed references
		}
		for _, r := range refs {
			if r.Env != "" && r.Default == nil {
				seen[r.Env] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out, nil
}
