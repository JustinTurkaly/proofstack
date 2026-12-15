package hurl

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/core/backend"
)

const fakeHurl = "#!/bin/sh\necho 'hurl 8.0.1 (fake)'\n"

func fakeArchive(t *testing.T, script string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	for _, f := range []struct{ name, body string }{{"hurl-x/bin/hurlfmt", "nope"}, {"hurl-x/bin/hurl", script}} {
		if err := tw.WriteHeader(&tar.Header{Name: f.name, Mode: 0o755, Size: int64(len(f.body)), Typeflag: tar.TypeReg}); err != nil {
			t.Fatal(err)
		}
		tw.Write([]byte(f.body))
	}
	tw.Close()
	zw.Close()
	return buf.Bytes()
}

// pin points the fetch at a local server holding body, pinned with sum.
func pin(t *testing.T, body []byte, sum string) *int {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake Hurl is a shell script")
	}
	hits := new(int)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	oldURL, oldArch := releaseURL, pinnedArchives
	t.Cleanup(func() { releaseURL, pinnedArchives = oldURL, oldArch; found = nil })
	releaseURL = srv.URL + "/"
	pinnedArchives = map[string]archive{runtime.GOOS + "/" + runtime.GOARCH: {"hurl-test.tar.gz", sum}}
	t.Setenv("PROOFSTACK_CACHE_DIR", t.TempDir())
	t.Setenv("PROOFSTACK_HURL_SKIP", "path,container")
	found = nil
	return hits
}

func sum(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

func TestFetchChecksAndCaches(t *testing.T) {
	body := fakeArchive(t, fakeHurl)
	hits := pin(t, body, sum(body))
	h, err := Find(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if h.Way != WayFetch || h.Version != PinnedVersion || h.Note != "" {
		t.Fatalf("got %+v", h)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(h.Path), "hurlfmt")); err == nil {
		t.Error("unpacked more than hurl")
	}
	found = nil // a new process: the cached copy is used, not fetched again
	if _, err := Find(context.Background()); err != nil {
		t.Fatal(err)
	}
	if *hits != 1 {
		t.Errorf("downloaded %d times, want 1", *hits)
	}
}

func TestFetchRefusesWrongChecksum(t *testing.T) {
	body := fakeArchive(t, fakeHurl)
	pin(t, body, strings.Repeat("0", 64))
	_, err := Find(context.Background())
	var nh *NoHurlError
	if !errors.As(err, &nh) || !errors.Is(err, ErrNoHurl) {
		t.Fatalf("err = %v, want a NoHurlError", err)
	}
	msg := err.Error()
	for _, want := range []string{"path: left out by PROOFSTACK_HURL_SKIP", "fetch: hurl-test.tar.gz has SHA-256 " + sum(body), "not the pinned", "container: left out"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message %q lacks %q", msg, want)
		}
	}
	matches, _ := filepath.Glob(filepath.Join(os.Getenv("PROOFSTACK_CACHE_DIR"), "hurl", "*", "hurl"))
	if len(matches) != 0 {
		t.Errorf("a refused archive was unpacked: %v", matches)
	}
}

func TestPathVersionWarns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("the fake Hurl is a shell script")
	}
	bin := t.TempDir()
	os.WriteFile(filepath.Join(bin, "hurl"), []byte("#!/bin/sh\necho 'hurl 7.1.0 (old)'\n"), 0o755)
	t.Setenv("PATH", bin)
	t.Setenv("PROOFSTACK_HURL_SKIP", "")
	found = nil
	t.Cleanup(func() { found = nil })
	h, err := Find(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if h.Way != WayPath || !strings.Contains(h.Note, "7.1.0") || !strings.Contains(h.Note, PinnedVersion) {
		t.Fatalf("got %+v", h)
	}
	var w bytes.Buffer
	Warn(&w, h)
	Warn(&w, h)
	if strings.Count(w.String(), "warning:") != 1 {
		t.Errorf("warned %q, want once", w.String())
	}
}

func TestNoHurlIsAMissingTool(t *testing.T) {
	if !errors.Is(&NoHurlError{}, backend.ErrToolMissing) {
		t.Error("NoHurlError should match backend.ErrToolMissing, which conformance skips on")
	}
}

func TestContainerMountsPaths(t *testing.T) {
	plan, tmp := t.TempDir(), t.TempDir()
	vars := filepath.Join(plan, "vars.env")
	os.WriteFile(vars, nil, 0o644)
	h := &Hurl{Way: WayContainer, Path: "docker"}
	gone := filepath.Join(tmp, "not-there")
	args := strings.Join(h.Command(context.Background(), []string{plan, tmp, vars, "", gone, "/"}, "--test", "x.hurl").Args, " ")
	mount := func(d string) string { return `--mount type=bind,"src=` + d + `","dst=` + d + `"` }
	for _, want := range []string{"run --rm --network host", mount(plan), mount(tmp), pinnedImage + " --test x.hurl"} {
		if !strings.Contains(args, want) {
			t.Errorf("%q lacks %q", args, want)
		}
	}
	if strings.Count(args, mount(plan)) != 1 {
		t.Errorf("the plan folder is mounted twice: %q", args)
	}
	for _, bad := range []string{gone, `"src=/"`} {
		if strings.Contains(args, bad) {
			t.Errorf("%q mounts %s", args, bad)
		}
	}
}

func TestVersionAfterPullNoise(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses sh")
	}
	cmd := exec.Command("sh", "-c", "echo \"Unable to find image 'hurl' locally\"; echo 'abc: Pull complete'; echo 'hurl 8.0.1 (x86_64-pc-linux-gnu) libcurl/8'")
	v, err := version(context.Background(), cmd)
	if err != nil || v != "8.0.1" {
		t.Fatalf("version = %q, %v; want 8.0.1", v, err)
	}
}
