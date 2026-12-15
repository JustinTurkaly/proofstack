package proc

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

// BuildCached is Build that skips go build when the binary at out was
// built from the same source: the package's own and non-standard
// dependencies' files, the module's go.mod and go.sum, and the Go
// version. The sum is kept next to the binary. reused says it skipped.
func BuildCached(ctx context.Context, dir, pkg, out string) (reused bool, output []byte, err error) {
	if !filepath.IsAbs(out) {
		out = filepath.Join(dir, out) // as go build, run in dir, sees it
	}
	sumFile := out + ".src"
	key, kerr := SourceKey(ctx, dir, pkg)
	if kerr == nil {
		if b, err := os.ReadFile(sumFile); err == nil && strings.TrimSpace(string(b)) == key {
			if _, err := os.Stat(out); err == nil {
				return true, nil, nil
			}
		}
	}
	os.Remove(sumFile)
	output, err = Build(ctx, dir, pkg, out)
	if err == nil && kerr == nil {
		_ = os.WriteFile(sumFile, []byte(key+"\n"), 0o644)
	}
	return false, output, err
}

// SourceKey sums up everything go build reads for pkg, but the standard
// library (the Go version stands for it).
func SourceKey(ctx context.Context, dir, pkg string) (string, error) {
	list := exec.CommandContext(ctx, "go", "list", "-deps",
		"-f", `{{if not .Standard}}{{$d := .Dir}}{{range .GoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CgoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .EmbedFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .CXXFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .HFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{range .SysoFiles}}{{$d}}/{{.}}{{"\n"}}{{end}}{{if .Module}}{{.Module.GoMod}}{{"\n"}}{{end}}{{end}}`, pkg)
	list.Dir = dir
	var errb bytes.Buffer
	list.Stderr = &errb
	b, err := list.Output()
	if err != nil {
		return "", fmt.Errorf("go list %s: %v: %s", pkg, err, strings.TrimSpace(errb.String()))
	}
	seen := map[string]bool{}
	var files []string
	for _, f := range strings.Split(string(b), "\n") {
		if f == "" || seen[f] {
			continue
		}
		seen[f] = true
		files = append(files, f)
		if strings.HasSuffix(f, "go.mod") {
			if s := strings.TrimSuffix(f, "mod") + "sum"; !seen[s] {
				seen[s] = true
				files = append(files, s)
			}
		}
	}
	gowork := exec.CommandContext(ctx, "go", "env", "GOWORK")
	gowork.Dir = dir
	if w, err := gowork.Output(); err == nil {
		if w := strings.TrimSpace(string(w)); w != "" && w != "off" {
			files = append(files, w, w+".sum")
		}
	}
	sort.Strings(files)
	goenv := exec.CommandContext(ctx, "go", "env", "GOVERSION", "GOOS", "GOARCH", "GOFLAGS", "CGO_ENABLED")
	goenv.Dir = dir
	ver, _ := goenv.Output()
	h := sha256.New()
	h.Write(ver)
	for _, f := range files {
		fmt.Fprintf(h, "%s\n", filepath.ToSlash(f))
		if fh, err := os.Open(f); err == nil {
			io.Copy(h, fh)
			fh.Close()
		}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}
