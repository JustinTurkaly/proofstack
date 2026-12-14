package term

import (
	"fmt"
	"io"
	"sync"
	"time"
)

var frames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// Live shows progress on one writer, normally stderr: a spinner with the
// time so far while something is waited on, and a mark when it ends.
//
// On a writer that isn't a terminal it prints each message once, as a
// plain line with the given prefix, exactly as the commands always have,
// and nothing moves.
type Live struct {
	w      io.Writer
	s      Style
	prefix string // the plain-output prefix, like "envstack: "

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
	s := Plain
	if motion {
		s = For(w)
	}
	return &Live{w: w, s: s, prefix: prefix}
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

// Note prints a finished step: the running spinner, if any, ends as done
// and msg follows with a check mark.
func (l *Live) Note(msg string) {
	if !l.s.on {
		fmt.Fprintln(l.w, l.prefix+msg)
		return
	}
	l.end(l.s.Green("✓"), "")
	fmt.Fprintln(l.w, l.s.Green("✓")+" "+msg)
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
		fmt.Fprintln(l.w, l.s.Green("✓")+" "+msg)
	}
}

// Finish ends the running spinner as done with msg in place of its text.
// Unlike Done it prints nothing in plain output, for a result the plain
// output never reported.
func (l *Live) Finish(msg string) {
	if l.s.on {
		l.end(l.s.Green("✓"), msg)
	}
}

// Warn prints a warning line.
func (l *Live) Warn(msg string) {
	if !l.s.on {
		fmt.Fprintln(l.w, l.prefix+"warning: "+msg)
		return
	}
	l.end(l.s.Green("✓"), "")
	fmt.Fprintln(l.w, l.s.Amber("! "+msg))
}

// Stop ends the running spinner, if any: done when ok, failed when not.
// Call it before printing anything else to the same terminal.
func (l *Live) Stop(ok bool) {
	if ok {
		l.end(l.s.Green("✓"), "")
	} else {
		l.end(l.s.Red("✗"), "")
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

func (l *Live) drawLocked() {
	fmt.Fprintf(l.w, "\r\x1b[2K%s %s %s", l.s.Blue(frames[l.frame%len(frames)]), l.msg, l.s.Dim(elapsed(time.Since(l.start))))
}

func elapsed(d time.Duration) string {
	if d < time.Second {
		return fmt.Sprintf("%dms", d.Milliseconds())
	}
	return d.Round(100 * time.Millisecond).String()
}
