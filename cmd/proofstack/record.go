package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/record"
	"github.com/JustinTurkaly/proofstack/core/run"
	"github.com/JustinTurkaly/proofstack/core/style"
)

// recordingsDir is where run --record keeps recordings, inside the test folder.
var recordingsDir = filepath.Join(".proofstack", "recordings")

// checkRecordFormat refuses a --record value Proofstack can't write.
func checkRecordFormat(format string) error {
	if format == "" || slices.Contains(record.Formats, format) {
		return nil
	}
	return badInput("use --record "+strings.Join(record.Formats, ", --record "), "unknown recording format %q", format)
}

// recordWalkthrough films the evidence page at page as a walkthrough of the
// run, saves it under dir's .proofstack/recordings, and adds it to r.
func recordWalkthrough(ctx context.Context, dir, page, format string, maxBytes int64, r *run.Report, p *plan.Plan) error {
	player, err := record.FindPlayer()
	if err != nil {
		return err
	}
	frames, err := os.MkdirTemp("", "proofstack-frames-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(frames)
	name := "walkthrough"
	if format != record.PNG {
		name += "." + format
	}
	rel := filepath.Join(recordingsDir, name)
	dest := filepath.Join(dir, rel)
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	shots, err := record.Play(ctx, player, page, frames, record.Walkthrough(r, p))
	if err != nil {
		return err
	}
	enc, err := record.Encode(ctx, shots, frames, format, dest, maxBytes)
	if err != nil {
		return err
	}
	rec := run.Recording{Kind: run.RecordEvidence, Format: format, Bytes: enc.Bytes, DurationMs: enc.DurationMs, Frames: enc.Frames, Note: enc.Note}
	if enc.Path != "" {
		rec.Path = filepath.ToSlash(rel)
	}
	r.Recordings = append(r.Recordings, rec)
	return nil
}

// recordRun makes run --record's recordings. When the tests took
// screenshots of the browser (shotsDir), each scenario becomes a clip of
// the product's own screens. Otherwise it films the evidence page, written
// to page first.
func recordRun(ctx context.Context, dir, page, shotsDir string, secrets []string, format string, maxBytes int64, r *run.Report, p *plan.Plan, gaps []string, st *style.Style) error {
	// Older recordings go first, so a failed attempt never leaves one
	// looking like this run's. Not through a link: that could point anywhere.
	if fi, err := os.Lstat(filepath.Join(dir, ".proofstack")); err == nil && fi.Mode()&os.ModeSymlink != 0 {
		return fmt.Errorf("%s is a symbolic link; make it a plain folder to record", filepath.Join(dir, ".proofstack"))
	}
	if err := os.RemoveAll(filepath.Join(dir, recordingsDir)); err != nil {
		return err
	}
	shots, err := record.ReadShots(shotsDir)
	if err != nil {
		return err
	}
	if len(shots) > 0 {
		return recordUI(ctx, dir, shotsDir, secrets, format, maxBytes, shots, r, p)
	}
	if err := writeEvidence(page, r, p, gaps, dir, st); err != nil {
		return err
	}
	if err := recordWalkthrough(ctx, dir, page, format, maxBytes, r, p); err != nil {
		return err
	}
	if hasUISteps(p) {
		// Tests emitted before Proofstack could record the browser don't
		// take screenshots; say so rather than quietly film the page.
		rec := &r.Recordings[len(r.Recordings)-1]
		rec.Note = strings.TrimSpace(rec.Note + " The browser tests took no screenshots, so this films the evidence page instead; emit them again with this version of Proofstack to record the browser.")
	}
	return nil
}

// recordUI makes one clip per scenario from the tests' screenshots, and
// keeps the list of screenshots beside them as shots.jsonl.
func recordUI(ctx context.Context, dir, shotsDir string, secrets []string, format string, maxBytes int64, shots []record.Shot, r *run.Report, p *plan.Plan) error {
	if err := os.MkdirAll(filepath.Join(dir, recordingsDir), 0o755); err != nil {
		return err
	}
	for i, group := range record.ByScenario(shots, r) {
		if len(group) == 0 {
			continue
		}
		sc := r.Scenarios[i]
		name := fmt.Sprintf("%02d-%s", i+1, fileSlug(sc.ID))
		if format != record.PNG {
			name += "." + format
		}
		rel := filepath.Join(recordingsDir, name)
		enc, err := record.Encode(ctx, record.Clip(group, p), shotsDir, format, filepath.Join(dir, rel), maxBytes)
		if err != nil {
			return fmt.Errorf("recording %s: %w", sc.ID, err)
		}
		rec := run.Recording{Kind: run.RecordUI, Scenario: sc.ID, Format: format, Bytes: enc.Bytes, DurationMs: enc.DurationMs, Frames: enc.Frames, Note: enc.Note}
		if enc.Path != "" {
			rec.Path = filepath.ToSlash(rel)
		}
		r.Recordings = append(r.Recordings, rec)
	}
	return writeShotsList(shots, secrets, filepath.Join(dir, recordingsDir, "shots.jsonl"))
}

// writeShotsList keeps the list of screenshots: which step each shows, its
// caption, and how many fields were hidden because they held a secret.
// Captions are masked again here, the way the run is, in case the test's
// own masking missed a form of a secret, such as an escaped one.
func writeShotsList(shots []record.Shot, secrets []string, to string) error {
	m := run.NewMasker(secrets)
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	for _, s := range shots {
		s.Caption = m.Text(s.Caption)
		if err := enc.Encode(s); err != nil {
			return err
		}
	}
	return os.WriteFile(to, b.Bytes(), 0o644)
}

func hasUISteps(p *plan.Plan) bool {
	if p == nil {
		return false
	}
	for _, sc := range p.Scenarios {
		for _, st := range sc.Steps {
			if st.Kind == plan.KindUI {
				return true
			}
		}
	}
	return false
}

var reNotSlug = regexp.MustCompile(`[^a-z0-9]+`)

// fileSlug makes an id safe as part of a file name.
func fileSlug(id string) string {
	s := strings.Trim(reNotSlug.ReplaceAllString(strings.ToLower(id), "-"), "-")
	if s == "" {
		return "scenario"
	}
	return s
}

// describeRecording says in one line what run --record made.
func describeRecording(rec run.Recording) string {
	if rec.Path == "" {
		if rec.Scenario != "" {
			return "Recording of " + rec.Scenario + " " + rec.Note
		}
		return "Recording " + rec.Note
	}
	what := "walkthrough"
	if rec.Scenario != "" {
		what = "clip of " + rec.Scenario
	}
	line := fmt.Sprintf("Recorded a %.0fs %s to %s", float64(rec.DurationMs)/1000, what, filepath.FromSlash(rec.Path))
	if rec.Note != "" {
		line += " (" + rec.Note + ")"
	}
	return line
}
