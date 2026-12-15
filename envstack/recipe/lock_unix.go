//go:build unix

package recipe

import (
	"os"
	"syscall"
)

// lockFile holds an exclusive lock on f until the returned func runs, so
// two ups fetching the same release take turns.
func lockFile(f *os.File) (func(), error) {
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		return nil, err
	}
	return func() { _ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN) }, nil
}
