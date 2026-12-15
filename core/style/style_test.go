package style

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// repo makes an empty repo root (a folder with .git) for a test.
func repo(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	return root
}

func write(t *testing.T, p, s string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

func fix(t *testing.T, err error) string {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("want a style error with a fix, got %v", err)
	}
	if e.Fix == "" {
		t.Fatalf("%q has no fix", e.Msg)
	}
	return e.Fix
}

const page = "<html><head><style>body{}</style>\n</head><body>x</body></html>"

func TestBuiltinsLookDifferent(t *testing.T) {
	got := Builtins()
	if strings.Join(got, ",") != "default,compact,light" {
		t.Fatalf("built-ins %v", got)
	}
	seen := map[string]string{}
	for _, n := range got {
		css, ok := BuiltinCSS(n)
		if !ok {
			t.Fatalf("%s has no CSS", n)
		}
		if n == Default {
			if css != "" {
				t.Fatal("the default style must add nothing to a page")
			}
			continue
		}
		if err := Check([]byte(css)); err != nil {
			t.Errorf("%s fails its own check: %v", n, err)
		}
		for other, c := range seen {
			if c == css {
				t.Errorf("%s and %s are the same", n, other)
			}
		}
		seen[n] = css
	}
	if _, ok := BuiltinCSS("_default"); ok {
		t.Error("_default is the eject source, not a style")
	}
}

func TestResolveOrder(t *testing.T) {
	root := repo(t)
	sub := filepath.Join(root, "tests", "e2e")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv(EnvVar, "")

	s, err := Resolve(sub, "")
	if err != nil || s.Name != Default || s.Set != "default" || s.CSS != "" {
		t.Fatalf("nothing set: %+v %v", s, err)
	}

	t.Setenv(EnvVar, "compact")
	if s, _ = Resolve(sub, ""); s.Name != "compact" || s.Set != "env" {
		t.Fatalf("org default: %+v", s)
	}

	write(t, filepath.Join(root, ConfigFile), `{"evidence_style":"light"}`)
	if s, _ = Resolve(sub, ""); s.Name != "light" || s.Set != "config" {
		t.Fatalf("repo config beats the org default: %+v", s)
	}

	if s, _ = Resolve(sub, "compact"); s.Name != "compact" || s.Set != "flag" {
		t.Fatalf("the flag beats the config: %+v", s)
	}
}

func TestDefaultLeavesPageAlone(t *testing.T) {
	root := repo(t)
	t.Setenv(EnvVar, "")
	unset, _ := Resolve(root, "")
	explicit, _ := Resolve(root, "default")
	a, b := Apply([]byte(page), unset), Apply([]byte(page), explicit)
	if string(a) != page || string(b) != page {
		t.Fatalf("the default changed the page:\n%s", a)
	}
	if Applied(a) != Default {
		t.Fatal(Applied(a))
	}
}

func TestApplyReplaces(t *testing.T) {
	root := repo(t)
	light, _ := Load(root, "light", "flag")
	compact, _ := Load(root, "compact", "flag")
	once := Apply([]byte(page), light)
	if !strings.Contains(string(once), `<style id="proofstack-style" data-style="light">`) || Applied(once) != "light" {
		t.Fatalf("light not laid over:\n%s", once)
	}
	twice := Apply(once, compact)
	if strings.Count(string(twice), `id="proofstack-style"`) != 1 || Applied(twice) != "compact" {
		t.Fatalf("restyling should replace the overlay:\n%s", twice)
	}
	def, _ := Load(root, "default", "flag")
	if string(Apply(twice, def)) != page {
		t.Fatal("restyling to the default should give back the plain page")
	}
	if i, j := strings.Index(string(once), "proofstack-style"), strings.Index(string(once), "</head>"); i > j {
		t.Fatal("the overlay must come after the page's own CSS, in the head")
	}
}

func TestRepoFileAndPath(t *testing.T) {
	root := repo(t)
	write(t, filepath.Join(root, Dir, "team.css"), ":root{--ps-page:#101820}")
	write(t, filepath.Join(root, "design", "print.css"), ":root{--ps-page:#fff}")

	s, err := Load(root, "team", "config")
	if err != nil || s.From != "proofstack-styles/team.css" || !strings.Contains(s.CSS, "#101820") {
		t.Fatalf("repo style: %+v %v", s, err)
	}
	s, err = Load(root, "design/print.css", "flag")
	if err != nil || s.Name != "print" || !strings.Contains(s.CSS, "#fff") {
		t.Fatalf("path: %+v %v", s, err)
	}
	if got := strings.Join(Names(root), ","); got != "default,compact,light,team" {
		t.Fatalf("names %s", got)
	}
}

func TestEjectOverridesBuiltin(t *testing.T) {
	root := repo(t)
	p, err := Eject(root, "light", false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	want, _ := BuiltinCSS("light")
	if string(b) != want {
		t.Fatal("eject should copy the built-in as is")
	}
	write(t, p, want+"\nbody{font-size:20px}")
	s, _ := Load(root, "light", "config")
	if s.From != "proofstack-styles/light.css" || !strings.Contains(s.CSS, "font-size:20px") {
		t.Fatalf("the repo's light.css should replace the built-in: %+v", s)
	}
	if _, err := Eject(root, "light", false); err == nil {
		t.Fatal("eject must not overwrite an edited file")
	} else {
		fix(t, err)
	}
	if _, err := Eject(root, "light", true); err != nil {
		t.Fatal(err)
	}

	p, err = Eject(root, Default, false)
	if err != nil {
		t.Fatal(err)
	}
	b, _ = os.ReadFile(p)
	if !strings.Contains(string(b), "--ps-page:") {
		t.Fatal("ejecting the default gives every variable to edit")
	}
}

func TestBadNames(t *testing.T) {
	root := repo(t)
	_, err := Load(root, "neon", "flag")
	if err == nil || !strings.Contains(err.Error(), `"neon"`) {
		t.Fatalf("want a clear error, got %v", err)
	}
	if f := fix(t, err); !strings.Contains(f, "default, compact, light") {
		t.Fatalf("the fix should list the styles: %s", f)
	}
	outside := filepath.Join(t.TempDir(), "outside.css")
	write(t, outside, "body{}")
	write(t, filepath.Join(root, "notes.txt"), "body{}")
	if err := os.Symlink(outside, filepath.Join(root, "link.css")); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, Dir, "sneaky.css")); err != nil {
		t.Fatal(err)
	}
	for _, v := range []string{"https://example.com/a.css", "Bad Name", "missing.css", outside, "/proc/self/environ",
		"../outside.css", "notes.txt", "link.css", "sneaky"} {
		if _, err := Load(root, v, "flag"); err == nil {
			t.Errorf("%q should be refused", v)
		} else {
			fix(t, err)
		}
	}
	write(t, filepath.Join(root, ConfigFile), `{"evidence_style":"neon"}`)
	if _, err := Resolve(root, ""); err == nil {
		t.Fatal("a bad style in the config must fail, not fall back quietly")
	}
}

func TestCheck(t *testing.T) {
	ok := []string{
		":root{--ps-page:#fff}",
		`.x{background:url("data:image/png;base64,AAAA")}`,
		`.x::before{content:"\2192"}`,
		"/* a comment with a \\ in it */ body{}",
	}
	for _, c := range ok {
		if err := Check([]byte(c)); err != nil {
			t.Errorf("%q: %v", c, err)
		}
	}
	bad := []string{
		"body{}</style><script>alert(1)</script>",
		"<!-- x -->",
		"@import 'https://example.com/a.css';",
		".x{background:url(https://example.com/track.png)}",
		`.x{background:url( "//example.com/a.png" )}`,
		`.x{background:image-set("https://example.com/a.png" 1x)}`,
		`.x{background:u\72l(https://example.com/a.png)}`,
		`@\69mport "a.css";`,
		"a{content:\"x\n}b{background:\\75rl(https://example.com/x.png)}/*\"*/",
		"a{content:'x\n}@\\69mport 'https://example.com/a.css';/*'*/",
		"a{content:\"x\r}b{background:\\75rl(https://example.com/x.png)}/*\"*/",
		"body{}\x00",
		"body{color:\xff}",
		strings.Repeat("a", MaxBytes+1),
	}
	for _, c := range bad {
		if err := Check([]byte(c)); err == nil {
			t.Errorf("%.60q should be refused", c)
		} else {
			fix(t, err)
		}
	}
}

func TestUseKeepsOtherKeys(t *testing.T) {
	root := repo(t)
	write(t, filepath.Join(root, ConfigFile), `{"pages_private": true, "evidence_style": "compact"}`)
	if _, err := Use(root, "light"); err != nil {
		t.Fatal(err)
	}
	var v map[string]any
	b, _ := os.ReadFile(filepath.Join(root, ConfigFile))
	if err := json.Unmarshal(b, &v); err != nil {
		t.Fatal(err)
	}
	if v["evidence_style"] != "light" || v["pages_private"] != true {
		t.Fatalf("config %s", b)
	}
	if _, err := Use(root, "neon"); err == nil {
		t.Fatal("use must check the style loads before saving it")
	}
	b2, _ := os.ReadFile(filepath.Join(root, ConfigFile))
	if string(b2) != string(b) {
		t.Fatal("a failed use must not change the config")
	}
}

func TestAddPinsPreset(t *testing.T) {
	css := ":root{--ps-page:#1d1f21;--ps-text:#c5c8c6}\n"
	sum := sha256.Sum256([]byte(css))
	hexSum := hex.EncodeToString(sum[:])
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/night.css":
			w.Write([]byte(css))
		case "/bad.css":
			w.Write([]byte("body{background:url(https://example.com/x.png)}"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	root := repo(t)
	if _, err := Add(root, "night", srv.URL+"/night.css", strings.Repeat("0", 64), false); err == nil {
		t.Fatal("a checksum mismatch must fail")
	} else {
		fix(t, err)
	}
	if _, err := os.Stat(filepath.Join(root, Dir, "night.css")); err == nil {
		t.Fatal("a mismatch must write nothing")
	}
	if _, err := Add(root, "night", srv.URL+"/night.css", "", false); err == nil {
		t.Fatal("a preset needs a checksum")
	}

	p, err := Add(root, "night", srv.URL+"/night.css", hexSum, false)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); string(b) != css {
		t.Fatal("preset not written as downloaded")
	}
	c, err := ReadConfig(root)
	if err != nil || c.Presets["night"].SHA256 != hexSum || c.Presets["night"].Source != srv.URL+"/night.css" {
		t.Fatalf("preset not recorded: %+v %v", c, err)
	}
	if s, _ := Load(root, "night", "config"); s.From != "proofstack-styles/night.css" {
		t.Fatalf("%+v", s)
	}

	badSum := sha256.Sum256([]byte("body{background:url(https://example.com/x.png)}"))
	if _, err := Add(root, "bad", srv.URL+"/bad.css", hex.EncodeToString(badSum[:]), false); err == nil {
		t.Fatal("a preset that loads files from elsewhere must be refused")
	}
	if _, err := Add(root, "light", srv.URL+"/night.css", hexSum, false); err == nil {
		t.Fatal("a preset can't take a built-in's name without --force")
	}
	if _, err := Add(root, "x", "http://example.com/x.css", hexSum, false); err == nil ||
		!strings.Contains(err.Error(), "https") {
		t.Fatalf("plain http off this machine must be refused: %v", err)
	}
}

// The three page templates share one set of variables, and the default
// eject file lists every one of them.
func TestTemplatesShareVariables(t *testing.T) {
	root := regexp.MustCompile(`(?m)^:root\{[^}]*\}`)
	var first string
	for _, f := range []string{"evidence.html", "plan.html", "index.html"} {
		b, err := os.ReadFile(filepath.Join("..", "render", "templates", f))
		if err != nil {
			t.Fatal(err)
		}
		m := root.Find(b)
		if m == nil {
			t.Fatalf("%s has no :root block", f)
		}
		if first == "" {
			first = string(m)
		} else if string(m) != first {
			t.Errorf("%s's :root differs from evidence.html's", f)
		}
		defined := map[string]bool{}
		for _, d := range regexp.MustCompile(`(--ps-[a-z0-9-]+):`).FindAllSubmatch(m, -1) {
			defined[string(d[1])] = true
		}
		for _, u := range regexp.MustCompile(`var\((--ps-[a-z0-9-]+)\)`).FindAllSubmatch(b, -1) {
			if !defined[string(u[1])] {
				t.Errorf("%s uses %s but doesn't define it", f, u[1])
			}
		}
	}
	def, _ := builtinFS.ReadFile("styles/_default.css")
	for _, d := range regexp.MustCompile(`(--ps-[a-z0-9-]+):([^;]+);`).FindAllStringSubmatch(first, -1) {
		if !strings.Contains(string(def), d[1]+": "+d[2]+";") && !strings.Contains(string(def), d[1]+":"+d[2]+";") {
			t.Errorf("_default.css is missing %s: %s", d[1], d[2])
		}
	}
	for _, n := range []string{"light", "compact"} {
		css, _ := BuiltinCSS(n)
		for _, u := range regexp.MustCompile(`(--ps-[a-z0-9-]+)`).FindAllString(css, -1) {
			if !strings.Contains(first, u+":") {
				t.Errorf("%s sets %s, which no page uses", n, u)
			}
		}
	}
}
