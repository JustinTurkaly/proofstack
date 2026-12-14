package record

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// A UI recording shows the product itself: the tests take a screenshot of
// the browser after each step, and a few more while a step clicks or types,
// so the clip shows the pointer moving and the text going in. Each scenario
// becomes a clip. A back end
// that can do this (the Playwright adapter's spec runtime) is told the
// folder in PROOFSTACK_RECORD_DIR, writes the screenshots there, and lists
// them, one JSON object a line, in ShotsFile.

// Environment variables a back end reads when a run is recorded.
const (
	EnvRecordDir  = "PROOFSTACK_RECORD_DIR"
	EnvSecretVars = "PROOFSTACK_SECRET_VARS" // a JSON array of the names of secret variables
)

// ShotsFile lists the screenshots in the record folder.
const ShotsFile = "frames.jsonl"

// Shot is one screenshot a test took: after a step, or during one.
type Shot struct {
	Scenario string `json:"scenario"`
	Step     string `json:"step"`
	Status   string `json:"status"` // passed or failed after a step; running during one
	File     string `json:"file"`
	Caption  string `json:"caption,omitempty"`
	Masked   int    `json:"masked,omitempty"` // fields and texts hidden because they held a secret
	// MS is set on a picture taken during a step, such as the pointer on its
	// way to a button or a field half typed: the clip shows it this long.
	MS int `json:"ms,omitempty"`
}

// Motion says whether the shot was taken during a step.
func (s Shot) Motion() bool { return s.MS > 0 }

// How long a picture taken during a step may show, in milliseconds.
const (
	motionMin = 20
	motionMax = 2000
)

// How long a UI clip shows each screenshot, in milliseconds.
const (
	uiHoldFirst   = 1500 // the scenario's first screen
	uiHoldRoutine = 900  // a step shown in passing
)

// ReadShots reads the screenshots listed in dir's ShotsFile, in the order
// they were taken. No file means no screenshots. A line naming anything but
// a PNG file in dir is refused, so a test can't point the encoder at other
// files on the machine.
func ReadShots(dir string) ([]Shot, error) {
	f, err := os.Open(filepath.Join(dir, ShotsFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Shot
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for n := 1; sc.Scan(); n++ {
		if len(sc.Bytes()) == 0 {
			continue
		}
		var s Shot
		if err := json.Unmarshal(sc.Bytes(), &s); err != nil {
			return nil, fmt.Errorf("%s line %d: %v", ShotsFile, n, err)
		}
		if !reFrame.MatchString(s.File) {
			return nil, fmt.Errorf("%s line %d names %q: screenshots must be PNG files in the record folder", ShotsFile, n, s.File)
		}
		if _, err := os.Stat(filepath.Join(dir, s.File)); err != nil {
			continue // the test listed it but the picture never got written
		}
		out = append(out, s)
	}
	return out, sc.Err()
}

// Clip is one scenario's screenshots, in the order taken, with how long
// each shows. A picture taken during a step shows for the time the test
// gave it. A step's own picture, taken when it ends, shows key steps long
// enough to read, a failed one longest, the rest in passing. Key steps are
// the ones the plan marks critical, directly or through their scenario, and
// failed ones; when the plan marks nothing critical, the scenario's first
// step is key too.
func Clip(shots []Shot, p *plan.Plan) []Frame {
	critical, marked := criticalSteps(p)
	frames := make([]Frame, 0, len(shots))
	first := -1 // the first step's picture
	for _, s := range shots {
		if s.Motion() {
			frames = append(frames, Frame{File: s.File, MS: min(max(s.MS, motionMin), motionMax), Motion: true})
			continue
		}
		isFirst := first < 0
		if isFirst {
			first = len(frames)
		}
		f := Frame{File: s.File, MS: uiHoldRoutine}
		switch {
		case s.Status == run.Failed:
			f.MS, f.Key = holdFailed, true
		case critical[s.Step] || (!marked && isFirst):
			f.MS, f.Key = holdKey, true
		case isFirst:
			f.MS = uiHoldFirst
		}
		frames = append(frames, f)
	}
	// A folder of screenshots over its cap keeps the key frames, so a clip
	// with none keeps its first step's picture.
	if len(frames) > 0 && !slices.ContainsFunc(frames, func(f Frame) bool { return f.Key }) {
		frames[max(first, 0)].Key = true
	}
	return frames
}

// ByScenario groups shots by scenario, in the order the report lists the
// scenarios. Shots of a scenario the report doesn't have are left out.
func ByScenario(shots []Shot, r *run.Report) [][]Shot {
	idx := map[string]int{}
	for i, sc := range r.Scenarios {
		idx[sc.ID] = i
	}
	groups := make([][]Shot, len(r.Scenarios))
	for _, s := range shots {
		if i, ok := idx[s.Scenario]; ok {
			groups[i] = append(groups[i], s)
		}
	}
	return groups
}
