package hurl

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/tools"
)

// PinnedVersion is the Hurl version Proofstack runs plans with, the one CI
// installs. A Hurl on the PATH is used even when it differs, with a warning;
// otherwise Proofstack fetches this version, or runs it in a container.
const PinnedVersion = "8.0.1"

// pinnedImage is the official Hurl image for PinnedVersion, by digest.
const pinnedImage = "ghcr.io/orange-opensource/hurl:" + PinnedVersion +
	"@sha256:49a02dc39d7084e5a6e8c57e2d4754ef102e4ee3761a02ef6dc0e305ab1a832d"

// pinnedSHA256 are the SHA-256s of PinnedVersion's release archives, checked
// against the .sha256 files the Hurl project publishes. The fetch itself is
// Envstack's tools fetcher, so both share one checked cache per machine.
var pinnedSHA256 = map[string]string{
	"linux/amd64":  "cac7c4670d69444db120edb21fe06c97ba8c80dcc52279957c8dd18f05fb0c06",
	"linux/arm64":  "bc4732df4754748e9bf296aa3832ec019f798afb399f1279b72ed37b6e04525c",
	"darwin/amd64": "55e95bb7a8d61ae6919eaaf96f260f0836f5b34c1b0f7731e38be803f6984367",
	"darwin/arm64": "b57928e246617df73cb1b2157f31f507dcbde6ae12e828cc53dde0e40e05bbbb",
}

// archiveURL and archivePath override where the archive is and where hurl is
// inside it; empty means the tools fetcher's own Hurl layout. Tests set them.
var archiveURL, archivePath string

// Ways Proofstack finds Hurl, in the order it tries them. PROOFSTACK_HURL_SKIP
// takes a comma-separated list of them to leave out, such as "fetch" on a
// machine that mustn't download, or "path" to test without the local Hurl.
const (
	WayPath      = "path"
	WayFetch     = "fetch"
	WayContainer = "container"
)

// Hurl is a Hurl Proofstack can run: a binary, or the pinned image under
// Docker.
type Hurl struct {
	// Way is how it was found: path, fetch or container.
	Way     string
	Version string
	// Path is the hurl binary, or docker for the container.
	Path string
	// Note is a warning to show once, such as a local Hurl that isn't the
	// pinned version.
	Note string
}

// Command runs Hurl with args. For the container, the working folder and
// every path in paths (the plan folder, the report folder, a variables file)
// are mounted at the same place, so the arguments need no change.
func (h *Hurl) Command(ctx context.Context, paths []string, args ...string) *exec.Cmd {
	if h.Way != WayContainer {
		return exec.CommandContext(ctx, h.Path, args...)
	}
	run := []string{"run", "--rm", "--network", "host"}
	if runtime.GOOS != "windows" {
		run = append(run, "--user", strconv.Itoa(os.Getuid())+":"+strconv.Itoa(os.Getgid()))
	}
	// The working folder too, so relative paths in args resolve the same.
	wd, _ := os.Getwd()
	seen := map[string]bool{}
	var dirs []string
	for _, p := range append([]string{wd}, paths...) {
		if p == "" {
			continue
		}
		abs, err := filepath.Abs(p)
		if err != nil {
			continue
		}
		st, err := os.Stat(abs)
		if err != nil {
			continue // Docker would make a missing folder, owned by root
		}
		if !st.IsDir() {
			abs = filepath.Dir(abs)
		}
		if abs == filepath.Dir(abs) {
			continue // the root can't be mounted over the image's own
		}
		if !seen[abs] {
			seen[abs] = true
			dirs = append(dirs, abs)
		}
	}
	sort.Strings(dirs)
	for _, d := range dirs {
		// --mount, unlike -v, takes paths with a colon; quotes keep commas.
		run = append(run, "--mount", `type=bind,"src=`+d+`","dst=`+d+`"`)
	}
	if wd != "" && seen[wd] {
		run = append(run, "-w", wd)
	}
	run = append(run, pinnedImage)
	return exec.CommandContext(ctx, h.Path, append(run, args...)...)
}

// NoHurlError says no way of running Hurl worked, and why each one didn't.
type NoHurlError struct {
	Tried []string
}

func (e *NoHurlError) Error() string {
	return "no Hurl could run: " + strings.Join(e.Tried, "; ")
}

// Is matches ErrNoHurl and whatever ErrNoHurl matches, such as the
// back end's missing-tool error that conformance skips on.
func (e *NoHurlError) Is(target error) bool {
	return target == ErrNoHurl || errors.Is(ErrNoHurl, target)
}

var (
	findMu   sync.Mutex
	found    *Hurl
	foundKey string
	// A failed lookup is kept for a minute, so serve's Run button doesn't
	// download and pull again on every click.
	failed   error
	failedAt time.Time
	warned   = map[string]bool{}
)

// Find returns a Hurl to run plans with: the one on the PATH, else the
// pinned version fetched into the cache and checked against its pinned
// SHA-256, else the pinned image under Docker. The answer is kept for the
// rest of the process.
func Find(ctx context.Context) (*Hurl, error) {
	skip := os.Getenv("PROOFSTACK_HURL_SKIP")
	key := skip
	for _, v := range []string{"PATH", "PROOFSTACK_CACHE_DIR", "ENVSTACK_CACHE", "XDG_CACHE_HOME", "HOME"} {
		key += "|" + os.Getenv(v)
	}
	findMu.Lock()
	defer findMu.Unlock()
	if foundKey == key {
		if found != nil {
			return found, nil
		}
		if failed != nil && time.Since(failedAt) < time.Minute {
			return nil, failed
		}
	}
	off := map[string]bool{}
	for _, w := range strings.Split(skip, ",") {
		off[strings.TrimSpace(strings.ToLower(w))] = true
	}
	var tried []string
	try := func(way string, f func() (*Hurl, error)) *Hurl {
		if off[way] {
			tried = append(tried, way+": left out by PROOFSTACK_HURL_SKIP")
			return nil
		}
		h, err := f()
		if err != nil {
			tried = append(tried, way+": "+err.Error())
			return nil
		}
		return h
	}
	h := try(WayPath, func() (*Hurl, error) { return onPath(ctx) })
	if h == nil {
		h = try(WayFetch, func() (*Hurl, error) { return fetch(ctx) })
	}
	if h == nil {
		h = try(WayContainer, func() (*Hurl, error) { return container(ctx) })
	}
	if h == nil {
		found, foundKey, failed, failedAt = nil, key, &NoHurlError{Tried: tried}, time.Now()
		return nil, failed
	}
	found, foundKey, failed = h, key, nil
	return h, nil
}

// Warn writes h's note to w, once a process.
func Warn(w io.Writer, h *Hurl) {
	if h == nil || h.Note == "" || w == nil {
		return
	}
	findMu.Lock()
	defer findMu.Unlock()
	if !warned[h.Note] {
		warned[h.Note] = true
		fmt.Fprintf(w, "proofstack: warning: %s\n", h.Note)
	}
}

var versionRE = regexp.MustCompile(`^hurl (\d+\.\d+\.\d+\S*)`)

func version(ctx context.Context, cmd *exec.Cmd) (string, error) {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(out.String())
		if i := strings.IndexByte(msg, '\n'); i >= 0 {
			msg = msg[:i]
		}
		if msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	m := versionRE.FindStringSubmatch(strings.TrimSpace(out.String()))
	if m == nil {
		return "", fmt.Errorf("could not read the version from %q", firstLine(out.String()))
	}
	return m[1], nil
}

func firstLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexByte(s, '\n'); i >= 0 {
		return s[:i]
	}
	return s
}

func onPath(ctx context.Context) (*Hurl, error) {
	bin, err := exec.LookPath("hurl")
	if err != nil {
		return nil, errors.New("hurl is not on PATH")
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	v, err := version(ctx, exec.CommandContext(ctx, bin, "--version"))
	if err != nil {
		return nil, fmt.Errorf("%s does not run: %v", bin, err)
	}
	h := &Hurl{Way: WayPath, Version: v, Path: bin}
	if v != PinnedVersion {
		h.Note = fmt.Sprintf("Hurl on PATH is %s, and Proofstack and CI use %s; results can differ (%s)", v, PinnedVersion, bin)
	}
	return h, nil
}

// cacheDir is PROOFSTACK_CACHE_DIR, else the cache Envstack keeps its tools in.
func cacheDir() (string, error) {
	if d := os.Getenv("PROOFSTACK_CACHE_DIR"); d != "" {
		return d, nil
	}
	return tools.DefaultCache()
}

func fetch(ctx context.Context) (*Hurl, error) {
	plat := runtime.GOOS + "/" + runtime.GOARCH
	if pinnedSHA256[plat] == "" {
		return nil, fmt.Errorf("Hurl %s has no pinned release archive for %s", PinnedVersion, plat)
	}
	root, err := cacheDir()
	if err != nil {
		return nil, fmt.Errorf("no cache folder: %v", err)
	}
	// Path lists no folder, so the fetcher doesn't look for other copies:
	// onPath already did.
	f := &tools.Fetcher{Cache: root, Path: string(os.PathListSeparator)}
	ctx2, cancel := context.WithTimeout(ctx, 3*time.Minute)
	got, err := f.Ensure(ctx2, map[string]*tools.Pin{"hurl": {Version: PinnedVersion, SHA256: pinnedSHA256, URL: archiveURL, Path: archivePath}})
	cancel()
	if err != nil {
		return nil, err
	}
	bin := got[0].Bin
	vctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	v, err := version(vctx, exec.CommandContext(vctx, bin, "--version"))
	if err != nil {
		hint := ""
		if runtime.GOOS == "linux" {
			hint = " (it needs libcurl and libxml2 installed)"
		}
		return nil, fmt.Errorf("the fetched Hurl %s does not run here%s: %v", PinnedVersion, hint, err)
	}
	if v != PinnedVersion {
		return nil, fmt.Errorf("the fetched Hurl says it is %s, not %s", v, PinnedVersion)
	}
	return &Hurl{Way: WayFetch, Version: v, Path: bin}, nil
}

// container runs the pinned image under Docker; the first call may pull it.
func container(ctx context.Context) (*Hurl, error) {
	docker, err := exec.LookPath("docker")
	if err != nil {
		return nil, errors.New("docker is not on PATH")
	}
	h := &Hurl{Way: WayContainer, Version: PinnedVersion, Path: docker}
	vctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	v, err := version(vctx, h.Command(vctx, nil, "--version"))
	if err != nil {
		return nil, fmt.Errorf("the Hurl image %s did not run: %v", pinnedImage, err)
	}
	if v != PinnedVersion {
		return nil, fmt.Errorf("the Hurl image says it is %s, not %s", v, PinnedVersion)
	}
	return h, nil
}
