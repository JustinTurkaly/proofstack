package hurl

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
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
)

// PinnedVersion is the Hurl version Proofstack runs plans with, the one CI
// installs. A Hurl on the PATH is used even when it differs, with a warning;
// otherwise Proofstack fetches this version, or runs it in a container.
const PinnedVersion = "8.0.1"

// pinnedImage is the official Hurl image for PinnedVersion, by digest.
const pinnedImage = "ghcr.io/orange-opensource/hurl:" + PinnedVersion +
	"@sha256:49a02dc39d7084e5a6e8c57e2d4754ef102e4ee3761a02ef6dc0e305ab1a832d"

type archive struct{ name, sha256 string }

// pinnedArchives are the release archives of PinnedVersion with their
// SHA-256, checked against the .sha256 files the Hurl project publishes.
var pinnedArchives = map[string]archive{
	"linux/amd64":   {"hurl-8.0.1-x86_64-unknown-linux-gnu.tar.gz", "cac7c4670d69444db120edb21fe06c97ba8c80dcc52279957c8dd18f05fb0c06"},
	"linux/arm64":   {"hurl-8.0.1-aarch64-unknown-linux-gnu.tar.gz", "bc4732df4754748e9bf296aa3832ec019f798afb399f1279b72ed37b6e04525c"},
	"darwin/amd64":  {"hurl-8.0.1-x86_64-apple-darwin.tar.gz", "55e95bb7a8d61ae6919eaaf96f260f0836f5b34c1b0f7731e38be803f6984367"},
	"darwin/arm64":  {"hurl-8.0.1-aarch64-apple-darwin.tar.gz", "b57928e246617df73cb1b2157f31f507dcbde6ae12e828cc53dde0e40e05bbbb"},
	"windows/amd64": {"hurl-8.0.1-x86_64-pc-windows-msvc.zip", "2bb8c64ea3dbde464b92432cedd48aaa0fafdff4a39cb9c05c271c306bc8f124"},
}

// releaseURL is where the archives are fetched from; tests point it at a
// local server.
var releaseURL = "https://github.com/Orange-OpenSource/hurl/releases/download/" + PinnedVersion + "/"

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

// versionRE finds Hurl's version line anywhere in its output, since Docker
// can print pull progress before it.
var versionRE = regexp.MustCompile(`(?m)^hurl (\d+\.\d+\.\d+\S*)`)

func version(ctx context.Context, cmd *exec.Cmd) (string, error) {
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err := cmd.Run()
	if err != nil {
		// The last line says why: Docker's pull error, say, after its progress.
		if msg := lastLine(out.String()); msg != "" {
			return "", fmt.Errorf("%v: %s", err, msg)
		}
		return "", err
	}
	m := versionRE.FindStringSubmatch(out.String())
	if m == nil {
		return "", fmt.Errorf("could not read the version from %q", lastLine(out.String()))
	}
	return m[1], nil
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.LastIndexByte(s, '\n'); i >= 0 {
		return strings.TrimSpace(s[i+1:])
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

// cacheDir is PROOFSTACK_CACHE_DIR/hurl, else proofstack/hurl in the
// user's cache folder. Proofstack keeps its own cache: it doesn't import
// Envstack.
func cacheDir() (string, error) {
	if d := os.Getenv("PROOFSTACK_CACHE_DIR"); d != "" {
		return filepath.Join(d, "hurl"), nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "proofstack", "hurl"), nil
}

func fetch(ctx context.Context) (*Hurl, error) {
	plat := runtime.GOOS + "/" + runtime.GOARCH
	a, ok := pinnedArchives[plat]
	if !ok {
		return nil, fmt.Errorf("Hurl %s has no pinned release archive for %s", PinnedVersion, plat)
	}
	root, err := cacheDir()
	if err != nil {
		return nil, fmt.Errorf("no cache folder: %v", err)
	}
	dir := filepath.Join(root, PinnedVersion+"-"+runtime.GOOS+"-"+runtime.GOARCH)
	exe := "hurl"
	if runtime.GOOS == "windows" {
		exe = "hurl.exe"
	}
	bin := filepath.Join(dir, exe)
	// A cached copy carries the archive's checksum, written only after the
	// archive was checked and unpacked.
	if b, err := os.ReadFile(filepath.Join(dir, ".sha256")); err != nil || strings.TrimSpace(string(b)) != a.sha256 {
		if err := download(ctx, a, root, dir); err != nil {
			return nil, err
		}
	}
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

// maxArchive caps a download; the real archives are under 10 MB.
const maxArchive = 64 << 20

// download fetches a, checks its SHA-256 before unpacking anything, and
// moves the unpacked folder into place whole, so a failed or refused
// download leaves nothing behind.
func download(ctx context.Context, a archive, root, dir string) error {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, releaseURL+a.name, nil)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("download of %s failed: %v", a.name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download of %s got HTTP %d", a.name, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxArchive+1))
	if err != nil {
		return fmt.Errorf("download of %s failed: %v", a.name, err)
	}
	if len(body) > maxArchive {
		return fmt.Errorf("%s is over %d MB", a.name, maxArchive>>20)
	}
	sum := sha256.Sum256(body)
	if got := hex.EncodeToString(sum[:]); got != a.sha256 {
		return fmt.Errorf("%s has SHA-256 %s, not the pinned %s", a.name, got, a.sha256)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(root, ".fetch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if strings.HasSuffix(a.name, ".zip") {
		err = unzip(body, tmp)
	} else {
		err = untar(body, tmp)
	}
	if err != nil {
		return fmt.Errorf("unpacking %s: %v", a.name, err)
	}
	if err := os.WriteFile(filepath.Join(tmp, ".sha256"), []byte(a.sha256+"\n"), 0o644); err != nil {
		return err
	}
	_ = os.RemoveAll(dir) // a folder left from an older or broken fetch
	if err := os.Rename(tmp, dir); err != nil {
		// Another run may have finished the same fetch first.
		if b, rerr := os.ReadFile(filepath.Join(dir, ".sha256")); rerr == nil && strings.TrimSpace(string(b)) == a.sha256 {
			return nil
		}
		return err
	}
	return nil
}

// untar writes the archive's bin/hurl to dst/hurl, and nothing else.
func untar(body []byte, dst string) error {
	zr, err := gzip.NewReader(bytes.NewReader(body))
	if err != nil {
		return err
	}
	tr := tar.NewReader(zr)
	for {
		h, err := tr.Next()
		if errors.Is(err, io.EOF) {
			return errors.New("bin/hurl isn't in the archive")
		}
		if err != nil {
			return err
		}
		if h.Typeflag == tar.TypeReg && strings.HasSuffix(h.Name, "/bin/hurl") {
			return writeFile(filepath.Join(dst, "hurl"), tr, 0o755)
		}
	}
}

// unzip writes the archive's top-level .exe and .dll files to dst; the
// Windows build ships hurl.exe beside the DLLs it needs.
func unzip(body []byte, dst string) error {
	zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
	if err != nil {
		return err
	}
	n := 0
	for _, f := range zr.File {
		name := filepath.Base(f.Name)
		ext := strings.ToLower(filepath.Ext(name))
		if f.FileInfo().IsDir() || (ext != ".exe" && ext != ".dll") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		err = writeFile(filepath.Join(dst, name), rc, 0o755)
		rc.Close()
		if err != nil {
			return err
		}
		n++
	}
	if _, err := os.Stat(filepath.Join(dst, "hurl.exe")); err != nil || n == 0 {
		return errors.New("hurl.exe isn't in the archive")
	}
	return nil
}

func writeFile(path string, r io.Reader, mode os.FileMode) error {
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, io.LimitReader(r, maxArchive)); err != nil {
		f.Close()
		return err
	}
	return f.Close()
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
	// Pull first, on its own, so a run never mixes pull progress into
	// Hurl's output.
	if exec.CommandContext(vctx, docker, "image", "inspect", pinnedImage).Run() != nil {
		pull := exec.CommandContext(vctx, docker, "pull", "--quiet", pinnedImage)
		if out, err := pull.CombinedOutput(); err != nil {
			return nil, fmt.Errorf("docker could not pull %s: %v: %s", pinnedImage, err, lastLine(string(out)))
		}
	}
	v, err := version(vctx, h.Command(vctx, nil, "--version"))
	if err != nil {
		return nil, fmt.Errorf("the Hurl image %s did not run: %v", pinnedImage, err)
	}
	if v != PinnedVersion {
		return nil, fmt.Errorf("the Hurl image says it is %s, not %s", v, PinnedVersion)
	}
	return h, nil
}
