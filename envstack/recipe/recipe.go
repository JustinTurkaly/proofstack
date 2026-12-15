package recipe

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"

	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// Names are the recipes Envstack ships.
var Names = []string{"postgres", "pulsar", "redis", "wiremock"}

// Pinned releases. A new version means a new URL and a new checksum,
// copied from the project's own checksum file at the time.
var (
	// https://archive.apache.org/dist/pulsar/pulsar-4.0.4/apache-pulsar-4.0.4-bin.tar.gz.sha512
	PulsarRelease = Artifact{Tool: "pulsar", Version: "4.0.4", Extract: true,
		URL: "https://archive.apache.org/dist/pulsar/pulsar-4.0.4/apache-pulsar-4.0.4-bin.tar.gz",
		Sum: "sha512:6dd1a9698217363fe314fa9bfdbb093bb5d769f479deea9981ce4487db8ccdfa78a62ebb885d06b1d984f8298d8f9a7021beca9230609b570ef77f2209f19011"}
	// Maven Central; its .sha1 matched (1f145fcea46db8d6672cb8bde4be67c1aa34db0d)
	// when this sha256 was taken.
	WireMockRelease = Artifact{Tool: "wiremock", Version: "3.9.1",
		URL: "https://repo1.maven.org/maven2/org/wiremock/wiremock-standalone/3.9.1/wiremock-standalone-3.9.1.jar",
		Sum: "sha256:723a880d50d3b0a145af0df07e578c2cb85e77feb2231e6991c9a1366926912c"}
)

// Opts is what a recipe needs to know about the dependency.
type Opts struct {
	Part     string            // the dependency's name
	Ports    []int             // its container ports, from compose, smallest first
	Env      map[string]string // its native: env, such as POSTGRES_DB
	Dir      string            // its native: dir, relative to the stack file, if any
	Progress func(string)
}

// Plan is how to run one recipe: a native block whose ${...} references
// Envstack resolves as for any other, plus where each tool came from.
type Plan struct {
	Native *stackfile.Native
	Got    []Got
}

// ExtraPorts are container ports a recipe needs beyond what compose
// publishes, such as Pulsar's bookie; Envstack gives each a host port as
// for any other, so ${port.N} works and a later up keeps it.
func ExtraPorts(name string, ports []int) []int {
	if name != "pulsar" {
		return nil
	}
	out := []int{3181}
	has := false
	for _, p := range ports {
		has = has || p == 8080
	}
	if !has {
		out = append(out, 8080)
	}
	return out
}

// Build finds or fetches what the recipe needs and returns how to run it.
func Build(ctx context.Context, name string, o Opts) (*Plan, error) {
	switch name {
	case "postgres":
		return postgres(o)
	case "redis":
		return redis(o)
	case "wiremock":
		return wiremock(ctx, o)
	case "pulsar":
		return pulsar(ctx, o)
	}
	return nil, fmt.Errorf("no recipe named %s; use one of %s", name, strings.Join(Names, ", "))
}

func port(o Opts, want int) (int, error) {
	for _, p := range o.Ports {
		if p == want {
			return p, nil
		}
	}
	if len(o.Ports) > 0 {
		return o.Ports[0], nil
	}
	return 0, fmt.Errorf("%s publishes no port in compose; give it ports: [\"%d\"]", o.Part, want)
}

func install(linux, mac string) string {
	if runtime.GOOS == "darwin" {
		return mac
	}
	return linux
}

var versionRe = regexp.MustCompile(`(\d+)(?:\.(\d+))?`)

// major is the first number in out, such as 16 in "postgres (PostgreSQL) 16.4".
func major(out string) int {
	m := versionRe.FindStringSubmatch(out)
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[1])
	return n
}

// findBin looks for name on PATH, then in each of dirs (globs), the
// newest version first.
func findBin(name string, dirs ...string) string {
	if p, err := exec.LookPath(name); err == nil {
		return p
	}
	for _, g := range dirs {
		ms, _ := filepath.Glob(filepath.Join(g, name))
		sort.Slice(ms, func(i, j int) bool { return major(ms[i]) > major(ms[j]) })
		for _, m := range ms {
			if fi, err := os.Stat(m); err == nil && !fi.IsDir() {
				return m
			}
		}
	}
	return ""
}

func versionOf(bin string, args ...string) (string, int) {
	out, _ := exec.Command(bin, args...).CombinedOutput()
	s := strings.TrimSpace(string(out))
	return s, major(s)
}

func postgres(o Opts) (*Plan, error) {
	inst := install("apt-get install postgresql (Debian or Ubuntu)", "brew install postgresql@16")
	pg := findBin("postgres", "/usr/lib/postgresql/*/bin", "/usr/local/pgsql/bin", "/opt/homebrew/opt/postgresql@*/bin", "/usr/local/opt/postgresql@*/bin")
	if pg == "" {
		return nil, &ToolError{Tool: "postgres", Problem: "isn't installed, and PostgreSQL publishes no binaries Envstack can fetch", Install: inst}
	}
	full, v := versionOf(pg, "--version")
	if v < 14 {
		return nil, &ToolError{Tool: "postgres", Problem: "is too old (" + full + "); the recipe needs 14 or newer", Install: inst}
	}
	if os.Geteuid() == 0 {
		return nil, &ToolError{Tool: "postgres", Problem: "refuses to run as root, and Envstack is running as root", Install: "run envstack as a normal user (the native driver needs no root)"}
	}
	bin := filepath.Dir(pg)
	p, err := port(o, 5432)
	if err != nil {
		return nil, err
	}
	user := orDefault(o.Env["POSTGRES_USER"], "postgres")
	db := orDefault(o.Env["POSTGRES_DB"], user)
	ref := fmt.Sprintf("${port.%d}", p)
	data := "${data}/pgdata"
	n := &stackfile.Native{
		Init: []stackfile.StrList{{"sh", "-c", fmt.Sprintf("test -f %s/PG_VERSION || %s -D %s -U %s --auth=trust -E UTF8 --no-sync >/dev/null",
			data, shq(filepath.Join(bin, "initdb")), data, shq(user))}},
		// -k "" turns the Unix socket off: everything here uses TCP, and a
		// socket under a deep data folder can pass the 107-byte path limit.
		Run:   stackfile.StrList{pg, "-D", data, "-p", ref, "-h", "${host}", "-k", "", "-c", "fsync=off"},
		Ready: &stackfile.Check{Command: stackfile.StrList{filepath.Join(bin, "pg_isready"), "-q", "-h", "${host}", "-p", ref}, Timeout: "30s"},
	}
	if db != user {
		psql := shq(filepath.Join(bin, "psql"))
		n.Setup = []stackfile.StrList{{"sh", "-c", fmt.Sprintf(
			`%s -h ${host} -p %s -U %s -d postgres -tAc "SELECT 1 FROM pg_database WHERE datname='%s'" | grep -q 1 || %s -h ${host} -p %s -U %s -d postgres -qc 'CREATE DATABASE "%s"'`,
			psql, ref, shq(user), sqlq(db), psql, ref, shq(user), sqlq(db))}}
	}
	return &Plan{Native: n, Got: []Got{{Part: o.Part, Tool: "postgres", Version: strconv.Itoa(v), Source: "system", Path: pg}}}, nil
}

func redis(o Opts) (*Plan, error) {
	inst := install("apt-get install redis-server (Debian or Ubuntu)", "brew install redis")
	rs := findBin("redis-server", "/usr/local/bin", "/opt/homebrew/bin")
	if rs == "" {
		return nil, &ToolError{Tool: "redis-server", Problem: "isn't installed, and Redis publishes no binaries Envstack can fetch", Install: inst}
	}
	full, v := versionOf(rs, "--version")
	if m := regexp.MustCompile(`v=(\d+)`).FindStringSubmatch(full); m != nil {
		v, _ = strconv.Atoi(m[1])
	}
	if v < 6 {
		return nil, &ToolError{Tool: "redis-server", Problem: "is too old (" + full + "); the recipe needs 6 or newer", Install: inst}
	}
	p, err := port(o, 6379)
	if err != nil {
		return nil, err
	}
	n := &stackfile.Native{
		Run: stackfile.StrList{rs, "--port", fmt.Sprintf("${port.%d}", p), "--bind", "${host}", "--dir", "${data}",
			"--save", "", "--appendonly", "no", "--daemonize", "no"},
	}
	return &Plan{Native: n, Got: []Got{{Part: o.Part, Tool: "redis-server", Version: strconv.Itoa(v), Source: "system", Path: rs}}}, nil
}

// java finds Java 17 or newer, which Envstack can't fetch.
func java(part, tool string) (string, Got, error) {
	inst := install("apt-get install openjdk-17-jre-headless (Debian or Ubuntu)", "brew install openjdk@17")
	j := ""
	if h := os.Getenv("JAVA_HOME"); h != "" {
		if _, err := os.Stat(filepath.Join(h, "bin", "java")); err == nil {
			j = filepath.Join(h, "bin", "java")
		}
	}
	if j == "" {
		j = findBin("java")
	}
	if j == "" {
		return "", Got{}, &ToolError{Tool: "java", Problem: "isn't installed; the " + tool + " recipe needs Java 17 or newer, which Envstack can't fetch", Install: inst}
	}
	out, _ := exec.Command(j, "-version").CombinedOutput()
	m := regexp.MustCompile(`version "(\d+)(?:\.(\d+))?`).FindStringSubmatch(string(out))
	v := 0
	if m != nil {
		v, _ = strconv.Atoi(m[1])
		if v == 1 && m[2] != "" {
			v, _ = strconv.Atoi(m[2])
		}
	}
	if v < 17 {
		return "", Got{}, &ToolError{Tool: "java", Problem: fmt.Sprintf("is version %d; the %s recipe needs 17 or newer", v, tool), Install: inst}
	}
	return j, Got{Part: part, Tool: "java", Version: strconv.Itoa(v), Source: "system", Path: j}, nil
}

func wiremock(ctx context.Context, o Opts) (*Plan, error) {
	j, gj, err := java(o.Part, "wiremock")
	if err != nil {
		return nil, err
	}
	jar, gw, err := Fetch(ctx, WireMockRelease, o.Progress)
	if err != nil {
		return nil, err
	}
	gw.Part = o.Part
	p, err := port(o, 8080)
	if err != nil {
		return nil, err
	}
	root := "${data}"
	if o.Dir != "" {
		root = "${dir}/" + o.Dir
	}
	n := &stackfile.Native{
		Run:   stackfile.StrList{j, "-jar", jar, "--port", fmt.Sprintf("${port.%d}", p), "--bind-address", "${host}", "--root-dir", root, "--disable-banner"},
		Env:   javaEnv(),
		Ready: &stackfile.Check{HTTP: "/__admin/mappings", Timeout: "60s"},
	}
	return &Plan{Native: n, Got: []Got{gj, gw}}, nil
}

func pulsar(ctx context.Context, o Opts) (*Plan, error) {
	j, gj, err := java(o.Part, "pulsar")
	if err != nil {
		return nil, err
	}
	home, gp := "", Got{}
	if h := os.Getenv("PULSAR_HOME"); h != "" {
		if _, err := os.Stat(filepath.Join(h, "bin", "pulsar")); err == nil {
			home, gp = h, Got{Part: o.Part, Tool: "pulsar", Source: "system", Path: h}
		}
	}
	if home == "" {
		dir, g, err := Fetch(ctx, PulsarRelease, o.Progress)
		if err != nil {
			return nil, err
		}
		home, gp = filepath.Join(dir, "apache-pulsar-"+PulsarRelease.Version), g
		gp.Part = o.Part
	}
	broker, err := port(o, 6650)
	if err != nil {
		return nil, err
	}
	web := "${port.8080}"
	conf := "${data}/standalone.conf"
	set := func(k, v string) string { return fmt.Sprintf(" -e 's|^%s=.*|%s=%s|'", k, k, v) }
	sed := "sed" + set("brokerServicePort", fmt.Sprintf("${port.%d}", broker)) + set("webServicePort", web) +
		set("bookiePort", "${port.3181}") + set("advertisedAddress", "${host}") + set("bindAddress", "${host}") +
		set("bookkeeperNumberOfChannelsPerBookie", "4")
	env := javaEnv()
	env["JAVA_HOME"] = filepath.Dir(filepath.Dir(j))
	env["PULSAR_STANDALONE_CONF"] = conf
	env["PULSAR_LOG_DIR"] = "${data}/logs"
	env["PULSAR_MEM"] = "-Xms256m -Xmx512m -XX:MaxDirectMemorySize=256m"
	n := &stackfile.Native{
		Init: []stackfile.StrList{{"sh", "-c", sed + " " + shq(filepath.Join(home, "conf", "standalone.conf")) + " > " + conf}},
		Run: stackfile.StrList{filepath.Join(home, "bin", "pulsar"), "standalone", "--no-functions-worker", "--no-stream-storage",
			"--bookkeeper-dir", "${data}/bookkeeper", "--metadata-dir", "${data}/metadata"},
		Env:   env,
		Ready: &stackfile.Check{HTTP: "http://${host}:" + web + "/admin/v2/brokers/health", Timeout: "180s"},
	}
	return &Plan{Native: n, Got: []Got{gj, gp}}, nil
}

// javaEnv keeps JAVA_TOOL_OPTIONS, adding localhost to the hosts that
// skip a proxy it sets, so the server's own local traffic stays local.
func javaEnv() map[string]any {
	env := map[string]any{}
	if o := os.Getenv("JAVA_TOOL_OPTIONS"); strings.Contains(o, "proxyHost") && !strings.Contains(o, "nonProxyHosts") {
		env["JAVA_TOOL_OPTIONS"] = o + " -Dhttp.nonProxyHosts=localhost|127.0.0.1|::1"
	}
	return env
}

func orDefault(s, d string) string {
	if s == "" {
		return d
	}
	return s
}

// shq quotes s for sh.
func shq(s string) string {
	if regexp.MustCompile(`^[A-Za-z0-9_./:@%+=,-]+$`).MatchString(s) {
		return s
	}
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// sqlq doubles quotes for a SQL literal or identifier inside sh double quotes.
func sqlq(s string) string {
	return strings.NewReplacer("'", "''", `"`, `""`, "$", "", "`", "").Replace(s)
}
