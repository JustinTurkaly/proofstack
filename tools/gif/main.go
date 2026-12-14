// Command gif turns a terminal cast into an animated GIF for the README,
// drawn in a Mac-style window. It needs no browser or screen recorder.
//
//	go run . -i demo.cast -o ../../docs/proofstack.gif
//	go run . rec -- proofstack run tests >> demo.cast
//
// A cast is plain text, one instruction a line:
//
//	$ COMMAND      a command, typed out
//	#raw "TEXT"    output exactly as the program wrote it, as a Go-quoted
//	               string: colors, carriage returns and line clears are
//	               drawn the way a terminal draws them, so spinners spin
//	#pause N       wait N hundredths of a second
//	#title TEXT    the window's title, from then on
//	# TEXT         a comment, shown dimmed
//	anything else  a line of output, shown at once
//
// The rec subcommand runs one command with FORCE_COLOR=1 and writes it to
// stdout as cast lines: the command, then everything it printed with the
// time between writes, so the GIF keeps the program's own pace.
// record.sh and record-envstack.sh write the casts from real runs.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"os"
	"strconv"
	"strings"

	"golang.org/x/image/font"
	"golang.org/x/image/font/basicfont"
	"golang.org/x/image/math/fixed"
)

const (
	cols, rows   = 118, 21
	cellW, lineH = 7, 17
	pad          = 16
	barH         = 28
	margin       = 18
	width        = cols*cellW + 2*pad + 2*margin
	height       = rows*lineH + 2*pad + barH + 2*margin
)

// The colors are the evidence pages' own, and the terminal theme's.
var (
	bg      = color.RGBA{0x0B, 0x0D, 0x11, 0xff}
	win     = color.RGBA{0x16, 0x1A, 0x21, 0xff}
	bar     = color.RGBA{0x1C, 0x21, 0x29, 0xff}
	edge    = color.RGBA{0x2A, 0x31, 0x3C, 0xff}
	text    = color.RGBA{0xE6, 0xE8, 0xEB, 0xff}
	muted   = color.RGBA{0x9A, 0xA3, 0xAF, 0xff}
	dim     = color.RGBA{0x6B, 0x74, 0x82, 0xff}
	soft    = color.RGBA{0xC9, 0xD1, 0xD9, 0xff}
	green   = color.RGBA{0x56, 0xD3, 0x64, 0xff}
	blue    = color.RGBA{0x79, 0xB0, 0xFF, 0xff}
	salmon  = color.RGBA{0xFF, 0x7B, 0x72, 0xff}
	amber   = color.RGBA{0xF0, 0xC6, 0x74, 0xff}
	purple  = color.RGBA{0xD2, 0xA8, 0xFF, 0xff}
	red     = color.RGBA{0xFF, 0x5F, 0x57, 0xff}
	yellow  = color.RGBA{0xFE, 0xBC, 0x2E, 0xff}
	dotG    = color.RGBA{0x28, 0xC8, 0x40, 0xff}
	palette = color.Palette{bg, win, bar, edge, text, muted, dim, soft, green, blue, salmon, amber, purple, red, yellow, dotG}
)

// sgr maps the terminal theme's 256-color codes (core/term) to colors.
var sgr = map[string]color.Color{
	"38;5;78": green, "38;5;210": salmon, "38;5;111": blue,
	"38;5;222": amber, "38;5;183": purple, "38;5;244": dim, "1": text,
	"32": green, "31": salmon, "34": blue, "33": amber, "35": purple, "90": dim, "2": dim,
}

type cell struct {
	r rune
	c color.Color
}

type row struct {
	cells []cell
	cmd   bool // a typed command: drawn after a prompt
	more  bool // a command's wrapped continuation: no prompt
}

type recorder struct {
	out    *gif.GIF
	prev   *image.Paletted
	screen []row
	title  string
	col    int         // the cursor's column in the last row, for raw output
	pen    color.Color // the color raw output writes in
	open   bool        // raw output left the last row unfinished
}

// maxDelay is the longest delay a GIF frame can hold, in hundredths of a second.
const maxDelay = 65535

func main() {
	if len(os.Args) > 1 && os.Args[1] == "rec" {
		if err := rec(os.Args[2:], os.Stdout); err != nil {
			fmt.Fprintln(os.Stderr, "gif rec:", err)
			os.Exit(1)
		}
		return
	}
	in := flag.String("i", "demo.cast", "the cast to draw")
	out := flag.String("o", "proofstack.gif", "the GIF to write")
	title := flag.String("title", "proofstack: requirements in, evidence out", "the window's title")
	flag.Parse()
	if err := run(*in, *out, *title); err != nil {
		fmt.Fprintln(os.Stderr, "gif:", err)
		os.Exit(1)
	}
}

func run(in, out, title string) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	r := &recorder{out: &gif.GIF{LoopCount: 0}, title: title, pen: soft}
	r.frame(60)
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<20)
	for sc.Scan() {
		if err := r.do(sc.Text()); err != nil {
			return err
		}
	}
	if err := sc.Err(); err != nil {
		return err
	}
	r.frame(300)
	o, err := os.Create(out)
	if err != nil {
		return err
	}
	if err := gif.EncodeAll(o, r.out); err != nil {
		o.Close()
		return err
	}
	return o.Close()
}

// do follows one line of a cast.
func (r *recorder) do(l string) error {
	switch {
	case strings.HasPrefix(l, "#pause "):
		n, err := strconv.Atoi(strings.TrimPrefix(l, "#pause "))
		if err != nil || n < 0 || n > maxDelay {
			return fmt.Errorf("bad pause %q: want 0 to %d hundredths of a second", l, maxDelay)
		}
		r.frame(n)
	case strings.HasPrefix(l, "#title "):
		r.title = strings.TrimPrefix(l, "#title ")
	case strings.HasPrefix(l, "#raw "):
		s, err := strconv.Unquote(strings.TrimPrefix(l, "#raw "))
		if err != nil {
			return fmt.Errorf("bad raw line %q: %v", l, err)
		}
		r.write(s)
		r.frame(2)
	case strings.HasPrefix(l, "$ "):
		r.endRaw()
		// Type the command 3 characters a frame, wrapping like output.
		for j, w := range wrap(strings.TrimPrefix(l, "$ "), cols-2) {
			r.screen = append(r.screen, row{cmd: true, more: j > 0})
			cmd := []rune(w)
			for i := 0; i < len(cmd); i += 3 {
				r.screen[len(r.screen)-1].cells = cells(string(cmd[:min(i+3, len(cmd))]), text)
				r.frame(4)
			}
		}
		r.frame(35)
	default:
		r.endRaw()
		c := tone(l)
		if strings.HasPrefix(l, "# ") {
			c = dim
		}
		for _, w := range wrap(l, cols) {
			r.screen = append(r.screen, row{cells: cells(w, c)})
		}
		r.frame(8)
	}
	return nil
}

func cells(s string, c color.Color) []cell {
	var out []cell
	for _, r := range s {
		out = append(out, cell{r, c})
	}
	return out
}

// endRaw finishes a row raw output left open, as a shell prompt would.
func (r *recorder) endRaw() {
	r.open, r.col, r.pen = false, 0, soft
}

// write draws raw program output the way a terminal does: SGR colors,
// \r back to the start of the row, ESC[2K and ESC[K clear it, \n starts
// a new row, and long rows wrap.
func (r *recorder) write(s string) {
	if !r.open {
		r.screen = append(r.screen, row{})
		r.open, r.col = true, 0
	}
	rs := []rune(s)
	for i := 0; i < len(rs); i++ {
		cur := &r.screen[len(r.screen)-1]
		switch ch := rs[i]; ch {
		case '\x1b':
			if i+1 >= len(rs) || rs[i+1] != '[' {
				continue
			}
			j := i + 2
			for j < len(rs) && (rs[j] < 0x40 || rs[j] > 0x7e) {
				j++
			}
			if j >= len(rs) {
				return
			}
			params, final := string(rs[i+2:j]), rs[j]
			switch final {
			case 'm':
				if params == "" || params == "0" {
					r.pen = soft
				} else if c, ok := sgr[params]; ok {
					r.pen = c
				}
			case 'K':
				if params == "2" {
					cur.cells = nil
				} else if r.col < len(cur.cells) {
					cur.cells = cur.cells[:r.col]
				}
			}
			i = j
		case '\r':
			r.col = 0
		case '\n':
			r.screen = append(r.screen, row{})
			r.col = 0
		case '\t':
			for n := 8 - r.col%8; n > 0; n-- {
				r.put(' ')
			}
		default:
			if ch >= ' ' {
				r.put(ch)
			}
		}
	}
}

func (r *recorder) put(ch rune) {
	if r.col >= cols {
		r.screen = append(r.screen, row{})
		r.col = 0
	}
	cur := &r.screen[len(r.screen)-1]
	for len(cur.cells) <= r.col {
		cur.cells = append(cur.cells, cell{' ', soft})
	}
	cur.cells[r.col] = cell{ch, r.pen}
	r.col++
}

// shown is the screen without a trailing empty row that raw output left
// for the cursor.
func (r *recorder) shown() []row {
	s := r.screen
	if r.open && len(s) > 0 && len(s[len(s)-1].cells) == 0 {
		s = s[:len(s)-1]
	}
	return s
}

// frame draws the screen and adds it, encoding only what changed.
func (r *recorder) frame(delay int) {
	img := r.draw()
	bounds := img.Bounds()
	if r.prev != nil {
		bounds = changed(r.prev, img)
		if bounds.Empty() {
			last := &r.out.Delay[len(r.out.Delay)-1]
			*last = min(*last+delay, maxDelay)
			return
		}
	}
	part := image.NewPaletted(bounds, palette)
	draw.Draw(part, bounds, img, bounds.Min, draw.Src)
	r.out.Image = append(r.out.Image, part)
	r.out.Delay = append(r.out.Delay, delay)
	r.out.Disposal = append(r.out.Disposal, gif.DisposalNone)
	r.prev = img
}

func (r *recorder) draw() *image.Paletted {
	img := image.NewPaletted(image.Rect(0, 0, width, height), palette)
	fill(img, img.Bounds(), bg)
	w := image.Rect(margin, margin, width-margin, height-margin)
	fill(img, w, edge)
	fill(img, w.Inset(1), win)
	fill(img, image.Rect(w.Min.X+1, w.Min.Y+1, w.Max.X-1, w.Min.Y+barH), bar)
	for i, c := range []color.Color{red, yellow, dotG} {
		dot(img, w.Min.X+18+i*20, w.Min.Y+barH/2, 6, c)
	}
	say(img, w.Min.X+(w.Dx()-len(r.title)*cellW)/2, w.Min.Y+barH/2+4, r.title, muted)

	screen := r.shown()
	start := max(0, len(screen)-rows)
	for i, l := range screen[start:] {
		x, y := w.Min.X+pad, w.Min.Y+barH+pad+i*lineH+12
		if l.cmd {
			if !l.more {
				say(img, x, y, "$", green)
			}
			x += 2 * cellW
		}
		for j, c := range l.cells {
			glyph(img, x+j*cellW, y, c.r, c.c)
		}
	}
	return img
}

// tone picks a plain output line's color from how it starts.
func tone(s string) color.Color {
	t := strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(t, "passed"), strings.HasPrefix(t, "all_passing"):
		return green
	case strings.HasPrefix(t, "failed"):
		return salmon
	case strings.HasPrefix(t, "http"), strings.HasPrefix(t, "next:"):
		return blue
	case strings.HasPrefix(t, "wrote"), strings.HasPrefix(t, "Wrote"), strings.HasPrefix(t, "#"):
		return muted
	}
	return soft
}

func say(img draw.Image, x, y int, s string, c color.Color) {
	for i, r := range []rune(s) {
		glyph(img, x+i*cellW, y, r, c)
	}
}

// glyph draws one character in a cell whose baseline is y. The bitmap
// font has ASCII and Latin-1; the symbols the theme uses are drawn here.
func glyph(img draw.Image, x, y int, r rune, c color.Color) {
	top := y - 11
	px := func(dx, dy int) { img.Set(x+dx, top+dy, c) }
	switch {
	case r == ' ':
	case r == '·':
		px(3, 6)
		px(3, 7)
		px(4, 6)
		px(4, 7)
	case r < 0x7f || (r >= 0xa1 && r <= 0xff):
		d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
		d.DrawString(string(r))
	case r >= 0x2800 && r <= 0x28ff: // braille, the spinner
		bits := r - 0x2800
		pos := [8][2]int{{0, 0}, {0, 1}, {0, 2}, {1, 0}, {1, 1}, {1, 2}, {0, 3}, {1, 3}}
		for b, p := range pos {
			if bits&(1<<b) == 0 {
				continue
			}
			for dy := 0; dy < 2; dy++ {
				for dx := 0; dx < 2; dx++ {
					px(1+p[0]*3+dx, 1+p[1]*3+dy)
				}
			}
		}
	case r == '✓':
		for _, p := range [][2]int{{0, 6}, {1, 6}, {1, 7}, {2, 7}, {2, 8}, {3, 8}, {3, 9}, {4, 8}, {4, 7}, {5, 6}, {5, 5}, {5, 4}, {6, 4}, {6, 3}, {6, 2}} {
			px(p[0], p[1])
		}
	case r == '✗':
		for i := 0; i < 6; i++ {
			px(i, 3+i)
			px(i+1, 3+i)
			px(5-i, 3+i)
			px(6-i, 3+i)
		}
	case r == '○':
		ring(img, x+3, top+6, 3, c)
	case r == '•':
		for dy := -1; dy <= 1; dy++ {
			for dx := -1; dx <= 1; dx++ {
				px(3+dx, 6+dy)
			}
		}
	default:
		d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
		d.DrawString("?")
	}
}

func ring(img draw.Image, cx, cy, rad int, c color.Color) {
	for y := -rad; y <= rad; y++ {
		for x := -rad; x <= rad; x++ {
			if d := x*x + y*y; d <= rad*rad && d >= (rad-1)*(rad-1) {
				img.Set(cx+x, cy+y, c)
			}
		}
	}
}

func fill(img draw.Image, r image.Rectangle, c color.Color) {
	draw.Draw(img, r, image.NewUniform(c), image.Point{}, draw.Src)
}

func dot(img *image.Paletted, cx, cy, rad int, c color.Color) {
	for y := -rad; y <= rad; y++ {
		for x := -rad; x <= rad; x++ {
			if x*x+y*y <= rad*rad {
				img.Set(cx+x, cy+y, c)
			}
		}
	}
}

// changed is the smallest rectangle holding every pixel that differs.
func changed(a, b *image.Paletted) image.Rectangle {
	r := image.Rectangle{}
	for y := 0; y < height; y++ {
		for x := 0; x < width; x++ {
			if a.ColorIndexAt(x, y) != b.ColorIndexAt(x, y) {
				r = r.Union(image.Rect(x, y, x+1, y+1))
			}
		}
	}
	return r
}

// wrapIndent starts each continuation line of a wrapped line.
const wrapIndent = "             "

// wrap breaks a line at spaces so it fits n columns, indenting the rest. A
// word too long for a line is cut where the line ends.
func wrap(s string, n int) []string {
	var out []string
	rs := []rune(s)
	first := true
	for len(rs) > n {
		start := 0 // a space inside the indent is no place to break
		if !first {
			start = len(wrapIndent)
		}
		cut := n
		for i := n - 1; i > start; i-- {
			if rs[i] == ' ' {
				cut = i
				break
			}
		}
		out = append(out, string(rs[:cut]))
		rs = append([]rune(wrapIndent), []rune(strings.TrimLeft(string(rs[cut:]), " "))...)
		first = false
	}
	return append(out, string(rs))
}
