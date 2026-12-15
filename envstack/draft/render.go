package draft

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var (
	// rePlain is what may stay unquoted: it starts with a letter, digit,
	// dot, slash or $, and holds nothing YAML reads specially.
	rePlain = regexp.MustCompile(`^[A-Za-z0-9_./$][A-Za-z0-9_./${}:@?=&+%-]*$`)
	reTyped = regexp.MustCompile(`^(true|false|yes|no|on|off|y|n|null|~|[0-9][0-9a-fA-FxXoObB._:+-]*|[.+-][0-9].*|\.(inf|nan))$`)
)

// q quotes a YAML scalar when it needs it.
func q(s string) string {
	if !rePlain.MatchString(s) || strings.HasSuffix(s, ":") || strings.Contains(s, ": ") ||
		strings.HasPrefix(s, "${") && strings.HasSuffix(s, "}") && strings.Count(s, "${") > 1 ||
		reTyped.MatchString(strings.ToLower(s)) {
		b, _ := json.Marshal(s)
		return string(b)
	}
	return s
}

// renderStack writes the stack file by hand, so its order and comments
// read like one a person wrote.
func (d *drafter) renderStack() []byte {
	var b strings.Builder
	w := func(f string, a ...any) { fmt.Fprintf(&b, f, a...) }
	w("# Drafted by envstack init from what the repo already had.\n")
	w("# Check its guesses, then run: envstack lint, then envstack up.\n")
	w("version: 1\nname: %s\n", d.res.Name)
	if len(d.deps) > 0 && !d.res.Generated {
		w("compose: %s\n", d.res.ComposeFile)
	}
	if len(d.deps) > 0 {
		w("\ndependencies:\n")
		for _, n := range sortedKeys(d.deps) {
			dp := d.deps[n]
			w("  %s:\n", n)
			wrote := false
			if k := dp.gen; k != nil {
				if k.preset {
					w("    preset: %s\n", k.name)
				} else {
					w("    image: %s\n", q(k.image))
					ps := make([]string, len(k.ports))
					for i, p := range k.ports {
						ps[i] = strconv.Itoa(p)
					}
					w("    ports: [%s]\n", strings.Join(ps, ", "))
				}
				if len(k.env) > 0 {
					w("    env:\n")
					for _, e := range k.env {
						w("      %s: %s\n", q(e[0]), q(e[1]))
					}
				}
				if len(k.health) > 0 {
					hc, _ := json.Marshal(k.health)
					w("    healthcheck: { command: %s }\n", hc)
				}
				wrote = true
			}
			if dp.oneShot {
				w("    wait: completed\n")
				wrote = true
			}
			if u := dp.url(); u != "" {
				w("    url: %s\n", q(u))
				wrote = true
			}
			if a := dp.adminPort(); a > 0 {
				w("    admin_url: %s\n", q(fmt.Sprintf("http://${host}:${port.%d}", a)))
			}
			if !wrote {
				w("    {}\n")
			}
		}
	}
	if len(d.svcs) > 0 {
		w("\nservices:\n")
		for _, n := range sortedKeys(d.svcs) {
			s := d.svcs[n]
			w("  %s:\n    go: %s\n", n, s.goPkg)
			if len(s.needs) > 0 {
				w("    needs: [%s]\n", strings.Join(sortedKeys(s.needs), ", "))
			}
			if len(s.env) > 0 {
				w("    env:\n")
				for _, e := range s.env {
					w("      %s: %s\n", q(e.k), q(e.v))
				}
			}
			if s.ready != "" {
				w("    ready: { http: %s, timeout: 60s }\n", s.ready)
			}
			if c := s.config; c != nil {
				w("    config:\n      file: %s\n", q(c.file))
				if c.pass != "" {
					w("      pass: { env: %s }\n", c.pass)
				} else {
					w("      pass: { workdir: true }\n")
				}
				w("      set:\n")
				for _, e := range c.set {
					w("        %s: %s\n", q(e.k), q(e.v))
				}
			}
		}
	}
	// Surfaces: what nothing else needs is what a person uses.
	used := map[string]bool{}
	for _, s := range d.svcs {
		for n := range s.needs {
			used[n] = true
		}
	}
	var top []string
	for _, n := range sortedKeys(d.svcs) {
		if !used[n] && d.svcs[n].ready != "" {
			top = append(top, n)
		}
	}
	if len(top) > 0 {
		w("\n# A first guess at what a person uses: the services nothing else\n# needs. Replace the health checks with ones that prove real work.\nsurfaces:\n")
		for _, n := range top {
			s := d.svcs[n]
			w("  %s:\n    url: ${%s.url}\n    checks:\n      - http: GET %s\n", n, n, s.ready)
			d.guess("$.surfaces."+n, "GET "+s.ready, "nothing else needs "+n+", so it is likely what a person uses", "", 0)
		}
	} else if len(d.svcs) > 0 {
		d.gap("no surface: the draft couldn't tell what a person uses", "", 0,
			"add surfaces: with a url and a check that proves real work, like a request that writes and reads back")
	}
	var outs []string
	for _, n := range sortedKeys(d.svcs) {
		outs = append(outs, fmt.Sprintf("  %s_url: ${%s.url}\n", strings.ReplaceAll(n, "-", "_"), n))
	}
	for _, n := range sortedKeys(d.deps) {
		if d.deps[n].url() != "" {
			outs = append(outs, fmt.Sprintf("  %s_url: %s\n", strings.ReplaceAll(n, "-", "_"), q("${"+n+".url}")))
		}
	}
	if len(outs) > 0 {
		w("\noutputs:\n%s", strings.Join(outs, ""))
	}
	return []byte(b.String())
}
