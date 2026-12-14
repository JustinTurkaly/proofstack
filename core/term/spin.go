package term

import (
	"fmt"
	"io"
	"os"
	"sync"
	"time"
	"unicode/utf8"
)

var frames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Live shows progress on one writer, normally stderr: a spinner with the
// time so far while something is waited on, and a mark when it ends.
//
// On a writer that isn't a terminal it prints each message once, as a
// plain line with the given prefix, exactly as the commands always have,
// and nothing moves. With FORCE_COLOR on such a writer, as in a CI log,
// the lines get color and marks but still nothing moves; only a terminal,
// or PROOFSTACK_SPINNER=1 for recordings, gets the spinner.
type Live struct {
	w      io.Writer
	s      Style
	prefix string // the plain-output prefix, like "envstack: "
	motion bool   // a spinner may redraw its line
	width  int    // the terminal's columns, to keep a spinner on one row

	mu      sync.Mutex
	msg     string
	start   time.Time
	frame   int
	spinner bool
	stop    chan struct{}
	done    chan struct{}
}

// NewLive returns progress for w. prefix starts every plain line. With
// motion false it always prints plain lines, as for --json runs.
func NewLive(w io.Writer, prefix string, motion bool) *Live {
	l := &Live{w: w, s: Plain, prefix: prefix}
	if motion {
		l.s = For(w)
		l.motion = l.s.on && os.Getenv("TERM") != "dumb" && (isTerminal(w) || os.Getenv("PROOFSTACK_SPINNER") == "1")
		l.width = width(w)
	}
	return l
}

// Style is the style the progress writer uses.
func (l *Live) Style() Style { return l.s }

// Wait starts a spinner for msg, ending any spinner already going as done.
func (l *Live) Wait(msg string) {
	if !l.s.on {
		fmt.Fprintln(l.w, l.prefix+msg)
		return
	}
	l.end(l.s.Green("✓"), "")
	if !l.motion {
		l.mu.Lock()
		l.msg, l.start = msg, time.Now()
		l.mu.Unlock()
		fmt.Fprintln(l.w, l.s.Blue("•")+" "+msg)
		return
	}
	l.mu.Lock()
	l.msg, l.start, l.frame, l.spinner = msg, time.Now(), 0, true
	l.stop, l.done = make(chan struct{}), make(chan struct{})
	l.drawLocked()
	stop, done := l.stop, l.done
	l.mu.Unlock()
	go func() {
		defer close(done)
		t := time.NewTicker(80 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				l.mu.Lock()
				l.frame++
				l.drawLocked()
				l.mu.Unlock()
			}
		}
	}()
}

// Note prints a finished step with a check mark, above the running
// spinner if there is one, which keeps going.
func (l *Live) Note(msg string) {
	if !l.s.on {
		fmt.Fprintln(l.w, l.prefix+msg)
		return
	}
	l.above(l.s.Green("✓") + " " + msg)
}

// Done ends the running spinner as done, with msg in place of its text
// when msg isn't empty. With no spinner it prints msg as a note.
func (l *Live) Done(msg string) {
	if !l.s.on {
		if msg != "" {
			fmt.Fprintln(l.w, l.prefix+msg)
		}
		return
	}
	if !l.end(l.s.Green("✓"), msg) && msg != "" {
		l.line(l.s.Green("✓"), msg)
	}
}

// Finish ends the running spinner as done with msg in place of its text.
// Unlike Done it prints nothing in plain output, for a result the plain
// output never reported.
func (l *Live) Finish(msg string) {
	if l.s.on && !l.end(l.s.Green("✓"), msg) && !l.motion && msg != "" {
		l.line(l.s.Green("✓"), msg)
	}
}

// Warn prints a warning line.
func (l *Live) Warn(msg string) {
	if !l.s.on {
		fmt.Fprintln(l.w, l.prefix+"warning: "+msg)
		return
	}
	l.above(l.s.Amber("! " + msg))
}

// Stop ends the running spinner, if any: done when ok, failed when not.
// Call it before printing anything else to the same terminal.
func (l *Live) Stop(ok bool) {
	mark := l.s.Green("✓")
	if !ok {
		mark = l.s.Red("✗")
	}
	if !l.end(mark, "") && l.s.on && !l.motion {
		l.mu.Lock()
		msg, pending := l.msg, !l.start.IsZero()
		l.mu.Unlock()
		if pending {
			l.line(mark, msg)
		}
	}
}

// end stops the spinner and leaves its line with mark. It reports whether
// a spinner was running.
func (l *Live) end(mark, msg string) bool {
	l.mu.Lock()
	if !l.spinner {
		l.mu.Unlock()
		return false
	}
	stop, done := l.stop, l.done
	l.spinner = false
	l.mu.Unlock()
	close(stop)
	<-done
	l.mu.Lock()
	defer l.mu.Unlock()
	if msg == "" {
		msg = l.msg
	}
	fmt.Fprintf(l.w, "\r\x1b[2K%s %s %s\n", mark, msg, l.s.Dim(elapsed(time.Since(l.start))))
	return true
}

// above prints text on its own line. A running spinner is cleared first
// and drawn again below it, still going.
func (l *Live) above(text string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.spinner {
		fmt.Fprintln(l.w, text)
		return
	}
	fmt.Fprintf(l.w, "\r\x1b[2K%s\n", text)
	l.drawLocked()
}

// line prints a finished step that had no spinner: its mark, the message
// and, for the last Wait, the time it took.
func (l *Live) line(mark, msg string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	took := ""
	if !l.start.IsZero() {
		took = " " + l.s.Dim(elapsed(time.Since(l.start)))
		l.start = time.Time{}
	}
	fmt.Fprintf(l.w, "%s %s%s\n", mark, msg, took)
}

func (l *Live) drawLocked() {
	t := elapsed(time.Since(l.start))
	// The spinner redraws only its own row, so it has to fit on one.
	msg := clip(l.msg, l.width-4-len(t))
	fmt.Fprintf(l.w, "\r\x1b[2K%s %s %s", l.s.Blue(frames[l.frame%len(frames)]), msg, l.s.Dim(t))
}

// clip cuts msg to n characters, ending it with "…" when it was cut.
func clip(msg string, n int) string {
	if n < 1 || utf8.RuneCountInString(msg) <= n {
		return msg
	}
	r := []rune(msg)
	return string(r[:n-1]) + "…"
}

func elapsed(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return d.Round(100 * time.Millisecond).String()
}
