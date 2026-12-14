package main

import (
	"os"
	"testing"
)

// The tests check plain output, so they run without color whatever the
// shell sets.
func TestMain(m *testing.M) {
	os.Setenv("NO_COLOR", "1")
	os.Unsetenv("FORCE_COLOR")
	os.Unsetenv("CLICOLOR_FORCE")
	os.Exit(m.Run())
}
