package stackfile

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// nativeRef matches the references a native block may use.
var nativeRef = regexp.MustCompile(`\$\{([^}]*)\}`)

// NativeVars are the values a native block's references resolve to.
type NativeVars struct {
	Host  string      // ${host}
	Ports map[int]int // ${port.N}: container port to host port
	Data  string      // ${data}: the dependency's data folder
	Dir   string      // ${dir}: the stack file's folder
	// Deps are every dependency's ports, for ${NAME.port.N}, such as a
	// setup job that creates topics on a broker.
	Deps map[string]map[int]int
}

// ExpandNative resolves ${host}, ${port}, ${port.N}, ${data}, ${dir},
// ${NAME.host}, ${NAME.port}, ${NAME.port.N} and ${env.NAME} (with
// :-default) in s. ${port} is the smallest container port's host port.
func ExpandNative(s string, v NativeVars) (string, error) {
	var bad error
	out := nativeRef.ReplaceAllStringFunc(s, func(m string) string {
		val, err := nativeValue(m[2:len(m)-1], v)
		if err != nil && bad == nil {
			bad = err
		}
		return val
	})
	return out, bad
}

func nativeValue(ref string, v NativeVars) (string, error) {
	if dep, rest, ok := strings.Cut(ref, "."); ok && dep != "port" && dep != "env" {
		ports, known := v.Deps[dep]
		if !known {
			return "", fmt.Errorf("${%s}: no dependency named %s", ref, dep)
		}
		if rest == "host" {
			return v.Host, nil
		}
		if rest != "port" && !strings.HasPrefix(rest, "port.") {
			return "", fmt.Errorf("${%s}: a dependency has host, port and port.N here", ref)
		}
		val, err := nativeValue(rest, NativeVars{Ports: ports})
		if err != nil {
			return "", fmt.Errorf("${%s}: %s", ref, strings.TrimPrefix(err.Error(), "${"+rest+"}: "))
		}
		return val, nil
	}
	switch {
	case ref == "host":
		return v.Host, nil
	case ref == "data":
		return v.Data, nil
	case ref == "dir":
		return v.Dir, nil
	case ref == "port":
		ps := make([]int, 0, len(v.Ports))
		for c := range v.Ports {
			ps = append(ps, c)
		}
		if len(ps) == 0 {
			return "", fmt.Errorf("${port}: the dependency publishes no ports")
		}
		sort.Ints(ps)
		return strconv.Itoa(v.Ports[ps[0]]), nil
	case strings.HasPrefix(ref, "port."):
		n, err := strconv.Atoi(ref[5:])
		if err != nil {
			return "", fmt.Errorf("${%s}: %q isn't a port number", ref, ref[5:])
		}
		h, ok := v.Ports[n]
		if !ok {
			return "", fmt.Errorf("${%s}: the dependency doesn't publish container port %d", ref, n)
		}
		return strconv.Itoa(h), nil
	case strings.HasPrefix(ref, "env."):
		name, def, hasDef := strings.Cut(ref[4:], ":-")
		if val, ok := os.LookupEnv(name); ok {
			return val, nil
		}
		if hasDef {
			return def, nil
		}
		return "", &MissingEnvError{Name: name}
	}
	return "", fmt.Errorf("${%s} isn't a reference a native block knows", ref)
}

// nativeRefFix is the fix every bad native reference gets.
const nativeRefFix = "in native: use ${host}, ${port}, ${port.N}, ${data}, ${dir}, ${NAME.port.N} or ${env.NAME}"

// strings lists every string of a native block that may hold
// references, with its JSON path.
func (n *Native) strings(base string) (paths, vals []string) {
	add := func(p, v string) { paths, vals = append(paths, p), append(vals, v) }
	for i, a := range n.Run {
		add(fmt.Sprintf("%s.run[%d]", base, i), a)
	}
	for _, k := range sortedKeys(n.Env) {
		add(base+".env."+k, fmt.Sprint(n.Env[k]))
	}
	for i, c := range n.Setup {
		for j, a := range c {
			add(fmt.Sprintf("%s.setup[%d][%d]", base, i, j), a)
		}
	}
	if n.Ready != nil {
		add(base+".ready.http", n.Ready.HTTP)
		for i, a := range n.Ready.Command {
			add(fmt.Sprintf("%s.ready.command[%d]", base, i), a)
		}
	}
	return paths, vals
}

// checkNative checks each native block's references against the ports
// its dependency publishes. Env references are checked when it starts.
func (f *File) checkNative(name string) []Problem {
	var ps []Problem
	all := map[string]map[int]int{}
	for dn := range f.Dependencies {
		all[dn] = map[int]int{}
		for _, c := range f.DepPorts(dn) {
			all[dn][c] = c
		}
	}
	for _, dn := range sortedKeys(f.Dependencies) {
		d := f.Dependencies[dn]
		if d.Native == nil {
			continue
		}
		base := "$.dependencies." + dn + ".native"
		if d.Native.Recipe != "" && len(d.Native.Run) > 0 {
			ps = append(ps, Problem{File: name, Line: f.lines.at(base + ".run"), Path: base + ".run",
				Message: "has both recipe and run", Fix: "keep recipe: " + d.Native.Recipe + " and drop run:, or drop recipe: to run your own command"})
		}
		paths, vals := d.Native.strings(base)
		for i, s := range vals {
			_, err := ExpandNative(s, NativeVars{Ports: all[dn], Deps: all})
			if _, missing := err.(*MissingEnvError); err == nil || missing {
				continue
			}
			ps = append(ps, Problem{File: name, Line: f.lines.at(paths[i]), Path: paths[i], Message: err.Error(), Fix: nativeRefFix})
		}
	}
	return ps
}

// NativeMissing lists the given dependencies that the native driver can't
// run, because they have no native: block.
func (f *File) NativeMissing(deps []string) []string {
	var out []string
	for _, n := range deps {
		if d := f.Dependencies[n]; d == nil || d.Native == nil {
			out = append(out, n)
		}
	}
	return out
}
