package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/docker"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

// minGo is the oldest Go that builds this repo and a stack's go: services.
const minGo = "1.25"

// Check results a doctor run gives.
const (
	checkPass = "pass"
	checkWarn = "warn" // works, but something will be missing later
	checkFail = "fail" // envstack up or a plan run won't work until it's fixed
)

// doctorCheck is one thing the doctor looked at.
type doctorCheck struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Fix    string `json:"fix,omitempty"`
}

type doctorDoc struct {
	Stack    string         `json:"stack,omitempty"`
	Checks   []*doctorCheck `json:"checks"`
	Passed   int            `json:"passed"`
	Warnings int            `json:"warnings"`
	Failed   int            `json:"failed"`
}

// machine is what the doctor reads from the computer. Tests replace it.
type machine struct {
	lookPath func(string) (string, error)
	run      func(ctx context.Context, name string, args ...string) ([]byte, error)
	getenv   func(string) (string, bool)
	portFree func(int) bool
	goos     string
	euid     int
}

func realMachine() machine {
	return machine{
		lookPath: exec.LookPath,
		run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).CombinedOutput()
		},
		getenv:   os.LookupEnv,
		portFree: portFree,
		goos:     runtime.GOOS,
		euid:     os.Geteuid(),
	}
}

func (a *app) doctor(args []string) error {
	fs := newFlags("doctor")
	file := fs.String("file", defaultFile(), "the stack file")
	pos, err := a.flags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) > 0 {
		return badInput("doctor takes flags only; run envstack doctor -h", "doctor doesn't take %q", pos[0])
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	named := false
	fs.Visit(func(fl *flag.Flag) { named = named || fl.Name == "file" })
	doc := runDoctor(ctx, realMachine(), *file, named)
	err = a.result(doc, func(w io.Writer) { printDoctor(w, doc) })
	if err == nil && doc.Failed > 0 {
		return &cliError{Code: exitUnhealthy, shown: true}
	}
	return err
}

// runDoctor checks that this machine can run the stack and its plans. It
// starts nothing and changes nothing.
// named says the file was passed with --file, so a missing one is a
// mistake, not a repo without a stack.
func runDoctor(ctx context.Context, m machine, file string, named bool) *doctorDoc {
	doc := &doctorDoc{Checks: []*doctorCheck{}}
	add := func(c *doctorCheck) { doc.Checks = append(doc.Checks, c) }

	// The stack file first: it says what the rest must have.
	var f *stackfile.File
	sc := &doctorCheck{ID: "stack-file", Name: "stack file"}
	loaded, err := stackfile.Load(file)
	var nf *stackfile.NotFoundError
	var se *stackfile.Error
	switch {
	case errors.As(err, &nf) && named:
		sc.Status, sc.Detail = checkFail, file+" doesn't exist"
		sc.Fix = "check the path passed to --file"
	case errors.As(err, &nf):
		sc.Status, sc.Detail = checkWarn, "no "+file+" here, so only the tools are checked"
		sc.Fix = "run envstack doctor in a repo with a stack file, or pass --file"
	case errors.As(err, &se) && len(se.Problems) > 0:
		sc.Status, sc.Detail = checkFail, fmt.Sprintf("%s has %d problem(s); the first: %s", file, len(se.Problems), se.Problems[0].Message)
		sc.Fix = se.Problems[0].Fix
		if sc.Fix == "" {
			sc.Fix = "run envstack up --dry-run for every problem with its line"
		}
	case err != nil:
		sc.Status, sc.Detail, sc.Fix = checkFail, err.Error(), "check that "+file+" can be read"
	default:
		f = loaded
		doc.Stack = f.Name
		sc.Status, sc.Detail = checkPass, fmt.Sprintf("%s (%s): %d dependencies, %d services", file, f.Name, len(f.Dependencies), len(f.Services))
	}
	add(sc)

	needDocker, needGo := f == nil, f == nil
	if f != nil {
		needDocker = len(f.Dependencies) > 0
		for _, s := range f.Services {
			if s.Go != "" {
				needGo = true
			}
		}
	}
	// With no stack file nothing is known to need them, so a miss warns.
	missing := checkWarn
	if f != nil {
		missing = checkFail
	}

	add(checkGo(ctx, m, needGo, missing))
	add(checkDocker(ctx, m, needDocker, missing))
	add(checkTool(m, "git", "git", checkFail, "install git from https://git-scm.com/downloads", "clones the repos and finds the repo root"))
	add(checkTool(m, "hurl", "hurl", checkWarn, "install Hurl from https://hurl.dev/docs/installation.html, or run plans with --to curl", "runs Hurl plans"))
	add(checkTool(m, "curl", "curl", checkWarn, "install curl with the system's package manager", "runs curl plans"))
	add(checkTool(m, "jq", "jq", checkWarn, "install jq with the system's package manager (https://jqlang.org/download)", "checks JSON in curl plans"))
	add(checkTool(m, "node", "npx", checkWarn, "install Node.js 18 or later from https://nodejs.org, then npx playwright install chromium", "runs Playwright plans"))
	add(checkTool(m, "proofstack", "proofstack", checkWarn, "go install github.com/JustinTurkaly/proofstack/cmd/proofstack@latest, or put a release binary on PATH", "runs and lints the plans"))

	if f != nil {
		add(checkEnv(m, f))
		add(checkPorts(m, f))
	}

	for _, c := range doc.Checks {
		switch c.Status {
		case checkPass:
			doc.Passed++
		case checkWarn:
			doc.Warnings++
		case checkFail:
			doc.Failed++
		}
	}
	return doc
}

func checkGo(ctx context.Context, m machine, need bool, missing string) *doctorCheck {
	c := &doctorCheck{ID: "go", Name: "go"}
	fix := "install Go " + minGo + " or later from https://go.dev/dl"
	if _, err := m.lookPath("go"); err != nil {
		c.Status, c.Detail, c.Fix = goMiss(need, missing), "not on PATH", fix
		return c
	}
	out, err := m.run(ctx, "go", "env", "GOVERSION")
	v := strings.TrimSpace(string(out))
	if err != nil || v == "" {
		c.Status, c.Detail, c.Fix = goMiss(need, missing), "go is on PATH but go env GOVERSION failed", fix
		return c
	}
	if !versionAtLeast(strings.TrimPrefix(v, "go"), minGo) {
		c.Status, c.Detail, c.Fix = goMiss(need, missing), v+", older than go"+minGo, fix
		return c
	}
	c.Status, c.Detail = checkPass, v
	if !need {
		c.Detail += " (no service here builds with go:)"
	}
	return c
}

func goMiss(need bool, missing string) string {
	if need {
		return missing
	}
	return checkWarn
}

func checkDocker(ctx context.Context, m machine, need bool, missing string) *doctorCheck {
	c := &doctorCheck{ID: "docker", Name: "docker"}
	status := missing
	if !need {
		status = checkWarn
	}
	if _, err := m.lookPath("docker"); err != nil {
		c.Status, c.Detail, c.Fix = status, "not on PATH", docker.InstallHint(m.goos)
		return c
	}
	if out, err := m.run(ctx, "docker", "compose", "version", "--short"); err != nil {
		c.Status, c.Detail = status, "docker compose isn't installed ("+firstOutLine(out)+")"
		c.Fix = "install the Docker Compose v2 plugin (docker compose, not docker-compose)"
		return c
	}
	out, err := m.run(ctx, "docker", "version", "--format", "{{.Server.Version}}")
	v := strings.TrimSpace(string(out))
	if err != nil || v == "" {
		c.Status, c.Detail, c.Fix = status, "the Docker daemon isn't answering", docker.StartHint(m.goos)
		if _, err := m.lookPath("dockerd"); err == nil && m.goos == "linux" && m.euid == 0 {
			// envstack up starts dockerd itself here.
			c.Status, c.Detail, c.Fix = checkWarn, "the Docker daemon isn't running yet; envstack up starts it, since this is Linux and you're root", ""
		}
		return c
	}
	c.Status, c.Detail = checkPass, "daemon "+v+", compose v2"
	return c
}

func checkTool(m machine, name, bin, missing, fix, what string) *doctorCheck {
	c := &doctorCheck{ID: name, Name: name}
	p, err := m.lookPath(bin)
	if err != nil {
		c.Status, c.Detail, c.Fix = missing, bin+" not on PATH; it "+what, fix
		return c
	}
	c.Status, c.Detail = checkPass, p
	return c
}

// checkEnv reports ${env.NAME} references with no default that aren't set.
func checkEnv(m machine, f *stackfile.File) *doctorCheck {
	c := &doctorCheck{ID: "env", Name: "env vars"}
	names, err := f.EnvNeeded()
	if err != nil {
		c.Status, c.Detail, c.Fix = checkFail, err.Error(), "check that the stack file can be read"
		return c
	}
	var unset []string
	for _, n := range names {
		if v, ok := m.getenv(n); !ok || v == "" {
			unset = append(unset, n)
		}
	}
	switch {
	case len(names) == 0:
		c.Status, c.Detail = checkPass, "the stack file needs none"
	case len(unset) == 0:
		c.Status, c.Detail = checkPass, "all set: "+strings.Join(names, ", ")
	default:
		c.Status, c.Detail = checkFail, "not set: "+strings.Join(unset, ", ")
		c.Fix = "export them before envstack up (or put them in your shell profile or the cloud environment's settings), or give each a default with ${env.NAME:-value}"
	}
	return c
}

// checkPorts reports fixed host ports something else already holds.
func checkPorts(m machine, f *stackfile.File) *doctorCheck {
	c := &doctorCheck{ID: "ports", Name: "ports"}
	owner := map[int]string{}
	for n, s := range f.Services {
		if s.Port != 0 {
			owner[s.Port] = n
		}
	}
	for n := range f.Dependencies {
		for _, cp := range f.DepPorts(n) {
			if hp := f.FixedDepPort(n, cp); hp != 0 {
				owner[hp] = n
			}
		}
	}
	if len(owner) == 0 {
		c.Status, c.Detail = checkPass, "no fixed ports; envstack picks free ones"
		return c
	}
	var ports []int
	for p := range owner {
		ports = append(ports, p)
	}
	sort.Ints(ports)
	var taken []string
	for _, p := range ports {
		if !m.portFree(p) {
			taken = append(taken, fmt.Sprintf("%d (%s)", p, owner[p]))
		}
	}
	if len(taken) == 0 {
		c.Status, c.Detail = checkPass, fmt.Sprintf("%d fixed port(s) free", len(ports))
		return c
	}
	c.Status, c.Detail = checkWarn, "in use: "+strings.Join(taken, ", ")
	c.Fix = "envstack status shows whether an instance of this stack holds them; otherwise stop what does, or run envstack up --ports auto"
	return c
}

// versionAtLeast compares dotted versions like 1.25.3 and 1.25.
func versionAtLeast(have, want string) bool {
	h, w := strings.Split(have, "."), strings.Split(want, ".")
	for i := 0; i < len(w); i++ {
		hv := 0
		if i < len(h) {
			// Only the leading digits count, so 26rc1 is 26.
			num := h[i]
			if j := strings.IndexFunc(num, func(r rune) bool { return r < '0' || r > '9' }); j >= 0 {
				num = num[:j]
			}
			hv, _ = strconv.Atoi(num)
		}
		wv, _ := strconv.Atoi(w[i])
		if hv != wv {
			return hv > wv
		}
	}
	return true
}

func firstOutLine(b []byte) string {
	s := strings.TrimSpace(string(b))
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		s = s[:i]
	}
	if s == "" {
		return "no output"
	}
	return s
}

func printDoctor(w io.Writer, doc *doctorDoc) {
	fmt.Fprintf(w, "envstack doctor: %d passed, %d warnings, %d failed\n", doc.Passed, doc.Warnings, doc.Failed)
	for _, c := range doc.Checks {
		mark := "ok  "
		switch c.Status {
		case checkWarn:
			mark = "warn"
		case checkFail:
			mark = "FAIL"
		}
		fmt.Fprintf(w, "  %s  %-11s %s\n", mark, c.Name, c.Detail)
		if c.Fix != "" {
			fmt.Fprintf(w, "        %-11s fix: %s\n", "", c.Fix)
		}
	}
	if doc.Failed == 0 {
		fmt.Fprintln(w, "Ready: envstack up starts the stack.")
	}
}
