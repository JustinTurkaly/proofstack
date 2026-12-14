package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/record"
	"github.com/JustinTurkaly/proofstack/core/run"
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
	// An older recording goes first, so a failed attempt never leaves it
	// looking like this run's.
	if err := os.RemoveAll(dest); err != nil {
		return err
	}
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

// describeRecording says in one line what run --record made.
func describeRecording(rec run.Recording) string {
	if rec.Path == "" {
		return "Recording " + rec.Note
	}
	line := fmt.Sprintf("Recorded a %.0fs walkthrough to %s", float64(rec.DurationMs)/1000, filepath.FromSlash(rec.Path))
	if rec.Note != "" {
		line += " (" + rec.Note + ")"
	}
	return line
}
