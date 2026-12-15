// Package style picks the look of Proofstack's pages (plan, evidence and
// index) and lays it over them.
//
// A style is one plain CSS file. The pages keep every color in a --ps-*
// variable, so a style can be a few lines that change variables, or rules of
// its own. The default style is no file at all: a page with no style set is
// exactly the page Proofstack has always written.
//
// Where a style comes from, first match wins:
//
//  1. --style on the command, for one run;
//  2. evidence_style in proofstack.config.json at the repo root, which is
//     committed, so CI, teammates and the Pages publisher all use it;
//  3. PROOFSTACK_STYLE in the environment, an org-wide default (set it as an
//     organization variable in CI);
//  4. the built-in default.
//
// A name is looked up in the repo's proofstack-styles folder first, then
// among the built-in styles, so a file there with a built-in's name replaces
// the built-in. A value with a slash or ending in .css is a file path,
// relative to the repo root.
//
// Pages never fetch anything: a preset from a URL is downloaded once by
// proofstack style add, checked against its SHA-256 and kept in the repo.
package style

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// ConfigFile is the repo's Proofstack settings, at the repo root.
const ConfigFile = "proofstack.config.json"

// Dir is the repo folder for style files: ejected built-ins, downloaded
// presets and styles of your own.
const Dir = "proofstack-styles"

// EnvVar sets a default style for every repo that doesn't set its own.
const EnvVar = "PROOFSTACK_STYLE"

// Default is the built-in look, which adds nothing to a page.
const Default = "default"

// MaxBytes caps a style file. Styles are CSS; anything bigger is a mistake.
const MaxBytes = 256 << 10

//go:embed styles/*.css
var builtinFS embed.FS

// Config is proofstack.config.json. Fields this package doesn't know are
// kept when it writes the file.
type Config struct {
	// EvidenceStyle names the style for the repo's pages.
	EvidenceStyle string `json:"evidence_style,omitempty"`
	// Presets records where each downloaded preset came from, so anyone
	// can check the file in proofstack-styles against it.
	Presets map[string]Preset `json:"presets,omitempty"`
}

// Preset is a downloaded style: its source and the checksum it was pinned to.
type Preset struct {
	Source string `json:"source"`
	SHA256 string `json:"sha256"`
}

// Style is a resolved style, ready to lay over a page.
type Style struct {
	Name string `json:"name"`
	// From says where it came from: "built-in", a path, or "default".
	From string `json:"from"`
	// Set says which setting chose it: "flag", "config", "env" or "default".
	Set string `json:"set"`
	CSS string `json:"-"`
}

// Builtins lists the built-in style names, default first.
func Builtins() []string {
	names := []string{Default}
	ents, _ := fs.ReadDir(builtinFS, "styles")
	for _, e := range ents {
		if n := strings.TrimSuffix(e.Name(), ".css"); validName(n) && n != Default {
			names = append(names, n)
		}
	}
	return names
}

// BuiltinCSS returns a built-in style's CSS. The default style is empty.
func BuiltinCSS(name string) (string, bool) {
	if name == Default {
		return "", true
	}
	if !validName(name) {
		return "", false
	}
	b, err := builtinFS.ReadFile("styles/" + name + ".css")
	if err != nil {
		return "", false
	}
	return string(b), true
}

var nameRE = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

func validName(s string) bool { return nameRE.MatchString(s) }

// FindRoot walks up from start to the folder holding proofstack.config.json,
// stopping at the first folder with .git in it. With neither found it
// returns the folder with .git, or else start itself.
func FindRoot(start string) string {
	abs, err := filepath.Abs(start)
	if err != nil {
		return start
	}
	if fi, err := os.Stat(abs); err == nil && !fi.IsDir() {
		abs = filepath.Dir(abs)
	}
	for d := abs; ; {
		if exists(filepath.Join(d, ConfigFile)) || exists(filepath.Join(d, ".git")) {
			return d
		}
		up := filepath.Dir(d)
		if up == d {
			return abs
		}
		d = up
	}
}

func exists(p string) bool { _, err := os.Stat(p); return err == nil }

// ReadConfig reads root/proofstack.config.json. A missing file is an empty
// config, not an error.
func ReadConfig(root string) (*Config, error) {
	b, err := os.ReadFile(filepath.Join(root, ConfigFile))
	if errors.Is(err, fs.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, err
	}
	var c Config
	if err := json.Unmarshal(b, &c); err != nil {
		return nil, fmt.Errorf("%s: %v", filepath.Join(root, ConfigFile), err)
	}
	return &c, nil
}

// writeConfig sets fields in root/proofstack.config.json, keeping any other
// fields already in the file.
func writeConfig(root string, set func(c *Config)) error {
	path := filepath.Join(root, ConfigFile)
	raw := map[string]json.RawMessage{}
	if b, err := os.ReadFile(path); err == nil {
		if err := json.Unmarshal(b, &raw); err != nil {
			return fmt.Errorf("%s: %v", path, err)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	c, err := ReadConfig(root)
	if err != nil {
		return err
	}
	set(c)
	put := func(key string, v any, empty bool) {
		if empty {
			delete(raw, key)
			return
		}
		b, _ := json.Marshal(v)
		raw[key] = b
	}
	put("evidence_style", c.EvidenceStyle, c.EvidenceStyle == "")
	put("presets", c.Presets, len(c.Presets) == 0)
	b, err := json.MarshalIndent(raw, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(b, '\n'), 0o644)
}

// Resolve picks the style for pages under dir: flag if given, else the
// repo's config, else PROOFSTACK_STYLE, else the default.
func Resolve(dir, flag string) (*Style, error) {
	root := FindRoot(dir)
	if flag != "" {
		return Load(root, flag, "flag")
	}
	c, err := ReadConfig(root)
	if err != nil {
		return nil, err
	}
	if c.EvidenceStyle != "" {
		return Load(root, c.EvidenceStyle, "config")
	}
	if v := strings.TrimSpace(os.Getenv(EnvVar)); v != "" {
		return Load(root, v, "env")
	}
	return Load(root, Default, "default")
}

// Load reads the style a name or path points to, from root's point of view.
func Load(root, value, set string) (*Style, error) {
	value = strings.TrimSpace(value)
	if strings.Contains(value, "://") {
		return nil, &Error{Msg: fmt.Sprintf("style %q is a URL; pages never fetch styles", value),
			Fix: "download it once with proofstack style add URL --sha256 HEX, then use its name"}
	}
	if isPath(value) {
		if filepath.IsAbs(value) || !strings.HasSuffix(value, ".css") {
			return nil, &Error{Msg: fmt.Sprintf("style file %q must be a .css file inside the repo, given relative to its root", value),
				Fix: "put the file in the repo, such as proofstack-styles/NAME.css, and give its path from the repo's root"}
		}
		p := filepath.Join(root, value)
		css, err := readCSS(root, p)
		if err != nil {
			return nil, err
		}
		return &Style{Name: strings.TrimSuffix(filepath.Base(p), ".css"), From: value, Set: set, CSS: css}, nil
	}
	if !validName(value) {
		return nil, &Error{Msg: fmt.Sprintf("style %q isn't a style name or a .css file", value),
			Fix: "use one of: " + strings.Join(Names(root), ", ") + ", or a path to a .css file"}
	}
	if p := filepath.Join(root, Dir, value+".css"); exists(p) {
		css, err := readCSS(root, p)
		if err != nil {
			return nil, err
		}
		return &Style{Name: value, From: filepath.ToSlash(filepath.Join(Dir, value+".css")), Set: set, CSS: css}, nil
	}
	if css, ok := BuiltinCSS(value); ok {
		from := "built-in"
		if value == Default {
			from = "default"
		}
		return &Style{Name: value, From: from, Set: set, CSS: css}, nil
	}
	return nil, &Error{Msg: fmt.Sprintf("there is no style called %q", value),
		Fix: "use one of: " + strings.Join(Names(root), ", ") + "; or add one with proofstack style add"}
}

func isPath(v string) bool {
	return strings.ContainsAny(v, `/\`) || strings.HasSuffix(v, ".css")
}

// Names lists every style a repo can use: built-ins, then its own files.
func Names(root string) []string {
	seen := map[string]bool{}
	var out []string
	for _, n := range Builtins() {
		seen[n] = true
		out = append(out, n)
	}
	for _, n := range RepoStyles(root) {
		if !seen[n] {
			out = append(out, n)
		}
	}
	return out
}

// RepoStyles lists the styles in root/proofstack-styles.
func RepoStyles(root string) []string {
	ents, err := os.ReadDir(filepath.Join(root, Dir))
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range ents {
		n := e.Name()
		if !e.IsDir() && strings.HasSuffix(n, ".css") && validName(strings.TrimSuffix(n, ".css")) {
			out = append(out, strings.TrimSuffix(n, ".css"))
		}
	}
	sort.Strings(out)
	return out
}

// readCSS reads a style file, which must sit inside root once symlinks are
// followed, so a style setting can't pull another file into a page.
func readCSS(root, p string) (string, error) {
	real, err := filepath.EvalSymlinks(p)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", &Error{Msg: fmt.Sprintf("style file %s doesn't exist", p),
				Fix: "check the path, or run proofstack style list"}
		}
		return "", err
	}
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", err
	}
	if rel, err := filepath.Rel(realRoot, real); err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", &Error{Msg: fmt.Sprintf("style file %s is outside the repo", p),
			Fix: "copy the style into the repo, such as proofstack-styles/NAME.css"}
	}
	if fi, err := os.Stat(real); err == nil && !fi.Mode().IsRegular() {
		return "", &Error{Msg: fmt.Sprintf("style file %s isn't a regular file", p), Fix: "point at a .css file"}
	}
	f, err := os.Open(real)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return "", &Error{Msg: fmt.Sprintf("style file %s doesn't exist", p),
				Fix: "check the path, or run proofstack style list"}
		}
		return "", err
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, MaxBytes+1))
	if err != nil {
		return "", err
	}
	if err := Check(b); err != nil {
		return "", fmt.Errorf("%s: %w", p, err)
	}
	return string(b), nil
}

// Error is a problem with a style, with what to do about it.
type Error struct{ Msg, Fix string }

func (e *Error) Error() string { return e.Msg }

var (
	importRE = regexp.MustCompile(`(?i)@import`)
	urlRE    = regexp.MustCompile(`(?i)url\(\s*['"]?\s*([^'")\s]*)`)
	closeRE  = regexp.MustCompile(`(?i)</|<!--|-->`)

	imageSetRE = regexp.MustCompile(`(?i)image-set\s*\(`)
)

// escapedOutsideStrings reports a backslash outside quoted strings and
// comments, where CSS would read it as an escape in a name (u\72l( is url().
func escapedOutsideStrings(css []byte) bool {
	var quote byte
	for i := 0; i < len(css); i++ {
		c := css[i]
		switch {
		case quote != 0:
			// A raw newline ends a CSS string (as a bad string), so what
			// follows is CSS again, whatever the quotes seem to say.
			if c == '\\' {
				i++
			} else if c == quote || c == '\n' || c == '\r' || c == '\f' {
				quote = 0
			}
		case c == '"' || c == '\'':
			quote = c
		case c == '/' && i+1 < len(css) && css[i+1] == '*':
			end := bytes.Index(css[i+2:], []byte("*/"))
			if end < 0 {
				return false
			}
			i += end + 3
		case c == '\\':
			return true
		}
	}
	return false
}

// Check refuses CSS that would break the page's promises: a style can't
// close the <style> tag it sits in, and can't load anything from elsewhere
// (pages are self-contained and work offline), so @import is out and url()
// may only hold a data: URI.
func Check(css []byte) error {
	if len(css) > MaxBytes {
		return &Error{Msg: fmt.Sprintf("the style is over %d KB", MaxBytes>>10), Fix: "styles are CSS; trim it down"}
	}
	if !utf8.Valid(css) || bytes.IndexByte(css, 0) >= 0 {
		return &Error{Msg: "the style isn't plain UTF-8 text", Fix: "a style is a CSS file; check it's the file you meant"}
	}
	if closeRE.Match(css) {
		return &Error{Msg: "the style holds </ or an HTML comment, which could break out of the page's <style> tag",
			Fix: "remove it; a style is plain CSS"}
	}
	if importRE.Match(css) {
		return &Error{Msg: "the style uses @import; pages don't load files from elsewhere",
			Fix: "paste the imported CSS into the style instead"}
	}
	if imageSetRE.Match(css) {
		return &Error{Msg: "the style uses image-set(), which can load files from elsewhere",
			Fix: "use url() with a data: URI instead"}
	}
	if escapedOutsideStrings(css) {
		return &Error{Msg: "the style has a \\ escape outside a quoted string, which can hide url() or @import",
			Fix: "write the names out plainly; escapes are fine inside quotes, such as content: \"\\2192\""}
	}
	for _, m := range urlRE.FindAllSubmatch(css, -1) {
		if !bytes.HasPrefix(bytes.ToLower(m[1]), []byte("data:")) {
			return &Error{Msg: fmt.Sprintf("the style loads %q; pages don't load files from elsewhere", m[1]),
				Fix: "put the file in as a data: URI instead"}
		}
	}
	return nil
}

var blockRE = regexp.MustCompile(`(?s)<style id="proofstack-style"[^>]*>.*?</style>\n?`)

// Apply lays a style over a rendered page, replacing any style laid over it
// before. The default style takes any laid style away and adds nothing.
func Apply(page []byte, s *Style) []byte {
	page = blockRE.ReplaceAll(page, nil)
	if s == nil || s.CSS == "" {
		return page
	}
	i := bytes.Index(page, []byte("</head>"))
	if i < 0 {
		return page
	}
	block := fmt.Sprintf("<style id=\"proofstack-style\" data-style=\"%s\">\n%s\n</style>\n",
		html.EscapeString(s.Name), strings.TrimRight(s.CSS, "\n"))
	out := make([]byte, 0, len(page)+len(block))
	out = append(out, page[:i]...)
	out = append(out, block...)
	return append(out, page[i:]...)
}

// Applied names the style laid over a page, or "default".
func Applied(page []byte) string {
	m := regexp.MustCompile(`<style id="proofstack-style" data-style="([^"]*)"`).FindSubmatch(page)
	if m == nil {
		return Default
	}
	return html.UnescapeString(string(m[1]))
}

// Use sets the repo's style after checking it loads.
func Use(root, value string) (*Style, error) {
	s, err := Load(root, value, "config")
	if err != nil {
		return nil, err
	}
	if err := writeConfig(root, func(c *Config) {
		c.EvidenceStyle = value
	}); err != nil {
		return nil, err
	}
	return s, nil
}

// Eject copies a style into root/proofstack-styles/NAME.css to edit there.
// It won't replace a file unless force is set. It returns the path written.
func Eject(root, name string, force bool) (string, error) {
	css, ok := BuiltinCSS(name)
	if !ok {
		return "", &Error{Msg: fmt.Sprintf("there is no built-in style called %q", name),
			Fix: "use one of: " + strings.Join(Builtins(), ", ")}
	}
	if name == Default {
		b, _ := builtinFS.ReadFile("styles/_default.css")
		css = string(b)
	}
	p := filepath.Join(root, Dir, name+".css")
	if exists(p) && !force {
		return "", &Error{Msg: p + " already exists", Fix: "edit it, or pass --force to start again from the built-in"}
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	return p, os.WriteFile(p, []byte(css), 0o644)
}

// Add downloads a preset into root/proofstack-styles/NAME.css, checks it
// against sum (SHA-256, hex) and records its source in the config. source
// is an https URL (http only to this machine) or a local file. Nothing is
// written unless the checksum matches and the CSS passes Check.
func Add(root, name, source, sum string, force bool) (string, error) {
	if !validName(name) {
		return "", &Error{Msg: fmt.Sprintf("%q can't be a style name", name),
			Fix: "use lowercase letters, digits, - and _, such as team-print"}
	}
	if _, ok := BuiltinCSS(name); ok && !force {
		return "", &Error{Msg: fmt.Sprintf("%q is a built-in style's name", name),
			Fix: "pick another --name, or pass --force to replace the built-in in this repo"}
	}
	sum = strings.ToLower(strings.TrimSpace(sum))
	if len(sum) != 64 || strings.Trim(sum, "0123456789abcdef") != "" {
		return "", &Error{Msg: "a preset needs its SHA-256 to pin it",
			Fix: "pass --sha256 with the 64 hex digits the preset's author gives, or sha256sum of a file you trust"}
	}
	p := filepath.Join(root, Dir, name+".css")
	if exists(p) && !force {
		return "", &Error{Msg: p + " already exists", Fix: "pick another --name, or pass --force to replace it"}
	}
	b, err := fetch(source)
	if err != nil {
		return "", err
	}
	got := sha256.Sum256(b)
	if hex.EncodeToString(got[:]) != sum {
		return "", &Error{Msg: fmt.Sprintf("the preset's SHA-256 is %x, not %s", got, sum),
			Fix: "check the URL and the checksum; nothing was written"}
	}
	if err := Check(b); err != nil {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(p, b, 0o644); err != nil {
		return "", err
	}
	return p, writeConfig(root, func(c *Config) {
		if c.Presets == nil {
			c.Presets = map[string]Preset{}
		}
		c.Presets[name] = Preset{Source: source, SHA256: sum}
	})
}

func fetch(source string) ([]byte, error) {
	if !strings.Contains(source, "://") {
		b, err := os.ReadFile(source)
		if err != nil {
			return nil, &Error{Msg: err.Error(), Fix: "give an https URL or a file that exists"}
		}
		return b, nil
	}
	u, err := url.Parse(source)
	if err != nil {
		return nil, &Error{Msg: err.Error(), Fix: "give an https URL"}
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && loopback(u.Hostname())) {
		return nil, &Error{Msg: "presets download over https only", Fix: "use the https URL"}
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(source)
	if err != nil {
		return nil, &Error{Msg: err.Error(), Fix: "check the URL and your connection"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, &Error{Msg: fmt.Sprintf("%s answered %s", source, resp.Status), Fix: "check the URL"}
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, MaxBytes+1))
	if err != nil {
		return nil, err
	}
	if len(b) > MaxBytes {
		return nil, &Error{Msg: fmt.Sprintf("the preset is over %d KB", MaxBytes>>10), Fix: "styles are CSS; check the URL"}
	}
	return b, nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
