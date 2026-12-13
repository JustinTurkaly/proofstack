// Command gif turns a terminal cast into the README's animated GIF, drawn
// in a Mac-style window. It needs no browser or screen recorder.
//
//	go run . -i demo.cast -o ../../docs/proofstack.gif
//
// A cast is plain text: a line starting "$ " is a command, typed out; any
// other line is output, shown at once; "#pause N" waits N hundredths of a
// second. record.sh writes demo.cast from real proofstack runs.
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

var (
	bg      = color.RGBA{0x0B, 0x0D, 0x11, 0xff}
	win     = color.RGBA{0x16, 0x1A, 0x21, 0xff}
	bar     = color.RGBA{0x1C, 0x21, 0x29, 0xff}
	edge    = color.RGBA{0x2A, 0x31, 0x3C, 0xff}
	text    = color.RGBA{0xE6, 0xE8, 0xEB, 0xff}
	muted   = color.RGBA{0x9A, 0xA3, 0xAF, 0xff}
	soft    = color.RGBA{0xC9, 0xD1, 0xD9, 0xff}
	green   = color.RGBA{0x56, 0xD3, 0x64, 0xff}
	blue    = color.RGBA{0x79, 0xC0, 0xFF, 0xff}
	red     = color.RGBA{0xFF, 0x5F, 0x57, 0xff}
	yellow  = color.RGBA{0xFE, 0xBC, 0x2E, 0xff}
	dotG    = color.RGBA{0x28, 0xC8, 0x40, 0xff}
	palette = color.Palette{bg, win, bar, edge, text, muted, soft, green, blue, red, yellow, dotG}
)

type line struct {
	text string
	cmd  bool
	more bool // a command's wrapped continuation: no prompt
}

type recorder struct {
	out    *gif.GIF
	prev   *image.Paletted
	screen []line
}

// maxDelay is the longest delay a GIF frame can hold, in hundredths of a second.
const maxDelay = 65535

func main() {
	in := flag.String("i", "demo.cast", "the cast to draw")
	out := flag.String("o", "proofstack.gif", "the GIF to write")
	flag.Parse()
	if err := run(*in, *out); err != nil {
		fmt.Fprintln(os.Stderr, "gif:", err)
		os.Exit(1)
	}
}

func run(in, out string) error {
	f, err := os.Open(in)
	if err != nil {
		return err
	}
	defer f.Close()
	r := &recorder{out: &gif.GIF{LoopCount: 0}}
	r.frame(60)
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		l := sc.Text()
		switch {
		case strings.HasPrefix(l, "#pause "):
			n, err := strconv.Atoi(strings.TrimPrefix(l, "#pause "))
			if err != nil || n < 0 || n > maxDelay {
				return fmt.Errorf("bad pause %q: want 0 to %d hundredths of a second", l, maxDelay)
			}
			r.frame(n)
		case strings.HasPrefix(l, "$ "):
			// Type the command 3 characters a frame, wrapping like output.
			for j, w := range wrap(strings.TrimPrefix(l, "$ "), cols-2) {
				r.screen = append(r.screen, line{cmd: true, more: j > 0})
				cmd := []rune(w)
				for i := 0; i < len(cmd); i += 3 {
					r.screen[len(r.screen)-1].text = string(cmd[:min(i+3, len(cmd))])
					r.frame(4)
				}
			}
			r.frame(35)
		default:
			for _, w := range wrap(l, cols) {
				r.screen = append(r.screen, line{text: w})
			}
			r.frame(8)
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
	title := "proofstack: requirements in, evidence out"
	say(img, w.Min.X+(w.Dx()-len(title)*cellW)/2, w.Min.Y+barH/2+4, title, muted)

	start := max(0, len(r.screen)-rows)
	for i, l := range r.screen[start:] {
		x, y := w.Min.X+pad, w.Min.Y+barH+pad+i*lineH+12
		if l.cmd {
			if !l.more {
				say(img, x, y, "$", green)
			}
			say(img, x+2*cellW, y, l.text, text)
			continue
		}
		say(img, x, y, l.text, tone(l.text))
	}
	return img
}

// tone picks an output line's color from how it starts.
func tone(s string) color.Color {
	t := strings.TrimSpace(s)
	switch {
	case strings.HasPrefix(t, "passed"), strings.HasPrefix(t, "all_passing"):
		return green
	case strings.HasPrefix(t, "failed"):
		return red
	case strings.HasPrefix(t, "http"), strings.HasPrefix(t, "next:"):
		return blue
	case strings.HasPrefix(t, "wrote"), strings.HasPrefix(t, "Wrote"), strings.HasPrefix(t, "#"):
		return muted
	}
	return soft
}

func say(img draw.Image, x, y int, s string, c color.Color) {
	d := font.Drawer{Dst: img, Src: image.NewUniform(c), Face: basicfont.Face7x13, Dot: fixed.P(x, y)}
	d.DrawString(s)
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
