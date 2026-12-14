package render

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/replay"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// MaxReplayBytes caps the replays put into one evidence page. A bigger
// replay keeps its first stops and says the rest is in the JSON file.
const MaxReplayBytes = 2 << 20

// evReplay is what a step's card shows about its replay before the viewer
// opens.
type evReplay struct {
	Service, File, Note string
	Stops, Shown        int
	Took                string
}

// pageReplays is the data the Replay viewer reads: one entry per step,
// and the source windows by "service:file".
type pageReplays struct {
	Steps   map[string]*pageReplay    `json:"steps"`
	Sources map[string]*replay.Source `json:"sources"`
}

type pageReplay struct {
	Service string     `json:"service"`
	Method  string     `json:"method"`
	Path    string     `json:"path"`
	Total   int        `json:"total"`
	Stops   []pageStop `json:"stops"`
}

// pageStop is a stop in short form: function, file, line, depth and the
// values as [name, value] pairs.
type pageStop struct {
	F string      `json:"f"`
	P string      `json:"p"`
	L int         `json:"l"`
	D int         `json:"d"`
	V [][2]string `json:"v,omitempty"`
}

// replays loads the replay of every step that has one. Files are read from
// dir, the test folder, and must sit under its .proofstack folder.
func replays(r *run.Report, dir string) (map[string]*evReplay, *pageReplays) {
	if dir == "" {
		return nil, nil
	}
	cards := map[string]*evReplay{}
	data := &pageReplays{Steps: map[string]*pageReplay{}, Sources: map[string]*replay.Source{}}
	files := map[string]*replay.Replay{}
	budget := MaxReplayBytes
	root := filepath.Join(dir, ".proofstack") + string(filepath.Separator)
	for _, sc := range r.Scenarios {
		for _, st := range sc.Steps {
			ref := st.Replay
			if ref == nil {
				continue
			}
			card := &evReplay{Service: ref.Service, File: ref.File, Stops: ref.Stops}
			cards[st.ID] = card
			path := filepath.Join(dir, filepath.FromSlash(ref.File))
			if !strings.HasPrefix(filepath.Clean(path), root) {
				card.Note = "The replay file is outside the test folder, so it isn't shown."
				continue
			}
			rp, ok := files[path]
			if !ok {
				var err error
				if rp, err = replay.Read(path); err != nil {
					rp = nil
				}
				files[path] = rp
			}
			if rp == nil {
				card.Note = "The replay file " + ref.File + " could not be read."
				continue
			}
			req := rp.Find(ref.Seq)
			if req == nil {
				card.Note = fmt.Sprintf("Request %d is not in %s.", ref.Seq, ref.File)
				continue
			}
			card.Stops, card.Took = len(req.Stops), dur(req.DurationMs)
			if req.Truncated {
				card.Note = "Recording was cut short: " + req.Note
			}
			pr := &pageReplay{Service: rp.Service, Method: req.Method, Path: req.Path, Total: len(req.Stops)}
			for _, s := range req.Stops {
				ps := pageStop{F: s.Func, P: s.File, L: s.Line, D: s.Depth}
				for _, v := range s.Vars {
					val := v.Value
					if v.Masked && !strings.Contains(val, run.Masked) {
						val = run.Masked
					}
					ps.V = append(ps.V, [2]string{v.Name, val})
				}
				b, _ := json.Marshal(ps)
				if len(b) > budget {
					card.Note = strings.TrimSpace(card.Note + fmt.Sprintf(" This page shows the first %d of %d steps; the rest are in %s.", len(pr.Stops), len(req.Stops), ref.File))
					break
				}
				budget -= len(b)
				pr.Stops = append(pr.Stops, ps)
				key := rp.Service + ":" + s.File
				if _, ok := data.Sources[key]; !ok {
					if src := rp.Sources[s.File]; src != nil {
						b, _ := json.Marshal(src)
						if len(b) <= budget {
							budget -= len(b)
							data.Sources[key] = src
						}
					}
				}
			}
			card.Shown = len(pr.Stops)
			if len(pr.Stops) > 0 {
				data.Steps[st.ID] = pr
			}
		}
	}
	if len(cards) == 0 {
		return nil, nil
	}
	return cards, data
}
