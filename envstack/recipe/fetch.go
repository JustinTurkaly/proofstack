// Package recipe runs well-known servers (Postgres, Redis, Pulsar,
// WireMock) as local processes for Envstack's native driver: it finds
// each one's binaries on the system, or fetches them from the official
// release into a cache shared by every repo, checked against a checksum
// pinned here.
package recipe

import (
	"context"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/tools"
	"hash"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// Artifact is a release file Envstack may fetch.
type Artifact struct {
	Tool    string // pulsar, wiremock
	Version string
	URL     string // the official release
	Sum     string // sha256:HEX or sha512:HEX, pinned when the recipe was written
	// Extract unpacks a .tar.gz into a folder named after the file.
	Extract bool
}

// File is the artifact's file name, the last part of its URL.
func (a Artifact) File() string { return a.URL[strings.LastIndex(a.URL, "/")+1:] }

// ChecksumError is a fetched file that doesn't match its pinned checksum.
// The file is already deleted.
type ChecksumError struct {
	File, Want, Got string
}

func (e *ChecksumError) Error() string {
	return fmt.Sprintf("%s doesn't match its pinned checksum: want %s, got %s; the file was deleted", e.File, e.Want, e.Got)
}

// ToolError is a tool a recipe needs that is missing or too old and that
// Envstack can't fetch, with the command that installs it.
type ToolError struct {
	Tool, Problem, Install string
}

func (e *ToolError) Error() string { return e.Tool + " " + e.Problem }

// Cache is the folder fetched releases are kept in, under the cache
// every repo shares (ENVSTACK_CACHE, else envstack in the user's cache
// folder), next to the tools a stack file pins.
func Cache() (string, error) {
	d, err := tools.DefaultCache()
	if err != nil {
		return "", fmt.Errorf("no cache folder (set ENVSTACK_CACHE): %w", err)
	}
	return filepath.Join(d, "recipes"), nil
}

// Got says where a tool came from, for the report.
type Got = health.Tool

// Fetch returns the artifact's path in the cache, downloading and
// checking it first if it isn't there. ENVSTACK_FETCH_MIRROR, when set,
// is a URL prefix or a folder on disk the file is taken from instead of
// the official release, for a network without access to it; the pinned
// checksum still applies.
func Fetch(ctx context.Context, a Artifact, progress func(string)) (string, Got, error) {
	got := Got{Tool: a.Tool, Version: a.Version, Source: "cache"}
	cache, err := Cache()
	if err != nil {
		return "", got, err
	}
	dir := filepath.Join(cache, a.Tool+"-"+a.Version)
	file := filepath.Join(dir, a.File())
	final := file
	if a.Extract {
		final = strings.TrimSuffix(strings.TrimSuffix(file, ".gz"), ".tar") + ".d"
	}
	got.Path = final
	done := filepath.Join(dir, ".ok")
	ready := func() bool {
		b, err := os.ReadFile(done)
		if err != nil || strings.TrimSpace(string(b)) != a.Sum {
			return false
		}
		_, err = os.Stat(final)
		return err == nil
	}
	if ready() {
		return final, got, nil
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", got, err
	}
	// One fetch at a time per release: another up may be fetching it now,
	// and may already have finished by the time the lock is ours.
	lf, err := os.OpenFile(filepath.Join(dir, ".lock"), os.O_CREATE|os.O_RDWR, 0o644)
	if err != nil {
		return "", got, err
	}
	defer lf.Close()
	unlock, err := lockFile(lf)
	if err != nil {
		return "", got, err
	}
	defer unlock()
	if ready() {
		return final, got, nil
	}
	os.Remove(done) // an unpack is about to replace what it vouched for
	url := a.URL
	if m := os.Getenv("ENVSTACK_FETCH_MIRROR"); m != "" {
		url = strings.TrimSuffix(m, "/") + "/" + a.File()
	}
	if progress != nil {
		progress(fmt.Sprintf("fetching %s %s from %s", a.Tool, a.Version, url))
	}
	t := time.Now()
	n, err := download(ctx, url, file, a.Sum)
	if err != nil {
		return "", got, err
	}
	if a.Extract {
		tmp, err := os.MkdirTemp(dir, ".unpack-*")
		if err != nil {
			return "", got, err
		}
		if out, err := exec.CommandContext(ctx, "tar", "-xzf", file, "-C", tmp).CombinedOutput(); err != nil {
			os.RemoveAll(tmp)
			return "", got, fmt.Errorf("unpacking %s: %v: %s", file, err, strings.TrimSpace(string(out)))
		}
		os.RemoveAll(final)
		if err := os.Rename(tmp, final); err != nil {
			return "", got, err
		}
		os.Remove(file) // the unpacked folder is what's kept
	}
	if err := os.WriteFile(done, []byte(a.Sum+"\n"), 0o644); err != nil {
		return "", got, err
	}
	ms := time.Since(t).Milliseconds()
	got.Source, got.FetchMS, got.Bytes = "fetched", &ms, n
	return final, got, nil
}

func download(ctx context.Context, url, file, sum string) (int64, error) {
	algo, want, ok := strings.Cut(sum, ":")
	var h hash.Hash
	switch {
	case !ok:
		return 0, fmt.Errorf("bad pinned checksum %q", sum)
	case algo == "sha256":
		h = sha256.New()
	case algo == "sha512":
		h = sha512.New()
	default:
		return 0, fmt.Errorf("unknown checksum kind %q", algo)
	}
	body, err := open(ctx, url)
	if err != nil {
		return 0, fmt.Errorf("fetching %s: %w", url, err)
	}
	defer body.Close()
	// A temp name of its own, so two ups fetching at once don't mix.
	f, err := os.CreateTemp(filepath.Dir(file), ".fetch-*")
	if err != nil {
		return 0, err
	}
	part := f.Name()
	n, err := io.Copy(io.MultiWriter(f, h), body)
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(part)
		return 0, fmt.Errorf("fetching %s: %w", url, err)
	}
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		os.Remove(part)
		return 0, &ChecksumError{File: file, Want: sum, Got: algo + ":" + got}
	}
	return n, os.Rename(part, file)
}

// open reads an http(s) URL, or a local file for a mirror that is a
// folder on disk (file:///path or a plain path).
func open(ctx context.Context, url string) (io.ReadCloser, error) {
	if p, ok := strings.CutPrefix(url, "file://"); ok || !strings.Contains(url, "://") {
		if !ok {
			p = url
		}
		return os.Open(p)
	}
	// A busy mirror can drop a request or answer 429 or 5xx for a
	// moment, so those are tried again a few times before giving up.
	var last error
	for try := 0; try < len(retryWaits)+1; try++ {
		if try > 0 {
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(retryWaits[try-1]):
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", "envstack")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			last = err
			continue
		}
		if resp.StatusCode == http.StatusOK {
			return resp.Body, nil
		}
		resp.Body.Close()
		last = fmt.Errorf("%s", resp.Status)
		if resp.StatusCode != http.StatusTooManyRequests && resp.StatusCode < 500 {
			return nil, last
		}
	}
	return nil, last
}

// retryWaits are the pauses before each new try of a download that
// failed for a reason that may pass.
var retryWaits = []time.Duration{time.Second, 3 * time.Second, 8 * time.Second}

// IsChecksum reports whether err is a checksum mismatch.
func IsChecksum(err error) (*ChecksumError, bool) {
	var c *ChecksumError
	return c, errors.As(err, &c)
}
