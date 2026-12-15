package recipe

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
	"reflect"
	"sync/atomic"
	"testing"
	"time"
)

func serve(t *testing.T, body []byte) (*httptest.Server, *atomic.Int32) {
	var hits atomic.Int32
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Write(body)
	}))
	t.Cleanup(s.Close)
	return s, &hits
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return "sha256:" + hex.EncodeToString(h[:])
}

func TestFetchChecksAndCaches(t *testing.T) {
	t.Setenv("ENVSTACK_CACHE", t.TempDir())
	body := []byte("a release file")
	s, hits := serve(t, body)
	a := Artifact{Tool: "tool", Version: "1.0", URL: s.URL + "/tool-1.0.jar", Sum: sum(body)}

	p, got, err := Fetch(context.Background(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(p); !bytes.Equal(b, body) {
		t.Fatalf("fetched file holds %q", b)
	}
	if got.Source != "fetched" || got.Bytes != int64(len(body)) || got.FetchMS == nil {
		t.Fatalf("first fetch reported %+v", got)
	}
	_, got, err = Fetch(context.Background(), a, nil)
	if err != nil || got.Source != "cache" || hits.Load() != 1 {
		t.Fatalf("second fetch: %+v, %v, %d downloads", got, err, hits.Load())
	}
}

func TestFetchRefusesAMismatchAndDeletesTheFile(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("ENVSTACK_CACHE", cache)
	s, _ := serve(t, []byte("not the real file"))
	t.Setenv("ENVSTACK_FETCH_MIRROR", s.URL)
	a := Artifact{Tool: "tool", Version: "1.0", URL: "https://example.invalid/tool-1.0.jar", Sum: sum([]byte("the real file"))}

	_, _, err := Fetch(context.Background(), a, nil)
	var ce *ChecksumError
	if _, ok := IsChecksum(err); !errors.As(err, &ce) || !ok {
		t.Fatalf("want a checksum error, got %v", err)
	}
	if ce.Want != a.Sum || ce.Got != sum([]byte("not the real file")) {
		t.Fatalf("error says want %s got %s", ce.Want, ce.Got)
	}
	var left []string
	all, _ := filepath.Glob(filepath.Join(cache, "recipes", "tool-1.0", "*"))
	for _, f := range all {
		if filepath.Base(f) != ".lock" {
			left = append(left, f)
		}
	}
	if len(left) != 0 {
		t.Fatalf("files left after a bad fetch: %v", left)
	}
}

func TestFetchUnpacksAnArchive(t *testing.T) {
	t.Setenv("ENVSTACK_CACHE", t.TempDir())
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	tw.WriteHeader(&tar.Header{Name: "tool-1.0/bin/tool", Mode: 0o755, Size: 2})
	tw.Write([]byte("hi"))
	tw.Close()
	gz.Close()
	s, _ := serve(t, buf.Bytes())
	a := Artifact{Tool: "tool", Version: "1.0", URL: s.URL + "/tool-1.0-bin.tar.gz", Sum: sum(buf.Bytes()), Extract: true}

	p, _, err := Fetch(context.Background(), a, nil)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(p) != "tool-1.0-bin.d" {
		t.Fatalf("unpacked to %s", p)
	}
	if b, err := os.ReadFile(filepath.Join(p, "tool-1.0", "bin", "tool")); err != nil || string(b) != "hi" {
		t.Fatalf("unpacked file: %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(filepath.Dir(p), "tool-1.0-bin.tar.gz")); !os.IsNotExist(err) {
		t.Fatal("the archive was kept after unpacking")
	}
}

func TestExtraPorts(t *testing.T) {
	if got := ExtraPorts("pulsar", []int{6650}); !reflect.DeepEqual(got, []int{3181, 8080}) {
		t.Fatalf("pulsar: %v", got)
	}
	if got := ExtraPorts("pulsar", []int{6650, 8080}); !reflect.DeepEqual(got, []int{3181}) {
		t.Fatalf("pulsar with 8080 published: %v", got)
	}
	if got := ExtraPorts("redis", []int{6379}); got != nil {
		t.Fatalf("redis: %v", got)
	}
}

func TestUnknownRecipe(t *testing.T) {
	if _, err := Build(context.Background(), "mysql", Opts{}); err == nil {
		t.Fatal("an unknown recipe was accepted")
	}
}

func TestFetchFromAFolderMirror(t *testing.T) {
	t.Setenv("ENVSTACK_CACHE", t.TempDir())
	mirror := t.TempDir()
	body := []byte("copied by hand")
	os.WriteFile(filepath.Join(mirror, "tool-1.0.jar"), body, 0o644)
	t.Setenv("ENVSTACK_FETCH_MIRROR", mirror)
	a := Artifact{Tool: "tool", Version: "1.0", URL: "https://example.invalid/tool-1.0.jar", Sum: sum(body)}
	if _, got, err := Fetch(context.Background(), a, nil); err != nil || got.Source != "fetched" {
		t.Fatalf("%+v, %v", got, err)
	}
}

func TestTwoFetchesAtOnceDownloadOnce(t *testing.T) {
	t.Setenv("ENVSTACK_CACHE", t.TempDir())
	body := bytes.Repeat([]byte("x"), 1<<20)
	s, hits := serve(t, body)
	a := Artifact{Tool: "tool", Version: "1.0", URL: s.URL + "/tool-1.0.jar", Sum: sum(body)}
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		go func() { _, _, err := Fetch(context.Background(), a, nil); errs <- err }()
	}
	for i := 0; i < 2; i++ {
		if err := <-errs; err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 1 {
		t.Fatalf("%d downloads, want 1", hits.Load())
	}
}

func TestFetchTriesAgainAfterABusyAnswer(t *testing.T) {
	waits := retryWaits
	retryWaits = []time.Duration{time.Millisecond, time.Millisecond}
	defer func() { retryWaits = waits }()
	body := []byte("a jar")
	sum := sha256.Sum256(body)
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			http.Error(w, "busy", http.StatusServiceUnavailable)
			return
		}
		w.Write(body)
	}))
	defer srv.Close()
	t.Setenv("ENVSTACK_CACHE", t.TempDir())
	a := Artifact{Tool: "busy", Version: "1", URL: srv.URL + "/busy.jar", Sum: "sha256:" + hex.EncodeToString(sum[:])}
	if _, _, err := Fetch(context.Background(), a, nil); err != nil {
		t.Fatalf("fetch after two busy answers: %v", err)
	}
	if calls != 3 {
		t.Fatalf("calls = %d, want 3", calls)
	}
}

func TestFetchGivesUpAtOnceOnANotFound(t *testing.T) {
	var calls int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.NotFound(w, r)
	}))
	defer srv.Close()
	t.Setenv("ENVSTACK_CACHE", t.TempDir())
	a := Artifact{Tool: "gone", Version: "1", URL: srv.URL + "/gone.jar", Sum: "sha256:00"}
	if _, _, err := Fetch(context.Background(), a, nil); err == nil || calls != 1 {
		t.Fatalf("err = %v, calls = %d, want an error after 1 call", err, calls)
	}
}
