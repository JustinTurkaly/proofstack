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
	// Hops is how many services' hops the step's chain has, 0 without one.
	Hops int
}

// pageReplays is the data the Replay viewer reads: one entry per step,
// and the source windows by "service:file".
type pageReplays struct {
	Steps   map[string]*pageReplay    `json:"steps"`
	Sources map[string]*replay.Source `json:"sources"`
	// Commit, when known, links a file to GitHub at the run's commit.
	Commit string `json:"commit,omitempty"`
}

type pageReplay struct {
	Service string     `json:"service"`
	Method  string     `json:"method"`
	Path    string     `json:"path"`
	Total   int        `json:"total"`
	Stops   []pageStop `json:"stops"`
	// Root is the folder the files are in on the machine that recorded, for
	// editor links; Repo is the GitHub repository it is checked out from at
	// the run's commit, and Prefix is where the folder sits in it.
	Root   string `json:"root,omitempty"`
	Repo   string `json:"repo,omitempty"`
	Prefix string `json:"prefix,omitempty"`
	// Hops, for a request followed through several services (replay phase
	// 2), are its hops in time order; each stop's H says which hop it is in.
	Hops []*pageHop `json:"hops,omitempty"`
	// Start is the stop the viewer opens at: the first of the step's own
	// hop, which isn't always the chain's first.
	Start int `json:"start,omitempty"`
}

// pageHop is one hop of a chain in the viewer: the service, what came in,
// and where its stops start in the flattened list.
type pageHop struct {
	Service string `json:"service"`
	Label   string `json:"label"`
	Kind    string `json:"kind"`
	First   int    `json:"first"`
	Total   int    `json:"total"`
	Root    string `json:"root,omitempty"`
	Repo    string `json:"repo,omitempty"`
	Prefix  string `json:"prefix,omitempty"`
}

// pageStop is a stop in short form: function, file, line, depth and the
// values as [name, value, type] triples (type may be empty).
type pageStop struct {
	F string     `json:"f"`
	P string     `json:"p"`
	L int        `json:"l"`
	D int        `json:"d"`
	V [][]string `json:"v,omitempty"`
	H int        `json:"h,omitempty"`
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
			pr := &pageReplay{Service: rp.Service, Method: req.Method, Path: req.Path, Total: len(req.Stops), Root: rp.Root}
			type part struct {
				rp  *replay.Replay
				req *replay.Request
				hop run.ChainHop
			}
			parts := []part{{rp, req, run.ChainHop{}}}
			if len(ref.Chain) > 1 {
				parts = nil
				for _, h := range ref.Chain {
					hp := filepath.Join(dir, filepath.FromSlash(h.File))
					if !strings.HasPrefix(filepath.Clean(hp), root) {
						continue
					}
					hr, ok := files[hp]
					if !ok {
						hr, _ = replay.Read(hp)
						files[hp] = hr
					}
					if hr == nil || hr.Find(h.Seq) == nil {
						continue
					}
					parts = append(parts, part{hr, hr.Find(h.Seq), h})
				}
				pr.Total = 0
				for _, pt := range parts {
					pr.Total += len(pt.req.Stops)
				}
			}
			chain := len(ref.Chain) > 1
			full := false
			for _, pt := range parts {
				if full {
					break
				}
				rp, req := pt.rp, pt.req
				hopAdded := false
				for _, s := range req.Stops {
					ps := pageStop{F: s.Func, P: s.File, L: s.Line, D: s.Depth, H: len(pr.Hops)}
					for _, v := range s.Vars {
						val := v.Value
						if v.Masked && !strings.Contains(val, run.Masked) {
							val = run.Masked
						}
						ps.V = append(ps.V, []string{v.Name, val, v.Type})
					}
					b, _ := json.Marshal(ps)
					if len(b) > budget {
						full = true
						break
					}
					budget -= len(b)
					if chain && !hopAdded {
						if pt.hop.File == ref.File && pt.hop.Seq == ref.Seq {
							pr.Start = len(pr.Stops)
						}
						pr.Hops = append(pr.Hops, &pageHop{Service: rp.Service, Label: pt.hop.Label, Kind: pt.hop.Kind, First: len(pr.Stops), Total: len(req.Stops), Root: rp.Root})
						hopAdded = true
					}
					if chain {
						ps.H = len(pr.Hops) - 1 // the hop is added with its first stop
					} else {
						ps.H = 0
					}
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
			}
			if chain {
				card.Stops, card.Hops = pr.Total, len(pr.Hops)
			}
			if full {
				where := ref.File
				if chain {
					where = "the replay files"
				}
				card.Note = strings.TrimSpace(card.Note + fmt.Sprintf(" This page shows the first %d of %d steps; the rest are in %s.", len(pr.Stops), pr.Total, where))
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
	if r.Commit != "" {
		type link struct{ web, prefix string }
		seen := map[string]link{}
		for _, pr := range data.Steps {
			l, ok := seen[pr.Root]
			if !ok {
				l.web, l.prefix = rootGitHub(pr.Root, r.Commit)
				seen[pr.Root] = l
			}
			if l.web != "" {
				pr.Repo, pr.Prefix = l.web, l.prefix
				data.Commit = r.Commit
			}
			for _, h := range pr.Hops {
				hl, ok := seen[h.Root]
				if !ok {
					hl.web, hl.prefix = rootGitHub(h.Root, r.Commit)
					seen[h.Root] = hl
				}
				if hl.web != "" {
					h.Repo, h.Prefix = hl.web, hl.prefix
					data.Commit = r.Commit
				}
			}
		}
	}
	return cards, data
}
