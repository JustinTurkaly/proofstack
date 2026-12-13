//go:build unix

package render

import (
	"path/filepath"
	"syscall"
	"testing"
	"time"
)

func TestEmbedImageSkipsPipes(t *testing.T) {
	dir := t.TempDir()
	if err := syscall.Mkfifo(filepath.Join(dir, "shot.png"), 0o600); err != nil {
		t.Skip("no named pipes here:", err)
	}
	done := make(chan bool)
	go func() {
		_, ok := embedImage(dir, "shot.png")
		done <- ok
	}()
	select {
	case ok := <-done:
		if ok {
			t.Fatal("a pipe was embedded")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("reading a pipe blocked")
	}
}
