package draft

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"go.yaml.in/yaml/v3"
)

// kind is what Envstack knows about one sort of dependency.
type kind struct {
	name   string
	match  *regexp.Regexp // the image name, without registry or tag
	port   int            // the port its url uses
	scheme string
	admin  int // a second port for admin_url, 0 for none
	// image and the rest are for a compose file drafted from nothing.
	image   string
	ports   []int
	env     [][2]string
	command string
	health  string
}

var kinds = []kind{
	{name: "postgres", match: regexp.MustCompile(`(^|/)(postgres|postgis)$`), port: 5432, scheme: "postgres",
		image: "postgres:17-alpine", ports: []int{5432},
		env:    [][2]string{{"POSTGRES_USER", "app"}, {"POSTGRES_PASSWORD", "app"}, {"POSTGRES_DB", "app"}},
		health: `[CMD, pg_isready, -h, 127.0.0.1, -U, app, -d, app]`},
	{name: "redis", match: regexp.MustCompile(`(^|/)(redis|valkey)$`), port: 6379, scheme: "redis",
		image: "redis:7-alpine", ports: []int{6379}, health: `[CMD, redis-cli, ping]`},
	{name: "pulsar", match: regexp.MustCompile(`(^|/)pulsar(-all)?$`), port: 6650, scheme: "pulsar", admin: 8080,
		image: "apachepulsar/pulsar:4.0.4", ports: []int{6650, 8080}, command: "[bin/pulsar, standalone, -nfw, -nss]",
		health: `[CMD, bin/pulsar-admin, brokers, healthcheck]`},
	{name: "aerospike", match: regexp.MustCompile(`(^|/)aerospike(-server)?$`), port: 3000, scheme: "aerospike",
		image: "aerospike/aerospike-server:7.2", ports: []int{3000}, health: `[CMD-SHELL, "asinfo -v status | grep -q ok"]`},
	{name: "mysql", match: regexp.MustCompile(`(^|/)(mysql|mariadb)$`), port: 3306, scheme: "mysql",
		image: "mysql:8.4", ports: []int{3306}, env: [][2]string{{"MYSQL_ROOT_PASSWORD", "app"}, {"MYSQL_DATABASE", "app"}},
		health: `[CMD, mysqladmin, ping, -h, 127.0.0.1, -papp]`},
	{name: "mongo", match: regexp.MustCompile(`(^|/)mongo(db)?$`), port: 27017, scheme: "mongodb",
		image: "mongo:8", ports: []int{27017}, health: `[CMD, mongosh, --quiet, --eval, "db.runCommand({ ping: 1 }).ok"]`},
	{name: "rabbitmq", match: regexp.MustCompile(`(^|/)rabbitmq$`), port: 5672, scheme: "amqp",
		image: "rabbitmq:4-management", ports: []int{5672, 15672}, health: `[CMD, rabbitmq-diagnostics, -q, ping]`},
	{name: "wiremock", match: regexp.MustCompile(`(^|/)wiremock$`), port: 8080, scheme: "http"},
}

func kindByName(n string) *kind {
	for i := range kinds {
		if kinds[i].name == n {
			return &kinds[i]
		}
	}
	return nil
}

// imageKind names the kind of an image like docker.io/library/postgres:16.
func imageKind(image string) *kind {
	name := image
	if i := strings.LastIndex(name, "@"); i >= 0 {
		name = name[:i]
	}
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name = name[:i]
	}
	for i := range kinds {
		if kinds[i].match.MatchString(name) {
			return &kinds[i]
		}
	}
	return nil
}

type composeFile struct {
	Services map[string]composeSvc `yaml:"services"`
}

type composeSvc struct {
	Image       string         `yaml:"image"`
	Build       any            `yaml:"build"`
	Entrypoint  any            `yaml:"entrypoint"`
	Command     any            `yaml:"command"`
	Environment yaml.Node      `yaml:"environment"`
	Ports       []any          `yaml:"ports"`
	Healthcheck *composeHealth `yaml:"healthcheck"`
	Restart     string         `yaml:"restart"`
	DependsOn   any            `yaml:"depends_on"`
}

type composeHealth struct {
	Test    any  `yaml:"test"`
	Disable bool `yaml:"disable"`
}

// readCompose turns the compose file's services into dependencies, and
// the ones the repo builds from its own cmd/ folders into services.
func (d *drafter) readCompose(file string, b []byte) error {
	var root yaml.Node
	if err := yaml.Unmarshal(b, &root); err != nil {
		return fmt.Errorf("%s isn't valid YAML: %v", file, err)
	}
	var cf composeFile
	if err := root.Decode(&cf); err != nil {
		return fmt.Errorf("%s: %v", file, err)
	}
	lines := serviceLines(&root)
	appEnv := map[string]composeSvc{}
	for _, n := range sortedKeys(cf.Services) {
		cs := cf.Services[n]
		line := lines[n]
		if cs.Build != nil {
			if pkg := d.cmdFor(n, cs); pkg != nil {
				s := d.service(pkg.name, "./"+pkg.dir, file, line)
				s.fromCompose = true
				appEnv[s.name] = cs
				d.found("service", s.name, file, line, fmt.Sprintf("%s builds the repo's code; it will run on the host from ./%s", n, pkg.dir))
				if p := firstPort(cs.Ports); p.published > 0 {
					s.port = p.published
				} else if p.container > 0 {
					s.port = p.container
				}
				continue
			}
		}
		dp := &dep{name: n, image: cs.Image, file: file, line: line, ports: map[int]int{}, env: envMap(cs.Environment)}
		for _, p := range cs.Ports {
			pp := parsePort(p)
			if pp.container == 0 {
				d.gap(fmt.Sprintf("a port of %s (%v) couldn't be read", n, p), file, line, "write it as \"HOST:CONTAINER\" or a container port")
				continue
			}
			if _, ok := dp.ports[pp.container]; !ok {
				dp.order = append(dp.order, pp.container)
			}
			dp.ports[pp.container] = pp.published
		}
		dp.healthcheck = cs.Healthcheck != nil && !cs.Healthcheck.Disable && !isNone(cs.Healthcheck.Test)
		dp.oneShot = (cs.Restart == "no" || cs.Restart == `"no"`) && len(cs.Ports) == 0
		if !dp.oneShot && len(cs.Ports) == 0 && !dp.healthcheck && regexp.MustCompile(`(?i)(init|migrat|setup|seed)`).MatchString(n) {
			dp.oneShot = true
			d.guess("$.dependencies."+n+".wait", "completed", "its name and the missing ports suggest a one-shot setup container", file, line)
		}
		if k := imageKind(cs.Image); k != nil {
			dp.kind = k.name
			if !dp.oneShot && !dp.published(k.port) {
				d.gap(fmt.Sprintf("%s doesn't publish port %d, so services on the host can't reach it and it has no url", n, k.port), file, line,
					fmt.Sprintf("add ports: [\"%d\"] to %s in %s, then run envstack init --force", k.port, n, file))
			}
		}
		detail := "image " + orNone(cs.Image)
		switch {
		case dp.oneShot:
			detail += ", one-shot: Envstack waits for it to exit 0"
		case dp.healthcheck:
			detail += ", with a healthcheck"
		default:
			detail += ", no healthcheck"
			d.gap(n+" has no healthcheck, so Envstack can only wait for it to start", file, line,
				"add a healthcheck to "+n+" in "+file+" (lint will keep flagging it)")
		}
		if cs.Build != nil && cs.Image == "" {
			detail += "; Compose builds it, and no cmd/ folder matches it"
		}
		d.deps[n] = dp
		d.found("dependency", n, file, line, detail)
	}
	// Environment from compose is the best source for a service's env.
	for name, cs := range appEnv {
		s := d.svcs[name]
		keys, vals := envList(cs.Environment)
		for i, k := range keys {
			s.env = append(s.env, kv{k, vals[i]})
		}
		for _, n := range dependsOn(cs.DependsOn) {
			s.needs[n] = true
		}
	}
	return nil
}

// cmdFor finds the cmd/ folder a compose service builds: one named like
// the service, or one its entrypoint or command names.
func (d *drafter) cmdFor(name string, cs composeSvc) *cmdPkg {
	if p := d.cmds[name]; p != nil {
		return p
	}
	run := strings.Join(append(strList(cs.Entrypoint), strList(cs.Command)...), " ")
	for _, n := range sortedKeys(d.cmds) {
		if regexp.MustCompile(`(^|[/\s])` + regexp.QuoteMeta(n) + `(\s|$)`).MatchString(run) {
			return d.cmds[n]
		}
	}
	return nil
}

func (d *drafter) service(name, pkg, file string, line int) *svc {
	s := d.svcs[name]
	if s == nil {
		s = &svc{name: name, needs: map[string]bool{}}
		d.svcs[name] = s
	}
	s.goPkg, s.file, s.line = pkg, file, line
	return s
}

// serviceLines finds the line each service starts on.
func serviceLines(root *yaml.Node) map[string]int {
	out := map[string]int{}
	if len(root.Content) == 0 {
		return out
	}
	top := root.Content[0]
	for i := 0; i+1 < len(top.Content); i += 2 {
		if top.Content[i].Value != "services" {
			continue
		}
		m := top.Content[i+1]
		for j := 0; j+1 < len(m.Content); j += 2 {
			out[m.Content[j].Value] = m.Content[j].Line
		}
	}
	return out
}

type port struct{ container, published int }

func firstPort(ps []any) port {
	for _, p := range ps {
		if pp := parsePort(p); pp.container > 0 {
			return pp
		}
	}
	return port{}
}

// parsePort reads 5432, "5432", "5432:5432", "127.0.0.1:5432:5432",
// "5432/tcp" and the long form { target, published }.
func parsePort(p any) port {
	switch v := p.(type) {
	case int:
		return port{container: v}
	case map[string]any:
		t, _ := strconv.Atoi(fmt.Sprint(v["target"]))
		pub, _ := strconv.Atoi(fmt.Sprint(v["published"]))
		return port{container: t, published: pub}
	case string:
		s, _, _ := strings.Cut(v, "/")
		parts := strings.Split(s, ":")
		c, err := strconv.Atoi(parts[len(parts)-1])
		if err != nil {
			return port{}
		}
		out := port{container: c}
		if len(parts) >= 2 {
			out.published, _ = strconv.Atoi(parts[len(parts)-2])
		}
		return out
	}
	return port{}
}

func isNone(test any) bool {
	l := strList(test)
	return len(l) > 0 && strings.EqualFold(l[0], "NONE")
}

func strList(v any) []string {
	switch x := v.(type) {
	case string:
		return strings.Fields(x)
	case []any:
		var out []string
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
		return out
	}
	return nil
}

// envList reads environment: as a map or a list of K=V, in written
// order, with each value exactly as written. A key with no value passes
// the shell's value through, as Compose does.
func envList(n yaml.Node) (keys, vals []string) {
	add := func(k, v string, bare bool) {
		if bare {
			v = "${" + k + ":-}"
		}
		keys, vals = append(keys, k), append(vals, v)
	}
	switch n.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(n.Content); i += 2 {
			v := n.Content[i+1]
			add(n.Content[i].Value, v.Value, v.Tag == "!!null" && (v.Value == "" || v.Value == "~" || v.Value == "null"))
		}
	case yaml.SequenceNode:
		for _, e := range n.Content {
			k, v, ok := strings.Cut(e.Value, "=")
			add(k, v, !ok)
		}
	}
	return keys, vals
}

func envMap(v yaml.Node) map[string]string {
	k, val := envList(v)
	out := map[string]string{}
	for i := range k {
		out[k[i]] = val[i]
	}
	return out
}

func dependsOn(v any) []string {
	var out []string
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			out = append(out, fmt.Sprint(e))
		}
	case map[string]any:
		out = sortedKeys(x)
	}
	return out
}

func orNone(s string) string {
	if s == "" {
		return "(built)"
	}
	return s
}

// planCompose decides which official images a repo with no compose file
// needs, from what its code, go.mod, package.json and .env files use.
func (d *drafter) planCompose() {
	want := map[string]string{} // kind to why
	note := func(k, why string) {
		if _, ok := want[k]; !ok {
			want[k] = why
		}
	}
	if b, err := os.ReadFile(filepath.Join(d.dir, "go.mod")); err == nil {
		for mod, k := range map[string]string{
			"github.com/jackc/pgx": "postgres", "github.com/lib/pq": "postgres", "gorm.io/driver/postgres": "postgres",
			"github.com/redis/go-redis": "redis", "github.com/go-redis/redis": "redis", "github.com/gomodule/redigo": "redis",
			"github.com/apache/pulsar-client-go": "pulsar", "github.com/aerospike/aerospike-client-go": "aerospike",
			"github.com/go-sql-driver/mysql": "mysql", "go.mongodb.org/mongo-driver": "mongo",
			"github.com/rabbitmq/amqp091-go": "rabbitmq", "github.com/streadway/amqp": "rabbitmq",
		} {
			if bytes.Contains(b, []byte(mod)) {
				note(k, "go.mod requires "+mod)
			}
		}
	}
	if b, err := os.ReadFile(filepath.Join(d.dir, "package.json")); err == nil {
		for pkg, k := range map[string]string{`"pg"`: "postgres", `"postgres"`: "postgres", `"redis"`: "redis", `"ioredis"`: "redis",
			`"mysql2"`: "mysql", `"mongodb"`: "mongo", `"mongoose"`: "mongo", `"amqplib"`: "rabbitmq", `"pulsar-client"`: "pulsar", `"aerospike"`: "aerospike"} {
			if bytes.Contains(b, []byte(pkg)) {
				note(k, "package.json uses "+strings.Trim(pkg, `"`))
			}
		}
	}
	for _, e := range d.dotenv {
		if k := schemeKind(e.value); k != "" {
			note(k, fmt.Sprintf("%s:%d sets %s to a %s url", e.file, e.line, e.key, k))
		}
	}
	for _, p := range d.cmds {
		for _, r := range p.reads {
			if k := nameKind(r.name); k != "" && k != "pulsar-admin" {
				note(k, fmt.Sprintf("%s:%d reads %s", r.file, r.line, r.name))
			}
		}
	}
	if len(want) == 0 {
		d.gap("no compose file, and nothing in the repo named a database, cache or broker", "", 0,
			"if the services need one, add a compose file with it (and a healthcheck), then run envstack init --force")
		return
	}
	var b strings.Builder
	b.WriteString("# Drafted by envstack init: official images, each with a healthcheck.\n")
	b.WriteString("# Ports are left for Compose to pick, so instances can run side by side.\nservices:\n")
	for _, kn := range sortedKeys(want) {
		k := kindByName(kn)
		if k == nil || k.image == "" {
			continue
		}
		fmt.Fprintf(&b, "  %s:\n    image: %s\n", k.name, k.image)
		if k.command != "" {
			fmt.Fprintf(&b, "    command: %s\n", k.command)
		}
		if len(k.env) > 0 {
			b.WriteString("    environment:\n")
			for _, e := range k.env {
				fmt.Fprintf(&b, "      %s: %s\n", e[0], e[1])
			}
		}
		var ps []string
		for _, p := range k.ports {
			ps = append(ps, strconv.Quote(strconv.Itoa(p)))
		}
		fmt.Fprintf(&b, "    ports: [%s]\n", strings.Join(ps, ", "))
		fmt.Fprintf(&b, "    healthcheck: { test: %s, interval: 2s, retries: 60 }\n", k.health)
		dp := &dep{name: k.name, kind: k.name, image: k.image, file: d.res.ComposeFile, ports: map[int]int{}, healthcheck: true, env: map[string]string{}}
		for _, p := range k.ports {
			dp.ports[p] = 0
			dp.order = append(dp.order, p)
		}
		for _, e := range k.env {
			dp.env[e[0]] = e[1]
		}
		d.deps[k.name] = dp
		d.found("dependency", k.name, "", 0, want[kn]+"; drafted "+k.image+" in "+d.res.ComposeFile)
		d.guess("$.dependencies."+k.name, k.image, "no compose file: an official image with a healthcheck, for "+want[kn], "", 0)
	}
	d.res.Compose = []byte(b.String())
}

// schemeKind names the kind a url's scheme points to.
func schemeKind(v string) string {
	s, _, ok := strings.Cut(v, "://")
	if !ok {
		return ""
	}
	switch strings.ToLower(s) {
	case "postgres", "postgresql":
		return "postgres"
	case "redis", "rediss":
		return "redis"
	case "pulsar", "pulsar+ssl":
		return "pulsar"
	case "aerospike":
		return "aerospike"
	case "mysql":
		return "mysql"
	case "mongodb", "mongodb+srv":
		return "mongo"
	case "amqp", "amqps":
		return "rabbitmq"
	}
	return ""
}

// nameKind names the kind a variable's name points to, or "".
func nameKind(n string) string {
	u := strings.ToUpper(n)
	switch {
	case strings.Contains(u, "PULSAR") && (strings.Contains(u, "ADMIN") || strings.Contains(u, "HTTP") || strings.Contains(u, "WEB")):
		return "pulsar-admin"
	case u == "DATABASE_URL" || u == "DB_URL" || strings.HasPrefix(u, "POSTGRES") || strings.HasPrefix(u, "PG") && len(u) > 2:
		return "postgres"
	case strings.Contains(u, "REDIS") || strings.Contains(u, "CACHE"):
		return "redis"
	case strings.Contains(u, "PULSAR"):
		return "pulsar"
	case strings.Contains(u, "AEROSPIKE"):
		return "aerospike"
	case strings.Contains(u, "MYSQL"):
		return "mysql"
	case strings.Contains(u, "MONGO"):
		return "mongo"
	case strings.Contains(u, "AMQP") || strings.Contains(u, "RABBIT"):
		return "rabbitmq"
	}
	return ""
}

// sortedInts is the container ports of a dependency, as written.
func (dp *dep) sortedPorts() []int {
	if len(dp.order) > 0 {
		return dp.order
	}
	out := make([]int, 0, len(dp.ports))
	for p := range dp.ports {
		out = append(out, p)
	}
	sort.Ints(out)
	return out
}
