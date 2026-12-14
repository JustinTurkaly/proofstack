package tools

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
	"path/filepath"
	"strings"
	"testing"
)

func tarball(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	var b bytes.Buffer
	zw := gzip.NewWriter(&b)
	tw := tar.NewWriter(zw)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o755, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	tw.Write(body)
	tw.Close()
	zw.Close()
	return b.Bytes()
}

func sum(b []byte) string { h := sha256.Sum256(b); return hex.EncodeToString(h[:]) }

const script = "#!/bin/sh\necho 'demo 2.1.0'\n"

func server(t *testing.T, body []byte, hits *int) *httptest.Server {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		*hits++
		w.Write(body)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestEnsureFetchesChecksAndCaches(t *testing.T) {
	body := tarball(t, "demo-2.1.0/bin/demo", []byte(script))
	hits := 0
	srv := server(t, body, &hits)
	f := &Fetcher{Cache: t.TempDir(), Platform: "linux/amd64", Path: t.TempDir()}
	pins := map[string]*Pin{"demo": {Version: "2.1.0", URL: srv.URL + "/demo-{version}-{os}-{arch}.tar.gz",
		Path: "demo-{version}/bin/demo", SHA256: map[string]string{"linux/amd64": sum(body)}}}

	got, err := f.Ensure(context.Background(), pins)
	if err != nil {
		t.Fatal(err)
	}
	if !got[0].Fetched || hits != 1 {
		t.Fatalf("first call should fetch once: fetched=%v hits=%d", got[0].Fetched, hits)
	}
	b, err := os.ReadFile(got[0].Bin)
	if err != nil || string(b) != script {
		t.Fatalf("program not in place: %v %q", err, b)
	}
	if filepath.Dir(got[0].Bin) != got[0].Dir {
		t.Fatalf("Dir %s doesn't hold Bin %s", got[0].Dir, got[0].Bin)
	}
	again, err := f.Ensure(context.Background(), pins)
	if err != nil || again[0].Fetched || hits != 1 {
		t.Fatalf("second call should come from the cache: %v fetched=%v hits=%d", err, again[0].Fetched, hits)
	}
}

func TestChecksumMismatchLeavesNothing(t *testing.T) {
	body := tarball(t, "demo/bin/demo", []byte(script))
	hits := 0
	srv := server(t, body, &hits)
	cache := t.TempDir()
	f := &Fetcher{Cache: cache, Platform: "linux/amd64", Path: t.TempDir()}
	_, err := f.Ensure(context.Background(), map[string]*Pin{"demo": {Version: "1", URL: srv.URL + "/d.tar.gz",
		Path: "demo/bin/demo", SHA256: map[string]string{"linux/amd64": strings.Repeat("0", 64)}}})
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Msg, "checksum mismatch") || e.Fix == "" {
		t.Fatalf("want a checksum error with a fix, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(cache, "tools", "demo", "1")); err == nil {
		entries, _ := os.ReadDir(filepath.Join(cache, "tools", "demo", "1"))
		if len(entries) != 0 {
			t.Fatalf("a failed fetch left %d entries", len(entries))
		}
	}
}

func TestMissingPlatformChecksum(t *testing.T) {
	f := &Fetcher{Cache: t.TempDir(), Platform: "darwin/arm64"}
	_, err := f.Ensure(context.Background(), map[string]*Pin{"hurl": {Version: "8.0.1", SHA256: map[string]string{"linux/amd64": "ab"}}})
	var e *Error
	if !errors.As(err, &e) || !strings.Contains(e.Fix, "tools.hurl.sha256.darwin/arm64") {
		t.Fatalf("want the missing checksum named, got %v", err)
	}
}

func TestKnownHurlURL(t *testing.T) {
	url, path, err := resolve("hurl", &Pin{Version: "8.0.1"}, "linux/amd64")
	if err != nil {
		t.Fatal(err)
	}
	if url != "https://github.com/Orange-OpenSource/hurl/releases/download/8.0.1/hurl-8.0.1-x86_64-unknown-linux-gnu.tar.gz" ||
		path != "hurl-8.0.1-x86_64-unknown-linux-gnu/bin/hurl" {
		t.Fatalf("got %s %s", url, path)
	}
}

func TestOtherVersionOnPath(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "demo")
	os.WriteFile(old, []byte("#!/bin/sh\necho 'demo 1.9.0'\n"), 0o755)
	f := &Fetcher{Path: dir}
	got := f.other(context.Background(), "demo", "2.1.0", "/elsewhere/demo")
	if got == nil || got.Version != "1.9.0" || got.Path != old {
		t.Fatalf("want 1.9.0 at %s, got %+v", old, got)
	}
	if f.other(context.Background(), "demo", "1.9.0", "/elsewhere/demo") != nil {
		t.Fatal("the same version shouldn't be reported")
	}
}
