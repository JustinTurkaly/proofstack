package record

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/backend"
)

// Formats a recording can be written in.
const (
	GIF = "gif"
	MP4 = "mp4"
	PNG = "png" // a folder of numbered screenshots
)

// Formats lists the formats, for help and errors.
var Formats = []string{GIF, MP4, PNG}

// DefaultMaxBytes is the default size cap: the largest picture the evidence
// page puts inline.
const DefaultMaxBytes = 5 << 20

// ErrNoFFmpeg says ffmpeg isn't installed.
var ErrNoFFmpeg = backend.MissingTool("recording as a GIF or MP4 needs ffmpeg on PATH (https://ffmpeg.org); --record png needs nothing more")

// Encoded is what Encode wrote.
type Encoded struct {
	Path       string // the file, or the folder for png; empty when dropped
	Bytes      int64
	DurationMs int64
	Frames     int
	Note       string // set when the recording was shortened or dropped
}

// Encode writes the frames, which are files in dir, as format to dest: a
// file for gif and mp4, a folder for png. It keeps the result under
// maxBytes by making it smaller; when even the smallest version is too big
// it writes nothing and says so in Note. A clip with pictures taken during
// its steps tries once more with only the steps' own pictures first.
func Encode(ctx context.Context, frames []Frame, dir, format, dest string, maxBytes int64) (Encoded, error) {
	out, err := encode(ctx, frames, dir, format, dest, maxBytes)
	if err != nil || out.Path != "" || format == PNG {
		return out, err
	}
	steps := slices.DeleteFunc(slices.Clone(frames), func(f Frame) bool { return f.Motion })
	if len(steps) == 0 || len(steps) == len(frames) {
		return out, nil
	}
	still, err := encode(ctx, steps, dir, format, dest, maxBytes)
	if err != nil || still.Path == "" {
		return out, err
	}
	still.Note = strings.TrimSpace("without the pointer and typing, which made it " + strings.TrimPrefix(out.Note, "dropped: ") + "; " + still.Note)
	return still, nil
}

func encode(ctx context.Context, frames []Frame, dir, format, dest string, maxBytes int64) (Encoded, error) {
	if len(frames) == 0 {
		return Encoded{}, fmt.Errorf("no frames to encode")
	}
	if maxBytes <= 0 {
		maxBytes = DefaultMaxBytes
	}
	var total int64
	for _, f := range frames {
		total += int64(f.MS)
	}
	if format == PNG {
		return encodePNG(frames, dir, dest, maxBytes, total)
	}
	ffmpeg, err := exec.LookPath("ffmpeg")
	if err != nil {
		return Encoded{}, ErrNoFFmpeg
	}
	list := filepath.Join(dir, "frames.ffconcat")
	if err := os.WriteFile(list, concatList(frames), 0o644); err != nil {
		return Encoded{}, err
	}
	widths := []int{960, 800, 640} // a GIF's size grows with its area
	if format == MP4 {
		widths = []int{Width, 960, 640}
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return Encoded{}, err
	}
	tmp := dest + ".part." + format
	defer os.Remove(tmp)
	var size int64
	for i, w := range widths {
		if err := ffmpegRun(ctx, ffmpeg, encodeArgs(format, list, tmp, w)); err != nil {
			return Encoded{}, err
		}
		fi, err := os.Stat(tmp)
		if err != nil {
			return Encoded{}, err
		}
		size = fi.Size()
		if size <= maxBytes {
			if err := os.Rename(tmp, dest); err != nil {
				return Encoded{}, err
			}
			out := Encoded{Path: dest, Bytes: size, DurationMs: total, Frames: len(frames)}
			if i > 0 {
				out.Note = fmt.Sprintf("made smaller (%d pixels wide) to stay under %s", w, mb(maxBytes))
			}
			return out, nil
		}
	}
	return Encoded{DurationMs: total, Frames: len(frames),
		Note: fmt.Sprintf("dropped: %s even at its smallest, over the %s cap", mb(size), mb(maxBytes))}, nil
}

// encodeArgs are ffmpeg's arguments for one try at width w.
func encodeArgs(format, list, out string, w int) []string {
	args := []string{"-hide_banner", "-loglevel", "error", "-y", "-f", "concat", "-safe", "0", "-i", list}
	if format == GIF {
		// One palette for the whole clip, built from what changes between
		// frames, keeps the UI's colours steady and the file small.
		vf := fmt.Sprintf("scale=%d:-1:flags=lanczos,split[a][b];[a]palettegen=max_colors=128:stats_mode=diff[p];"+
			"[b][p]paletteuse=dither=bayer:bayer_scale=5:diff_mode=rectangle", w)
		return append(args, "-vf", vf, "-fps_mode", "vfr", "-loop", "0", out)
	}
	vf := fmt.Sprintf("scale=%d:-2:flags=lanczos,fps=15,format=yuv420p", w)
	return append(args, "-vf", vf, "-c:v", "libx264", "-preset", "veryfast", "-crf", "28", "-movflags", "+faststart", "-an", out)
}

// concatList is an ffconcat script that shows each frame for its time.
// The last frame is listed twice: ffmpeg ignores the last duration.
func concatList(frames []Frame) []byte {
	var b bytes.Buffer
	b.WriteString("ffconcat version 1.0\n")
	for _, f := range frames {
		fmt.Fprintf(&b, "file '%s'\nduration %.3f\n", f.File, float64(f.MS)/1000)
	}
	fmt.Fprintf(&b, "file '%s'\n", frames[len(frames)-1].File)
	return b.Bytes()
}

func ffmpegRun(ctx context.Context, ffmpeg string, args []string) error {
	cmd := exec.CommandContext(ctx, ffmpeg, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("ffmpeg failed: %v: %s", err, lastLines(stderr.String(), 4))
	}
	return nil
}

// encodePNG copies the frames into dest as 001.png, 002.png and so on.
// Over the cap, it keeps only the frames held long enough to read.
func encodePNG(frames []Frame, dir, dest string, maxBytes, total int64) (Encoded, error) {
	sizeOf := func(fs []Frame) (int64, error) {
		var n int64
		for _, f := range fs {
			fi, err := os.Stat(filepath.Join(dir, f.File))
			if err != nil {
				return 0, err
			}
			n += fi.Size()
		}
		return n, nil
	}
	keep := frames
	size, err := sizeOf(keep)
	if err != nil {
		return Encoded{}, err
	}
	note := ""
	if size > maxBytes {
		keyed := slices.ContainsFunc(frames, func(f Frame) bool { return f.Key })
		keep = nil
		for _, f := range frames {
			if f.Key || (!keyed && f.MS > holdRoutine) {
				keep = append(keep, f)
			}
		}
		if size, err = sizeOf(keep); err != nil {
			return Encoded{}, err
		}
		if size > maxBytes || len(keep) == 0 {
			return Encoded{DurationMs: total, Frames: len(frames),
				Note: fmt.Sprintf("dropped: the screenshots come to %s, over the %s cap", mb(size), mb(maxBytes))}, nil
		}
		note = fmt.Sprintf("kept the %d key screenshots of %d to stay under %s", len(keep), len(frames), mb(maxBytes))
		total = 0
		for _, f := range keep {
			total += int64(f.MS)
		}
	}
	if err := os.RemoveAll(dest); err != nil {
		return Encoded{}, err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return Encoded{}, err
	}
	for i, f := range keep {
		if err := copyFile(filepath.Join(dir, f.File), filepath.Join(dest, fmt.Sprintf("%03d.png", i+1))); err != nil {
			return Encoded{}, err
		}
	}
	return Encoded{Path: dest, Bytes: size, DurationMs: total, Frames: len(keep), Note: note}, nil
}

func copyFile(from, to string) error {
	in, err := os.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(to)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

func mb(n int64) string {
	return strings.TrimSuffix(strings.TrimSuffix(fmt.Sprintf("%.1f", float64(n)/(1<<20)), "0"), ".") + " MB"
}
