//go:build !unix

package instance

import "os"

// Without flock the lock is advisory only: it always succeeds.
func tryLock(f *os.File) (bool, error) { return true, nil }

func unlock(f *os.File) {}
