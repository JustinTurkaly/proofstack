// Command prooflive-livekit is the driver for live clients that speak
// LiveKit: it joins calls as named participants, plays test tones, and says
// who joined, what each participant heard and which captions arrived.
// Proofstack runs it; docs/live-drivers.md is what they say to each other.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"sync"

	"github.com/livekit/protocol/logger"
	lksdk "github.com/livekit/server-sdk-go/v2"
)

const version = "live-driver/v1"

type request struct {
	ID     int               `json:"id"`
	Do     string            `json:"do"`
	Client string            `json:"client"`
	URL    string            `json:"url"`
	Params map[string]string `json:"params"`
	Topic  string            `json:"topic"`
	Text   string            `json:"text"`
	JSON   json.RawMessage   `json:"json"`
	Tone   int               `json:"tone"`
	Ms     int               `json:"ms"`
}

type line struct {
	Driver  string `json:"driver,omitempty"`
	ID      int    `json:"id,omitempty"`
	Error   string `json:"error,omitempty"`
	Refused any    `json:"refused,omitempty"`
	Client  string `json:"client,omitempty"`
	Event   string `json:"event,omitempty"`
	Topic   string `json:"topic,omitempty"`
	Payload any    `json:"payload,omitempty"`
	Ended   string `json:"ended,omitempty"`
}

var (
	outMu sync.Mutex
	out   = json.NewEncoder(os.Stdout)
)

func say(l line) {
	outMu.Lock()
	defer outMu.Unlock()
	_ = out.Encode(l)
}

func main() {
	// The SDK's own log would only repeat what the lines say.
	lksdk.SetLogger(logger.GetDiscardLogger())
	say(line{Driver: version})
	var mu sync.Mutex
	callers := map[string]*caller{}
	in := bufio.NewScanner(os.Stdin)
	in.Buffer(make([]byte, 64<<10), 4<<20)
	for in.Scan() {
		var r request
		if err := json.Unmarshal(in.Bytes(), &r); err != nil {
			fmt.Fprintln(os.Stderr, "a request isn't JSON:", err)
			os.Exit(2)
		}
		if r.Do == "open" {
			go func() {
				c, refused, err := join(r)
				if err == nil && refused == nil {
					mu.Lock()
					old := callers[r.Client]
					callers[r.Client] = c
					mu.Unlock()
					if old != nil {
						old.leave() // its join was answered too late for anyone to use it
					}
				}
				answer(r.ID, refused, err)
			}()
			continue
		}
		mu.Lock()
		c := callers[r.Client]
		if r.Do == "close" {
			delete(callers, r.Client)
		}
		mu.Unlock()
		if c == nil {
			answer(r.ID, nil, fmt.Errorf("%s isn't in a call", r.Client))
			continue
		}
		switch r.Do {
		case "send":
			answer(r.ID, nil, c.send(r))
		case "play":
			// Tones of two callers overlap; one caller's come in turn.
			go func() { answer(r.ID, nil, c.play(r.Tone, r.Ms)) }()
		case "close":
			c.leave()
			answer(r.ID, nil, nil)
		default:
			answer(r.ID, nil, fmt.Errorf("a livekit client can't %s", r.Do))
		}
	}
	mu.Lock()
	defer mu.Unlock()
	for _, c := range callers {
		c.leave()
	}
}

func answer(id int, refused any, err error) {
	l := line{ID: id, Refused: refused}
	if err != nil {
		l.Error = err.Error()
	}
	say(l)
}
