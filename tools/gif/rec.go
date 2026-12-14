package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// rec runs one command with color forced on and writes it as cast lines:
// "$ COMMAND", then each write it made as a #raw line, with a #pause for
// the time between writes. stdout and stderr share one pipe, so the order
// is the program's own. A failing command is recorded like any other.
func rec(args []string, w io.Writer) error {
	if len(args) > 0 && args[0] == "--" {
		args = args[1:]
	}
	if len(args) == 0 {
		return errors.New("give a command: gif rec -- COMMAND [ARGS]")
	}
	shown := strings.Join(args, " ")
	if v := os.Getenv("REC_SHOW"); v != "" {
		shown = v // the command as the reader should see it
	}
	fmt.Fprintf(w, "$ %s\n", shown)
	pr, pw, err := os.Pipe()
	if err != nil {
		return err
	}
	cmd := exec.Command(args[0], args[1:]...)
	cmd.Env = append(os.Environ(), "FORCE_COLOR=1", "NO_COLOR=", "PROOFSTACK_SPINNER=1")
	cmd.Stdout, cmd.Stderr = pw, pw
	if err := cmd.Start(); err != nil {
		pw.Close()
		pr.Close()
		return err
	}
	pw.Close()
	last := time.Now()
	buf := make([]byte, 4096)
	var carry []byte
	for {
		n, err := pr.Read(buf)
		if n > 0 {
			data := append(carry, buf[:n]...)
			cut := whole(data)
			carry = append([]byte(nil), data[cut:]...)
			if cut > 0 {
				if cs := int(time.Since(last) / (10 * time.Millisecond)); cs > 0 {
					fmt.Fprintf(w, "#pause %d\n", min(cs, maxDelay))
				}
				last = time.Now()
				fmt.Fprintf(w, "#raw %s\n", strconv.Quote(string(data[:cut])))
			}
		}
		if err != nil {
			break
		}
	}
	if len(carry) > 0 {
		fmt.Fprintf(w, "#raw %s\n", strconv.Quote(string(carry)))
	}
	pr.Close()
	_ = cmd.Wait() // a failing run is part of the story
	return nil
}

// whole is how much of b can be written now: up to the last complete
// character, and before an escape sequence that hasn't ended yet.
func whole(b []byte) int {
	cut := len(b)
	for cut > 0 && !utf8.FullRune(b[lastStart(b[:cut]):cut]) {
		cut = lastStart(b[:cut])
	}
	if i := bytes.LastIndexByte(b[:cut], 0x1b); i >= 0 {
		j := i + 1
		if j < cut && b[j] == '[' {
			j++
			for j < cut && (b[j] < 0x40 || b[j] > 0x7e) {
				j++
			}
		}
		if j >= cut {
			cut = i
		}
	}
	return cut
}

// lastStart is where the last character in b starts.
func lastStart(b []byte) int {
	i := len(b) - 1
	for i > 0 && !utf8.RuneStart(b[i]) {
		i--
	}
	return max(i, 0)
}
