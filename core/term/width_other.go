//go:build !linux && !darwin

package term

import "io"

// width is how many columns the terminal w writes to has: 80 here.
func width(io.Writer) int { return 80 }
