package main

import (
	"fmt"
	"math/rand"
	"strings"
	"testing"
	"time"

	"github.com/godeps/opus"
)

// throughOpus plays a tone the way a call carries it.
func throughOpus(t *testing.T, hz int) []int16 {
	t.Helper()
	enc, err := opus.NewEncoder(rate, 1, opus.AppAudio)
	if err != nil {
		t.Fatal(err)
	}
	dec, err := opus.NewDecoder(rate, 1)
	if err != nil {
		t.Fatal(err)
	}
	tn, buf, pcm := newTone(hz), make([]byte, 1500), make([]int16, perFrame)
	var out []int16
	for range 25 {
		n, err := enc.Encode(tn.next(), buf)
		if err != nil {
			t.Fatal(err)
		}
		if n, err = dec.Decode(buf[:n], pcm); err != nil {
			t.Fatal(err)
		}
		out = append(out, pcm[:n]...)
	}
	return out[len(out)-block:]
}

func TestNameTellsTonesApart(t *testing.T) {
	for _, hz := range []int{200, 440, 450, 1000, 1010, 2000, 4000} {
		if got, level := name(throughOpus(t, hz)); got != hz || level < -20 || level > -8 {
			t.Errorf("a %d Hz tone reads as %d at %v dB", hz, got, level)
		}
	}
}

func TestNameOfOtherSounds(t *testing.T) {
	if got, _ := name(make([]int16, block)); got != silence {
		t.Errorf("silence reads as %d", got)
	}
	r, hiss := rand.New(rand.NewSource(1)), make([]int16, block)
	for i := range hiss {
		hiss[i] = int16(r.Intn(8000) - 4000)
	}
	if got, _ := name(hiss); got != noise {
		t.Errorf("a hiss reads as %d", got)
	}
	// Two people at once are not one tone.
	a, b := newTone(440), newTone(1000)
	var both []int16
	for len(both) < block {
		x, y := a.next(), b.next()
		for i := range x {
			both = append(both, x[i]+y[i])
		}
	}
	if got, _ := name(both[:block]); got != noise {
		t.Errorf("two tones read as %d", got)
	}
}

func TestEar(t *testing.T) {
	var said []string
	e := &ear{tell: func(event string, p map[string]any) { said = append(said, fmt.Sprint(event, p)) }}
	at := time.Unix(0, 0)
	for _, kind := range []int{0, 440, 0, 0, 440, 440, 440, noise, 440, 440, 1000, 1000, 0, 0, noise, noise} {
		e.hear(kind, -13, at)
		at = at.Add(100 * time.Millisecond)
	}
	want := "heardmap[level_db:-13 tone:440], heardmap[level_db:-13 tone:1000], quietmap[ms:800], heardmap[level_db:-13]"
	if got := strings.Join(said, ", "); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
