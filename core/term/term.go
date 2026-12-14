// Package term styles the text Proofstack and Envstack print for people:
// one color theme, a few symbols and a spinner for waits.
//
// Styling only happens on a terminal. When the writer isn't a terminal,
// when NO_COLOR is set or when TERM is dumb, every helper returns its text
// unchanged and adds nothing, so piped output, logs and the --json answers
// agents read stay byte for byte what they were. FORCE_COLOR (or
// CLICOLOR_FORCE) turns color on where it would be off, TERM=dumb
// included, but only a terminal gets a moving spinner (see Live).
package term

import (
	"io"
	"os"
	"strings"
)

// The theme matches the evidence pages: the same green, red, blue and
// amber, as 256-color codes every common terminal draws.
const (
	green  = "38;5;78"
	red    = "38;5;210"
	blue   = "38;5;111"
	amber  = "38;5;222"
	purple = "38;5;183"
	gray   = "38;5;244"
	bold   = "1"
)

// Style decides whether one writer gets color.
type Style struct{ on bool }

// For returns the style for w: on only for a terminal, unless the
// environment says otherwise.
func For(w io.Writer) Style { return Style{on: Enabled(w)} }

// Plain is a style that never colors.
var Plain = Style{}

// Enabled reports whether w should get color and motion.
func Enabled(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" {
		return false
	}
	if v := os.Getenv("FORCE_COLOR"); v != "" && v != "0" {
		return true
	}
	if v := os.Getenv("CLICOLOR_FORCE"); v != "" && v != "0" {
		return true
	}
	if os.Getenv("TERM") == "dumb" {
		return false
	}
	return isTerminal(w)
}

// isTerminal reports whether w is a terminal.
func isTerminal(w io.Writer) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	fi, err := f.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}

// On reports whether this style colors.
func (s Style) On() bool { return s.on }

func (s Style) paint(code, text string) string {
	if !s.on || text == "" {
		return text
	}
	return "\x1b[" + code + "m" + text + "\x1b[0m"
}

func (s Style) Green(t string) string  { return s.paint(green, t) }
func (s Style) Red(t string) string    { return s.paint(red, t) }
func (s Style) Blue(t string) string   { return s.paint(blue, t) }
func (s Style) Amber(t string) string  { return s.paint(amber, t) }
func (s Style) Purple(t string) string { return s.paint(purple, t) }
func (s Style) Dim(t string) string    { return s.paint(gray, t) }
func (s Style) Bold(t string) string   { return s.paint(bold, t) }

// Mark is the symbol for a state, with a space after it, or "" when the
// style is off: callers put it in front of a line that reads the same
// without it.
func (s Style) Mark(state string) string {
	if !s.on {
		return ""
	}
	switch kind(state) {
	case "passed", "ok", "healthy", "ready", "done", "completed", "running", "pass", "saved", "restored":
		return s.Green("✓") + " "
	case "failed", "fail", "errored", "error", "unhealthy", "not healthy":
		return s.Red("✗") + " "
	case "skipped", "skip", "not started", "not checked", "stopped", "blocked", "waiting":
		return s.Dim("○") + " "
	case "warning", "warn":
		return s.Amber("!") + " "
	}
	return s.Dim("•") + " "
}

// State colors a state word by what it means.
func (s Style) State(state string) string {
	switch kind(state) {
	case "passed", "ok", "healthy", "ready", "done", "completed", "running", "pass", "saved", "restored":
		return s.Green(state)
	case "failed", "fail", "errored", "error", "unhealthy", "not healthy":
		return s.Red(state)
	case "warning", "warn", "starting":
		return s.Amber(state)
	case "skipped", "skip", "not started", "not checked", "stopped", "blocked", "waiting":
		return s.Dim(state)
	}
	return state
}

// kind is a state word in one spelling: lower case, spaces for underscores.
func kind(state string) string {
	return strings.ReplaceAll(strings.ToLower(strings.TrimSpace(state)), "_", " ")
}

// Error prints a CLI error the way both commands do: "cmd: message" and
// an indented fix. Plain output is exactly that; on a terminal the
// prefix is red and the fix stands out.
func (s Style) Error(w io.Writer, cmd, msg, fix string) {
	if !s.on {
		io.WriteString(w, cmd+": "+msg+"\n")
		if fix != "" {
			io.WriteString(w, "  fix: "+fix+"\n")
		}
		return
	}
	io.WriteString(w, s.Red("✗ "+cmd+":")+" "+msg+"\n")
	if fix != "" {
		io.WriteString(w, "  "+s.Amber("fix:")+" "+fix+"\n")
	}
}
