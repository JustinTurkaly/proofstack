//go:build linux || darwin

package term

import (
	"io"
	"os"
	"syscall"
	"unsafe"
)

// width is how many columns the terminal w writes to has, or 80.
func width(w io.Writer) int {
	if f, ok := w.(*os.File); ok {
		var ws struct{ rows, cols, x, y uint16 }
		_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, f.Fd(), uintptr(syscall.TIOCGWINSZ), uintptr(unsafe.Pointer(&ws)))
		if errno == 0 && ws.cols > 0 {
			return int(ws.cols)
		}
	}
	return 80
}
