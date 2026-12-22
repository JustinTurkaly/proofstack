package main

import (
	"math"
	"time"

	"github.com/godeps/opus"
	"github.com/pion/webrtc/v4"
)

const (
	rate     = 48_000
	frame    = 20 * time.Millisecond
	perFrame = rate / 50

	block     = rate / 10 // what is judged at once: 100 ms
	gridHz    = 10        // tones are told apart this finely, which 100 ms allows
	lowestHz  = 200
	highestHz = 4000
	quietRMS  = 0.003 // about -50 dB
	purity    = 0.6   // how much of a sound one frequency must be to count as a tone
)

// tone makes a sine wave, at a level a person speaks at.
type tone struct{ step, at float64 }

func newTone(hz int) *tone { return &tone{step: 2 * math.Pi * float64(hz) / rate} }

func (t *tone) next() []int16 {
	out := make([]int16, perFrame)
	for i := range out {
		out[i] = int16(0.3 * math.MaxInt16 * math.Sin(t.at))
		t.at = math.Mod(t.at+t.step, 2*math.Pi)
	}
	return out
}

// Kinds of sound besides a tone, which is its frequency.
const (
	silence = 0
	noise   = -1
)

// name says what a block of sound is, and how loud, in dB below full scale.
func name(pcm []int16) (kind int, level float64) {
	total := 0.0
	x := make([]float64, len(pcm))
	for i, v := range pcm {
		x[i] = float64(v) / math.MaxInt16
		total += x[i] * x[i]
	}
	rms := math.Sqrt(total / float64(len(x)))
	level = math.Round(20 * math.Log10(math.Max(rms, 1e-6)))
	if rms < quietRMS {
		return silence, level
	}
	best, most := noise, 0.0
	for hz := lowestHz; hz <= highestHz; hz += gridHz {
		// Goertzel: how much of the block is this one frequency.
		k := 2 * math.Cos(2*math.Pi*float64(hz)/rate)
		var a, b float64
		for _, v := range x {
			a, b = v+k*a-b, a
		}
		if p := 2 * (a*a + b*b - k*a*b) / (float64(len(x)) * total); p > most {
			best, most = hz, p
		}
	}
	if most < purity {
		return noise, level
	}
	return best, level
}

// ear turns blocks of sound into what a person would say they heard: a tone
// or a sound that began, and that it went quiet. A new sound must last two
// blocks, so a click isn't one.
type ear struct {
	now, next, times int
	began            time.Time
	tell             func(event string, payload map[string]any)
}

func (e *ear) hear(kind int, level float64, at time.Time) {
	if kind == e.now {
		e.times = 0
		return
	}
	if kind != e.next {
		e.next, e.times = kind, 0
	}
	if e.times++; e.times < 2 {
		return
	}
	if kind == silence {
		e.tell("quiet", map[string]any{"ms": at.Sub(e.began).Round(100 * time.Millisecond).Milliseconds()})
	} else {
		p := map[string]any{"level_db": level}
		if kind != noise {
			p["tone"] = kind
		}
		if e.now == silence {
			e.began = at
		}
		e.tell("heard", p)
	}
	e.now, e.times = kind, 0
}

// listen says what a participant's microphone sounds like to this caller.
func (c *caller) listen(t *webrtc.TrackRemote, from string) {
	if t.Codec().MimeType != webrtc.MimeTypeOpus {
		c.tell("unknown_audio", "", map[string]any{"who": from, "codec": t.Codec().MimeType})
		return
	}
	dec, err := opus.NewDecoder(rate, 1)
	if err != nil {
		c.tell("unknown_audio", "", map[string]any{"who": from, "error": err.Error()})
		return
	}
	e := &ear{tell: func(event string, p map[string]any) { p["who"] = from; c.tell(event, "", p) }}
	packets := make(chan []byte, 256)
	go func() {
		defer close(packets)
		for {
			p, _, err := t.ReadRTP()
			if err != nil {
				return
			}
			packets <- p.Payload
		}
	}()
	pcm := make([]int16, rate*120/1000)
	var heard []int16
	still := time.NewTicker(100 * time.Millisecond)
	defer still.Stop()
	last := time.Now()
	for {
		select {
		case p, ok := <-packets:
			if !ok {
				if e.now != silence {
					e.hear(silence, 0, time.Now())
					e.hear(silence, 0, time.Now())
				}
				return
			}
			if len(p) == 0 {
				continue
			}
			last = time.Now()
			n, err := dec.Decode(p, pcm)
			if err != nil {
				continue
			}
			for heard = append(heard, pcm[:n]...); len(heard) >= block; heard = heard[block:] {
				kind, level := name(heard[:block])
				e.hear(kind, level, time.Now())
			}
		case <-still.C:
			// A microphone that sends nothing is quiet, too.
			if time.Since(last) > 200*time.Millisecond {
				heard = nil
				e.hear(silence, 0, time.Now())
			}
		}
	}
}
