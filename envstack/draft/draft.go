// Package draft writes a first envstack.yaml for a repo from what the repo
// already has: its compose file and healthchecks, its cmd/ folders, its
// config files and its .env files. When the repo has no compose file it
// drafts a small one from official images, each with a healthcheck.
//
// Everything it settles from the repo is listed as found; everything it
// guessed is listed as a guess; everything it couldn't settle is listed
// with a fix, so an agent (or a person) finishes the draft knowing where
// to look. It writes nothing itself: the caller decides.
package draft

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// Finding is something the repo said plainly, with where it said it.
type Finding struct {
	Kind   string `json:"kind"` // dependency, service, config, env, healthcheck
	Name   string `json:"name"`
	File   string `json:"file"`
	Line   int    `json:"line,omitempty"`
	Detail string `json:"detail"`
}

// Guess is a value the draft chose that the repo didn't say outright.
type Guess struct {
	Path  string `json:"path"` // JSON path in the stack file
	Value string `json:"value"`
	Why   string `json:"why"`
	File  string `json:"file,omitempty"`
	Line  int    `json:"line,omitempty"`
}

// Gap is something the draft couldn't settle, with what to do about it.
type Gap struct {
	What string `json:"what"`
	File string `json:"file,omitempty"`
	Line int    `json:"line,omitempty"`
	Fix  string `json:"fix"`
}

// Result is a draft: the files and what went into them.
type Result struct {
	Name string `json:"name"`
	// ComposeFile is the repo's own compose file. With none, Generated is
	// set: the stack file defines the dependencies itself and Envstack
	// writes compose.envstack.yaml from it.
	ComposeFile string    `json:"compose_file,omitempty"`
	Generated   bool      `json:"generated"`
	Found       []Finding `json:"found"`
	Guesses     []Guess   `json:"guesses"`
	Couldnt     []Gap     `json:"couldnt"`

	Stack []byte `json:"-"`
}

// ComposeNames are the compose files Draft looks for, in order.
var ComposeNames = []string{"compose.yaml", "compose.yml", "docker-compose.yaml", "docker-compose.yml"}

// Draft reads the repo at dir and drafts its stack file.
func Draft(dir string) (*Result, error) {
	st, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		return nil, fmt.Errorf("%s is not a folder", dir)
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	d := &drafter{dir: abs, res: &Result{Found: []Finding{}, Guesses: []Guess{}, Couldnt: []Gap{}},
		deps: map[string]*dep{}, svcs: map[string]*svc{}}
	d.res.Name = stackName(filepath.Base(abs))
	d.dotenv = d.readDotEnvs()
	d.cmds = d.findCmds()

	for _, n := range ComposeNames {
		if b, err := os.ReadFile(filepath.Join(abs, n)); err == nil {
			d.res.ComposeFile = n
			if err := d.readCompose(n, b); err != nil {
				return nil, err
			}
			break
		}
	}
	if d.res.ComposeFile == "" {
		d.res.Generated = true
		d.planDeps()
	}
	d.addCmdServices()
	d.settleEnv()
	d.findReady()
	d.findConfigs()
	d.res.Stack = d.renderStack()
	return d.res, nil
}

type drafter struct {
	dir    string
	res    *Result
	deps   map[string]*dep
	svcs   map[string]*svc
	dotenv []envLine
	cmds   map[string]*cmdPkg // cmd/NAME main packages by NAME
}

// dep is a compose service the stack depends on.
type dep struct {
	name, kind, image, file string
	line                    int
	ports                   map[int]int // container port to fixed host port (0: Compose picks)
	order                   []int       // container ports as written
	healthcheck             bool
	oneShot                 bool
	env                     map[string]string
	gen                     *kind // set when the draft defines the dependency itself
}

// svc is one of the repo's own programs, run on the host.
type svc struct {
	name, file  string
	line        int
	goPkg       string
	port        int
	env         []kv
	needs       map[string]bool
	ready       string
	config      *config
	reads       []envRead // variables the code reads
	listenKey   string    // the variable that got ${port}
	fromCompose bool
}

type kv struct{ k, v string }

type envRead struct {
	name, file string
	line       int
}

type config struct {
	file string
	pass string // env NAME, or "" for workdir
	set  []kv
}

func (d *drafter) found(kind, name, file string, line int, detail string) {
	d.res.Found = append(d.res.Found, Finding{Kind: kind, Name: name, File: file, Line: line, Detail: detail})
}

func (d *drafter) guess(path, value, why, file string, line int) {
	d.res.Guesses = append(d.res.Guesses, Guess{Path: path, Value: value, Why: why, File: file, Line: line})
}

func (d *drafter) gap(what, file string, line int, fix string) {
	d.res.Couldnt = append(d.res.Couldnt, Gap{What: what, File: file, Line: line, Fix: fix})
}

var reBadName = regexp.MustCompile(`[^a-z0-9_-]+`)

// stackName makes a folder name fit the stack file's name pattern.
func stackName(base string) string {
	n := reBadName.ReplaceAllString(strings.ToLower(base), "-")
	n = strings.Trim(n, "-_")
	if n == "" || n[0] < 'a' || n[0] > 'z' {
		n = "app-" + n
	}
	return strings.TrimRight(n, "-")
}

func (d *drafter) rel(p string) string {
	if r, err := filepath.Rel(d.dir, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
