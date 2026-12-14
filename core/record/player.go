package record

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/backend"
)

// Player is the program that plays a storyboard in a browser. By default
// it is the Playwright adapter, proofstack-playwright; PROOFSTACK_RECORDER
// names another program that speaks the same `record` command.
const Player = "proofstack-playwright"

// The window the player records, in CSS pixels.
const (
	Width  = 1280
	Height = 800
)

// ErrNoPlayer says the player isn't installed.
var ErrNoPlayer = backend.MissingTool("recording needs the Playwright adapter: proofstack-playwright is not on PATH (see adapters/playwright/README.md)")

// Frame is one screenshot and how long it shows, in milliseconds.
type Frame struct {
	File string `json:"file"`
	MS   int    `json:"ms"`
	// Key marks a frame to keep when a folder of screenshots is over its
	// cap. A UI clip sets it; the evidence walkthrough keeps the frames held
	// longer than a routine step instead.
	Key bool `json:"-"`
	// Motion marks a picture taken during a step. A clip over its cap
	// drops these before it gives up.
	Motion bool `json:"-"`
}

// reFrame is the only shape of frame name accepted: a plain PNG file name.
var reFrame = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*\.png$`)

// playRequest is what the player reads on stdin.
type playRequest struct {
	Page    string   `json:"page"` // absolute path of the page to open
	Out     string   `json:"out"`  // absolute folder for the screenshots
	Width   int      `json:"width"`
	Height  int      `json:"height"`
	Actions []Action `json:"actions"`
}

// playResult is what the player writes on stdout.
type playResult struct {
	Frames []Frame `json:"frames"`
}

// FindPlayer returns the player's path, or ErrNoPlayer.
func FindPlayer() (string, error) {
	name := Player
	if env := strings.TrimSpace(os.Getenv("PROOFSTACK_RECORDER")); env != "" {
		name = env
	}
	p, err := exec.LookPath(name)
	if err != nil {
		return "", ErrNoPlayer
	}
	return p, nil
}

// Play opens page in the player, follows the storyboard and returns the
// screenshots, written to out. The player exits 3 when its browser is
// missing; that comes back as a missing-tool error.
func Play(ctx context.Context, player, page, out string, acts []Action) ([]Frame, error) {
	page, err := filepath.Abs(page)
	if err != nil {
		return nil, err
	}
	if out, err = filepath.Abs(out); err != nil {
		return nil, err
	}
	in, err := json.Marshal(playRequest{Page: page, Out: out, Width: Width, Height: Height, Actions: acts})
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, player, "record")
	cmd.Stdin = bytes.NewReader(in)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		msg := lastLines(stderr.String(), 6)
		var ee *exec.ExitError
		if errors.As(err, &ee) && ee.ExitCode() == 3 {
			return nil, backend.MissingTool("recording needs a browser: " + msg)
		}
		return nil, fmt.Errorf("%s record failed: %v: %s", filepath.Base(player), err, msg)
	}
	var res playResult
	dec := json.NewDecoder(&stdout)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&res); err != nil {
		return nil, fmt.Errorf("%s record wrote no frame list: %v", filepath.Base(player), err)
	}
	if len(res.Frames) == 0 {
		return nil, fmt.Errorf("%s record took no screenshots", filepath.Base(player))
	}
	for i, f := range res.Frames {
		// Frames must be plain files in out, so a player can't point the
		// encoder at other files on the machine.
		if !reFrame.MatchString(f.File) {
			return nil, fmt.Errorf("%s record named frame %d %q: frames must be PNG files in the output folder", filepath.Base(player), i+1, f.File)
		}
		if f.MS <= 0 {
			res.Frames[i].MS = 100
		}
	}
	return res.Frames, nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
