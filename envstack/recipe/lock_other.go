//go:build !unix

package recipe

import "os"

func lockFile(f *os.File) (func(), error) { return func() {}, nil }
