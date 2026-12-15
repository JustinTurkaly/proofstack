package draft

import (
	"bufio"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// envLine is one KEY=value line of a .env file.
type envLine struct {
	key, value, file string
	line             int
}

// cmdPkg is a Go main package under cmd/.
type cmdPkg struct {
	name, dir string // dir is relative, like cmd/console
	listens   bool
	reads     []envRead
	files     []string // absolute paths of its non-test .go files
}

var dotEnvNames = []string{".env", ".env.example", ".env.sample", ".env.local", ".env.development"}

func (d *drafter) readDotEnvs() []envLine {
	var out []envLine
	for _, n := range dotEnvNames {
		f, err := os.Open(filepath.Join(d.dir, n))
		if err != nil {
			continue
		}
		sc := bufio.NewScanner(f)
		for i := 1; sc.Scan(); i++ {
			l := strings.TrimSpace(sc.Text())
			if l == "" || strings.HasPrefix(l, "#") {
				continue
			}
			l = strings.TrimPrefix(l, "export ")
			k, v, ok := strings.Cut(l, "=")
			if !ok {
				continue
			}
			v = strings.TrimSpace(v)
			if uq, err := strconv.Unquote(v); err == nil {
				v = uq
			} else {
				v = strings.Trim(v, `'`)
			}
			out = append(out, envLine{key: strings.TrimSpace(k), value: v, file: n, line: i})
		}
		f.Close()
	}
	return out
}

func (d *drafter) dotEnv(key string) (envLine, bool) {
	for _, e := range d.dotenv {
		if e.key == key {
			return e, true
		}
	}
	return envLine{}, false
}

var (
	reListen = regexp.MustCompile(`ListenAndServe|net\.Listen\(|\.Serve\(|http\.Server\{`)
	// os.Getenv("X") and helpers like env("X", ...), mustEnv("X").
	reRead = regexp.MustCompile(`(?:os\.(?:Getenv|LookupEnv)|\b[A-Za-z]*[Ee]nv[A-Za-z]*)\("([A-Z][A-Z0-9_]*)"`)
)

// findCmds lists the main packages under cmd/, with what each reads and
// whether it listens.
func (d *drafter) findCmds() map[string]*cmdPkg {
	out := map[string]*cmdPkg{}
	ents, err := os.ReadDir(filepath.Join(d.dir, "cmd"))
	if err != nil {
		return out
	}
	for _, e := range ents {
		if !e.IsDir() || stackName(e.Name()) != e.Name() {
			continue
		}
		p := &cmdPkg{name: e.Name(), dir: "cmd/" + e.Name()}
		isMain := false
		files, _ := filepath.Glob(filepath.Join(d.dir, p.dir, "*.go"))
		for _, f := range files {
			if strings.HasSuffix(f, "_test.go") {
				continue
			}
			b, err := os.ReadFile(f)
			if err != nil {
				continue
			}
			s := string(b)
			if regexp.MustCompile(`(?m)^package main\b`).MatchString(s) {
				isMain = true
			}
			p.files = append(p.files, f)
			p.listens = p.listens || reListen.MatchString(s)
			for _, m := range reRead.FindAllStringSubmatchIndex(s, -1) {
				p.reads = append(p.reads, envRead{name: s[m[2]:m[3]], file: d.rel(f), line: 1 + strings.Count(s[:m[0]], "\n")})
			}
		}
		if isMain {
			out[p.name] = p
		}
	}
	return out
}

// addCmdServices adds the cmd/ programs no compose service builds: the
// ones that listen become services, the rest are left out as tools.
func (d *drafter) addCmdServices() {
	for _, n := range sortedKeys(d.cmds) {
		p := d.cmds[n]
		var s *svc
		for _, x := range d.svcs {
			if x.goPkg == "./"+p.dir {
				s = x
			}
		}
		if s == nil && !p.listens {
			d.gap(p.dir+" doesn't seem to listen on a port, so it was left out as a tool", p.dir, 0,
				"if it is a long-running service, add it under services: with go: ./"+p.dir)
			continue
		}
		if s == nil {
			if _, clash := d.deps[n]; clash {
				d.gap(p.dir+" has the same name as the compose service "+n+", so it was left out", p.dir, 0,
					"add it under services: with another name and go: ./"+p.dir)
				continue
			}
			s = d.service(n, "./"+p.dir, p.dir, 0)
			d.found("service", n, p.dir, 0, "a Go main package that listens; it will run on the host")
		}
		s.reads = p.reads
	}
}

var (
	reComposeVar = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-?])([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)
	// host:port, not the user:password of a url (followed by @).
	reHostPort  = regexp.MustCompile(`(^|[/@\s,=])([a-z][a-z0-9_.-]*):(\d+)([^@\d]|$)`)
	reListenVal = regexp.MustCompile(`^(?:0\.0\.0\.0|127\.0\.0\.1|localhost|\[::\])?:(\d+)$`)
	reRef       = regexp.MustCompile(`\$\{([a-z][a-z0-9_-]*)\.`)
	reSecretKey = regexp.MustCompile(`(?i)(password|passwd|secret|token|api_?key|private_?key|credential)`)
)

// settleEnv gives each service its environment, written with Envstack's
// references so it follows the ports of each run.
func (d *drafter) settleEnv() {
	for _, name := range sortedKeys(d.svcs) {
		s := d.svcs[name]
		have := map[string]bool{}
		for i, e := range s.env {
			s.env[i].v = d.fromCompose(s, e.k, e.v)
			have[e.k] = true
		}
		seen := map[string]bool{}
		for _, r := range s.reads {
			if have[r.name] || seen[r.name] {
				continue
			}
			seen[r.name] = true
			if v, why := d.fromRead(s, r.name); v != "" {
				s.env = append(s.env, kv{r.name, v})
				d.guess("$.services."+name+".env."+r.name, v, why, r.file, r.line)
			} else if strings.Contains(strings.ToUpper(r.name), "TEST") {
				continue
			} else if e, ok := d.dotEnv(r.name); ok {
				v := "${env." + r.name + ":-" + e.value + "}"
				if reSecretKey.MatchString(r.name) {
					v = "${env." + r.name + "}"
				}
				s.env = append(s.env, kv{r.name, v})
				d.guess("$.services."+name+".env."+r.name, v, fmt.Sprintf("%s:%d sets it; the shell can still override it", e.file, e.line), r.file, r.line)
			} else if !s.fromCompose {
				d.gap(fmt.Sprintf("%s reads %s, and nothing in the repo sets it", s.goPkg, r.name), r.file, r.line,
					"add it under services."+name+".env if the service needs it")
			}
		}
		for _, e := range s.env {
			for _, m := range reRef.FindAllStringSubmatch(e.v, -1) {
				if m[1] != name && m[1] != "env" && (d.deps[m[1]] != nil || d.svcs[m[1]] != nil) {
					s.needs[m[1]] = true
				}
			}
		}
		for n := range s.needs {
			if d.deps[n] == nil && d.svcs[n] == nil {
				delete(s.needs, n)
			}
		}
	}
}

// composeVars turns Compose's ${VAR:-x}, ${VAR} and $VAR into
// Envstack's ${env.VAR:-x} and ${env.VAR}.
func composeVars(v string) string {
	return reComposeVar.ReplaceAllStringFunc(v, func(m string) string {
		p := reComposeVar.FindStringSubmatch(m)
		n := p[1] + p[4]
		if p[2] == ":-" || p[2] == "-" {
			return "${env." + n + ":-" + p[3] + "}"
		}
		return "${env." + n + "}"
	})
}

// fromCompose rewrites a compose environment value: container hostnames
// become references, and ${VAR:-x} becomes ${env.VAR:-x}.
func (d *drafter) fromCompose(s *svc, key, v string) string {
	if isListenKey(key) {
		_, numErr := strconv.Atoi(v)
		isPort := strings.HasSuffix(strings.ToUpper(key), "PORT") && numErr == nil
		if reListenVal.MatchString(v) || isPort {
			if s.listenKey != "" {
				d.gap(fmt.Sprintf("%s listens on a second address, %s, and a service gets one port", s.name, key), s.file, s.line,
					"keep "+key+" fixed if nothing outside reads it, or split the service")
				return composeVars(v)
			}
			s.listenKey = key
			if isPort {
				return "${port}"
			}
			return "${host}:${port}"
		}
	}
	v = composeVars(v)
	// Whole urls first: a dependency's own url, or another service's.
	for _, dn := range sortedKeys(d.deps) {
		dp := d.deps[dn]
		for _, u := range dp.containerURLs() {
			if strings.HasPrefix(v, u) {
				return "${" + dn + ".url}" + v[len(u):]
			}
		}
		if dp.adminPort() > 0 {
			a := fmt.Sprintf("http://%s:%d", dn, dp.adminPort())
			if strings.HasPrefix(v, a) {
				return "${" + dn + ".admin_url}" + v[len(a):]
			}
		}
	}
	for _, sn := range sortedKeys(d.svcs) {
		for _, scheme := range []string{"http://", "https://"} {
			if strings.HasPrefix(v, scheme+sn+":") || v == scheme+sn {
				rest := strings.TrimPrefix(v, scheme+sn)
				rest = regexp.MustCompile(`^:\d+`).ReplaceAllString(rest, "")
				return "${" + sn + ".url}" + rest
			}
		}
	}
	return reHostPort.ReplaceAllStringFunc(v, func(m string) string {
		p := reHostPort.FindStringSubmatch(m)
		if dp := d.deps[p[2]]; dp != nil {
			if c, _ := strconv.Atoi(p[3]); dp.published(c) {
				return p[1] + "${host}:${" + p[2] + ".port." + p[3] + "}" + p[4]
			}
		}
		if d.svcs[p[2]] != nil {
			return p[1] + "${" + p[2] + ".host}:${" + p[2] + ".port}" + p[4]
		}
		return m
	})
}

func isListenKey(k string) bool {
	u := strings.ToUpper(k)
	return u == "ADDR" || u == "PORT" || strings.HasSuffix(u, "_ADDR") && !strings.Contains(u, "URL") ||
		strings.HasSuffix(u, "LISTEN") || u == "HTTP_PORT" || u == "LISTEN_ADDRESS"
}

// fromRead picks a value for a variable the code reads, from its name.
func (d *drafter) fromRead(s *svc, name string) (string, string) {
	u := strings.ToUpper(name)
	if isListenKey(name) {
		if s.listenKey != "" {
			return "", ""
		}
		s.listenKey = name
		if u == "PORT" || u == "HTTP_PORT" {
			return "${port}", "the code reads " + name + "; Envstack picks a free port each run"
		}
		return "${host}:${port}", "the code reads " + name + " as its listen address; Envstack picks a free port each run"
	}
	k := nameKind(name)
	if k == "pulsar-admin" {
		if dp := d.depOfKind("pulsar"); dp != nil {
			return "${" + dp.name + ".admin_url}", "its name points to the Pulsar admin API"
		}
	} else if k != "" {
		if dp := d.depOfKind(k); dp != nil && dp.url() != "" {
			return "${" + dp.name + ".url}", "its name points to " + k
		}
	}
	if base, ok := strings.CutSuffix(u, "_URL"); ok {
		n := strings.ReplaceAll(strings.ToLower(base), "_", "-")
		for _, cand := range []string{n, strings.ReplaceAll(n, "-", "")} {
			if cand != s.name && d.svcs[cand] != nil {
				return "${" + cand + ".url}", "its name matches the service " + cand
			}
			if d.deps[cand] != nil && d.deps[cand].url() != "" {
				return "${" + cand + ".url}", "its name matches the dependency " + cand
			}
		}
	}
	return "", ""
}

func (d *drafter) depOfKind(k string) *dep {
	for _, n := range sortedKeys(d.deps) {
		if d.deps[n].kind == k {
			return d.deps[n]
		}
	}
	return nil
}

// url is the dependency's url in the stack file, or "".
func (dp *dep) url() string {
	k := kindByName(dp.kind)
	if dp.oneShot {
		return ""
	}
	if k == nil {
		if len(dp.order) == 0 {
			return ""
		}
		return fmt.Sprintf("http://${host}:${port.%d}", dp.sortedPorts()[0])
	}
	if !dp.published(k.port) {
		return ""
	}
	return fmt.Sprintf("%s://%s${host}:${port.%d}", k.scheme, dp.userinfo(true), k.port)
}

// published says the dependency publishes a container port to the host.
func (dp *dep) published(c int) bool {
	_, ok := dp.ports[c]
	return ok
}

// containerURLs are the url as other containers would write it, with the
// password escaped and as written.
func (dp *dep) containerURLs() []string {
	k := kindByName(dp.kind)
	if k == nil || dp.oneShot {
		return nil
	}
	var out []string
	for _, esc := range []bool{true, false} {
		out = append(out, fmt.Sprintf("%s://%s%s:%d", k.scheme, dp.userinfo(esc), dp.name, k.port))
	}
	return out
}

func (dp *dep) adminPort() int {
	if k := kindByName(dp.kind); k != nil && k.admin > 0 && dp.published(k.admin) {
		return k.admin
	}
	return 0
}

// userinfo is the user and password part of the dependency's url. With
// esc, a literal password is escaped for a url and a Compose variable
// becomes an Envstack reference.
func (dp *dep) userinfo(esc bool) string {
	var user, pass string
	switch dp.kind {
	case "postgres":
		user, pass = firstNonEmpty(dp.env["POSTGRES_USER"], "postgres"), dp.env["POSTGRES_PASSWORD"]
	case "mysql":
		if p := dp.env["MYSQL_ROOT_PASSWORD"]; p != "" {
			user, pass = "root", p
		}
	case "rabbitmq":
		user = firstNonEmpty(dp.env["RABBITMQ_DEFAULT_USER"], "guest")
		pass = dp.env["RABBITMQ_DEFAULT_PASS"]
		if pass == "" {
			pass = "guest"
		}
	}
	if user == "" {
		return ""
	}
	if !esc {
		if pass == "" {
			return user + "@"
		}
		return user + ":" + pass + "@"
	}
	if strings.Contains(pass, "$") {
		return url.User(user).String() + ":" + composeVars(pass) + "@"
	}
	if pass == "" {
		return url.User(user).String() + "@"
	}
	return url.UserPassword(user, pass).String() + "@"
}

func firstNonEmpty(s ...string) string {
	for _, x := range s {
		if x != "" && !strings.Contains(x, "${") {
			return x
		}
	}
	return ""
}

var reHealthPath = regexp.MustCompile(`"(?:(?:GET|HEAD) )?(/healthz|/health|/readyz|/ready|/livez|/ping)"`)

// findReady looks for a health endpoint in each service's code, then in
// the rest of the repo.
func (d *drafter) findReady() {
	var repoPath, repoFile string
	var repoLine int
	searched := false
	for _, name := range sortedKeys(d.svcs) {
		s := d.svcs[name]
		var files []string
		if p := d.cmds[strings.TrimPrefix(s.goPkg, "./cmd/")]; p != nil {
			files = p.files
		}
		for _, f := range files {
			b, _ := os.ReadFile(f)
			if m := reHealthPath.FindSubmatchIndex(b); m != nil {
				s.ready = string(b[m[2]:m[3]])
				d.found("healthcheck", name, d.rel(f), 1+strings.Count(string(b[:m[0]]), "\n"), "serves "+s.ready)
				break
			}
		}
		if s.ready != "" {
			continue
		}
		if !searched {
			searched = true
			repoPath, repoFile, repoLine = d.searchRepo(reHealthPath)
		}
		if repoPath != "" {
			s.ready = repoPath
			d.guess("$.services."+name+".ready.http", repoPath, "the repo's shared code serves "+repoPath+"; check that "+name+" uses it", repoFile, repoLine)
		} else {
			d.gap(name+" has no health endpoint the draft could find, so Envstack only waits for its port", s.goPkg, 0,
				"add ready: { http: /your-health-path } to services."+name+", or serve /healthz")
		}
	}
}

// searchRepo finds the first match in the repo's non-test Go files.
func (d *drafter) searchRepo(re *regexp.Regexp) (string, string, int) {
	var path, file string
	var line int
	_ = filepath.WalkDir(d.dir, func(p string, e os.DirEntry, err error) error {
		if err != nil || path != "" {
			return filepath.SkipDir
		}
		if e.IsDir() {
			if n := e.Name(); p != d.dir && (strings.HasPrefix(n, ".") || n == "node_modules" || n == "vendor" || n == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		b, _ := os.ReadFile(p)
		if m := re.FindSubmatchIndex(b); m != nil {
			path, file, line = string(b[m[2]:m[3]]), d.rel(p), 1+strings.Count(string(b[:m[0]]), "\n")
		}
		return nil
	})
	return path, file, line
}

// findConfigs looks for a committed config file per service and points
// the addresses in it at this run's ports.
func (d *drafter) findConfigs() {
	for _, name := range sortedKeys(d.svcs) {
		s := d.svcs[name]
		var file string
		for _, dir := range []string{"config", "configs"} {
			for _, base := range []string{name, "local", "config", "dev"} {
				for _, ext := range []string{".yaml", ".yml"} {
					f := dir + "/" + base + ext
					if _, err := os.Stat(filepath.Join(d.dir, f)); err == nil && file == "" {
						file = f
					}
				}
			}
		}
		if file == "" {
			continue
		}
		b, err := os.ReadFile(filepath.Join(d.dir, file))
		if err != nil {
			continue
		}
		var root yaml.Node
		if yaml.Unmarshal(b, &root) != nil || len(root.Content) == 0 {
			continue
		}
		c := &config{file: file}
		var walk func(n *yaml.Node, path string)
		walk = func(n *yaml.Node, path string) {
			switch n.Kind {
			case yaml.MappingNode:
				for i := 0; i+1 < len(n.Content); i += 2 {
					p := n.Content[i].Value
					if path != "" {
						p = path + "." + p
					}
					walk(n.Content[i+1], p)
				}
			case yaml.ScalarNode:
				if v, ok := d.configValue(n.Value); ok {
					c.set = append(c.set, kv{path, v})
				} else if regexp.MustCompile(`(^|//|@)(localhost|127\.0\.0\.1):\d+`).MatchString(n.Value) {
					d.gap(fmt.Sprintf("%s sets %s to %s, and no dependency matches that address", file, path, n.Value), file, n.Line,
						"add it under services."+name+".config.set with the right ${...} reference")
				}
			}
		}
		walk(root.Content[0], "")
		if len(c.set) == 0 {
			continue
		}
		c.pass = ""
		for _, r := range s.reads {
			if strings.Contains(strings.ToUpper(r.name), "CONFIG") {
				c.pass = r.name
			}
		}
		s.config = c
		d.found("config", name, file, 0, fmt.Sprintf("%d addresses in it will point at this run's ports", len(c.set)))
		if c.pass == "" {
			d.guess("$.services."+name+".config.pass", "workdir: true", "the code reads no *CONFIG* variable, so the draft assumes it finds "+file+" from its working folder", file, 0)
		}
	}
}

// configValue maps a localhost address in a config file to a dependency.
func (d *drafter) configValue(v string) (string, bool) {
	m := regexp.MustCompile(`^([a-z+]+://)?([^@/]*@)?(localhost|127\.0\.0\.1):(\d+)(.*)$`).FindStringSubmatch(v)
	if m == nil {
		return "", false
	}
	port, _ := strconv.Atoi(m[4])
	for _, n := range sortedKeys(d.deps) {
		dp := d.deps[n]
		for c, pub := range dp.ports {
			if pub == port || pub == 0 && c == port {
				return m[1] + m[2] + "${host}:${" + n + ".port." + strconv.Itoa(c) + "}" + m[5], true
			}
		}
	}
	return "", false
}
