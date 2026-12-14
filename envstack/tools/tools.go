// Package tools fetches the command-line tools a stack file pins, such as
// Hurl, checks each download against its pinned checksum and keeps it in
// a cache shared by every repo on the machine.
package tools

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
	"strings"
	"time"
)

// Pin is one tool as the stack file pins it.
type Pin struct {
	Version string `json:"version"`
	// SHA256 is the download's checksum for each platform, keyed os/arch
	// as Go names them, like linux/amd64.
	SHA256 map[string]string `json:"sha256"`
	// URL and Path are where the download is and where the program is
	// inside it. Known tools, like hurl, fill them in. Both may use
	// {version}, {os}, {arch} and, for known tools, {target}.
	URL  string `json:"url,omitempty"`
	Path string `json:"path,omitempty"`
}

// known are tools whose download URL and layout Envstack already knows,
// so a stack file only pins the version and checksums.
var known = map[string]struct {
	url, path string
	targets   map[string]string
}{
	"hurl": {
		url:  "https://github.com/Orange-OpenSource/hurl/releases/download/{version}/hurl-{version}-{target}.tar.gz",
		path: "hurl-{version}-{target}/bin/hurl",
		targets: map[string]string{
			"linux/amd64":  "x86_64-unknown-linux-gnu",
			"linux/arm64":  "aarch64-unknown-linux-gnu",
			"darwin/amd64": "x86_64-apple-darwin",
			"darwin/arm64": "aarch64-apple-darwin",
		},
	},
}

// Tool is a pinned tool ready to run.
type Tool struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	// Bin is the program; Dir is the folder that goes first on PATH.
	Bin string `json:"bin"`
	Dir string `json:"dir"`
	// Fetched is true when this call downloaded it, false when it came
	// from the cache.
	Fetched bool `json:"fetched"`
	// OnPath is a different version found on the PATH, which the pinned
	// one is used in place of. Empty when there is none.
	OnPath *Found `json:"on_path,omitempty"`
}

// Found is a copy of the tool already on the PATH.
type Found struct {
	Path    string `json:"path"`
	Version string `json:"version"`
}

// Error is a tool that couldn't be made ready, with how to fix it.
type Error struct {
	Tool, Msg, Fix string
}

func (e *Error) Error() string { return e.Tool + ": " + e.Msg }

// Fetcher fetches and caches pinned tools.
type Fetcher struct {
	Cache    string // the shared cache folder
	Platform string // os/arch; the running one when empty
	Client   *http.Client
	Path     string // the PATH to look for other copies on
}

// DefaultCache is ENVSTACK_CACHE, or envstack under the user's cache folder.
func DefaultCache() (string, error) {
	if c := os.Getenv("ENVSTACK_CACHE"); c != "" {
		return c, nil
	}
	d, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(d, "envstack"), nil
}

// Ensure makes every pinned tool ready, fetching what the cache lacks,
// and returns them sorted by name.
func (f *Fetcher) Ensure(ctx context.Context, pins map[string]*Pin) ([]*Tool, error) {
	names := make([]string, 0, len(pins))
	for n := range pins {
		names = append(names, n)
	}
	sort.Strings(names)
	out := make([]*Tool, 0, len(names))
	for _, n := range names {
		t, err := f.ensure(ctx, n, pins[n])
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (f *Fetcher) platform() string {
	if f.Platform != "" {
		return f.Platform
	}
	return runtime.GOOS + "/" + runtime.GOARCH
}

func (f *Fetcher) ensure(ctx context.Context, name string, p *Pin) (*Tool, error) {
	plat := f.platform()
	sum := strings.ToLower(p.SHA256[plat])
	if sum == "" {
		return nil, &Error{name, "no sha256 pinned for " + plat,
			fmt.Sprintf("add tools.%s.sha256.%s to the stack file: the sha256sum of the %s %s download for this platform", name, plat, name, p.Version)}
	}
	url, path, err := resolve(name, p, plat)
	if err != nil {
		return nil, err
	}
	dir := filepath.Join(f.Cache, "tools", name, p.Version, strings.ReplaceAll(plat, "/", "-")+"-"+sum[:12])
	t := &Tool{Name: name, Version: p.Version, Dir: filepath.Join(dir, "bin"), Bin: filepath.Join(dir, "bin", exeName(name, plat))}
	if _, err := os.Stat(filepath.Join(dir, ".ok")); err != nil {
		if err := f.fetch(ctx, name, url, path, sum, dir, t.Bin); err != nil {
			return nil, err
		}
		t.Fetched = true
	}
	t.OnPath = f.other(ctx, name, p.Version, t.Bin)
	return t, nil
}

func resolve(name string, p *Pin, plat string) (url, path string, err error) {
	url, path = p.URL, p.Path
	k, isKnown := known[name]
	target := ""
	if isKnown {
		if url == "" {
			url = k.url
		}
		if path == "" {
			path = k.path
		}
		target = k.targets[plat]
	}
	if url == "" {
		return "", "", &Error{name, "no download URL", fmt.Sprintf("Envstack doesn't know where %s comes from; set tools.%s.url (and path, if it's an archive)", name, name)}
	}
	if strings.Contains(url+path, "{target}") && target == "" {
		return "", "", &Error{name, "no download for " + plat, fmt.Sprintf("set tools.%s.url to a download for %s", name, plat)}
	}
	os, arch, _ := strings.Cut(plat, "/")
	r := strings.NewReplacer("{version}", p.Version, "{os}", os, "{arch}", arch, "{target}", target)
	return r.Replace(url), r.Replace(path), nil
}

func exeName(name, plat string) string {
	if strings.HasPrefix(plat, "windows/") {
		return name + ".exe"
	}
	return name
}

// fetch downloads url, checks it and puts the program at bin, then marks
// the folder done. A failed fetch leaves no partial folder behind.
func (f *Fetcher) fetch(ctx context.Context, name, url, path, sum, dir, bin string) error {
	client := f.Client
	if client == nil {
		client = &http.Client{Timeout: 5 * time.Minute}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return &Error{name, err.Error(), "check tools." + name + ".url"}
	}
	resp, err := client.Do(req)
	if err != nil {
		return &Error{name, "download failed: " + err.Error(), "check the network and proxy, then run envstack tools again"}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return &Error{name, fmt.Sprintf("download got HTTP %d from %s", resp.StatusCode, url), "check tools." + name + ".version and url"}
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 512<<20))
	if err != nil {
		return &Error{name, "download failed: " + err.Error(), "run envstack tools again"}
	}
	h := sha256.Sum256(body)
	if got := hex.EncodeToString(h[:]); got != sum {
		return &Error{name, fmt.Sprintf("checksum mismatch: pinned %s, downloaded %s", sum, got),
			"make sure the pin is the sha256sum of the release download; if the release changed, check it before updating the pin"}
	}
	prog, err := extract(url, path, body)
	if err != nil {
		return &Error{name, err.Error(), "check tools." + name + ".path against the archive's contents"}
	}
	if err := os.MkdirAll(filepath.Dir(dir), 0o755); err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(filepath.Dir(dir), ".fetch-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	if err := os.MkdirAll(filepath.Join(tmp, "bin"), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, "bin", filepath.Base(bin)), prog, 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(filepath.Join(tmp, ".ok"), []byte(url+"\n"+sum+"\n"), 0o644); err != nil {
		return err
	}
	// Another envstack may have finished the same fetch meanwhile; its
	// folder may be in use, so keep it and drop this copy.
	if _, err := os.Stat(filepath.Join(dir, ".ok")); err == nil {
		return nil
	}
	_ = os.RemoveAll(dir) // a folder with no .ok is left from a crash
	if err := os.Rename(tmp, dir); err != nil {
		// Another envstack may have finished the same fetch first.
		if _, serr := os.Stat(filepath.Join(dir, ".ok")); serr == nil {
			return nil
		}
		return err
	}
	return nil
}

// extract returns the program at path inside the download, or the whole
// download when it isn't an archive.
func extract(url, path string, body []byte) ([]byte, error) {
	switch {
	case strings.HasSuffix(url, ".tar.gz"), strings.HasSuffix(url, ".tgz"):
		zr, err := gzip.NewReader(bytes.NewReader(body))
		if err != nil {
			return nil, err
		}
		tr := tar.NewReader(zr)
		for {
			h, err := tr.Next()
			if errors.Is(err, io.EOF) {
				return nil, fmt.Errorf("%s isn't in the archive", path)
			}
			if err != nil {
				return nil, err
			}
			if h.Typeflag == tar.TypeReg && strings.TrimPrefix(h.Name, "./") == path {
				return io.ReadAll(io.LimitReader(tr, 512<<20))
			}
		}
	case strings.HasSuffix(url, ".zip"):
		zr, err := zip.NewReader(bytes.NewReader(body), int64(len(body)))
		if err != nil {
			return nil, err
		}
		for _, f := range zr.File {
			if f.Name == path {
				rc, err := f.Open()
				if err != nil {
					return nil, err
				}
				defer rc.Close()
				return io.ReadAll(io.LimitReader(rc, 512<<20))
			}
		}
		return nil, fmt.Errorf("%s isn't in the archive", path)
	}
	return body, nil
}

var reVersion = regexp.MustCompile(`\d+\.\d+(\.\d+)?`)

// other finds a copy of name on the PATH that isn't the pinned one and
// reports it when its version differs from the pin.
func (f *Fetcher) other(ctx context.Context, name, version, pinned string) *Found {
	path := f.Path
	if path == "" {
		path = os.Getenv("PATH")
	}
	for _, d := range filepath.SplitList(path) {
		if d == "" {
			continue
		}
		c := filepath.Join(d, name)
		st, err := os.Stat(c)
		if err != nil || st.IsDir() || st.Mode()&0o111 == 0 || c == pinned {
			continue
		}
		cctx, cancel := context.WithTimeout(ctx, 10*time.Second)
		out, _ := exec.CommandContext(cctx, c, "--version").CombinedOutput()
		cancel()
		v := reVersion.FindString(string(out))
		if v == strings.TrimPrefix(version, "v") {
			return nil
		}
		if v == "" {
			v = "unknown"
		}
		return &Found{Path: c, Version: v}
	}
	return nil
}
