package gallery

import (
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func save(t *testing.T, path string, c color.Color, level png.CompressionLevel) {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, 8, 6))
	for x := range 8 {
		for y := range 6 {
			img.Set(x, y, c)
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := (&png.Encoder{CompressionLevel: level}).Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

var (
	red  = color.RGBA{200, 0, 0, 255}
	blue = color.RGBA{0, 0, 200, 255}
)

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestReadNamesPicturesByTheirFiles(t *testing.T) {
	dir := t.TempDir()
	save(t, filepath.Join(dir, "cart", "nothing-in_it.png"), red, png.DefaultCompression)
	save(t, filepath.Join(dir, "a.png"), red, png.DefaultCompression)
	save(t, filepath.Join(dir, ".old", "b.png"), red, png.DefaultCompression)
	g, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(g.Pictures) != 2 || g.Pictures[0].Group != "Pictures" || g.Pictures[1].Group != "Cart" || g.Pictures[1].Name != "Nothing in it" || g.Pictures[1].Width != 8 {
		t.Errorf("got %+v %+v", g.Pictures[0], g.Pictures[1])
	}
}

func TestReadKeepsTheListsOrderThenTheRest(t *testing.T) {
	dir := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		save(t, filepath.Join(dir, n+".png"), red, png.DefaultCompression)
	}
	write(t, filepath.Join(dir, ListFile), `{"title":"Screens","pictures":[{"file":"c.png","group":"Last","name":"See"},{"file":"b.png"}]}`)
	g, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range g.Pictures {
		got = append(got, p.Name)
	}
	if g.Title != "Screens" || strings.Join(got, " ") != "See B A" {
		t.Errorf("got %q %v", g.Title, got)
	}
}

func TestReadRefusesAListItCannotFollow(t *testing.T) {
	for name, list := range map[string]string{
		"not there":  `{"pictures":[{"file":"none.png"}]}`,
		"twice":      `{"pictures":[{"file":"a.png"},{"file":"a.png"}]}`,
		"outside":    `{"pictures":[{"file":"../a.png"}]}`,
		"not JSON":   `{`,
		"not a file": `{"pictures":[{"file":""}]}`,
	} {
		dir := t.TempDir()
		save(t, filepath.Join(dir, "a.png"), red, png.DefaultCompression)
		write(t, filepath.Join(dir, ListFile), list)
		if _, err := Read(dir); !errors.Is(err, ErrBadList) {
			t.Errorf("%s: got %v", name, err)
		}
	}
}

func TestReadLeavesOutLinks(t *testing.T) {
	dir := t.TempDir()
	save(t, filepath.Join(dir, "a.png"), red, png.DefaultCompression)
	if err := os.Symlink(filepath.Join(dir, "a.png"), filepath.Join(dir, "b.png")); err != nil {
		t.Skip(err)
	}
	if g, err := Read(dir); err != nil || len(g.Pictures) != 1 {
		t.Errorf("got %v, %v", g, err)
	}
}

// fakeAdapter answers every pair the same way.
func fakeAdapter(t *testing.T, answer string) {
	t.Helper()
	dir := t.TempDir()
	script := "#!/bin/sh\n[ \"$1\" = compare ] || exit 2\ncat > /dev/null\necho '{\"results\":[" + answer + "]}'\n"
	if err := os.WriteFile(filepath.Join(dir, Adapter), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+string(os.PathListSeparator)+os.Getenv("PATH"))
}

func twoFolders(t *testing.T) (before, after string) {
	before, after = t.TempDir(), t.TempDir()
	save(t, filepath.Join(before, "same.png"), red, png.NoCompression)
	save(t, filepath.Join(after, "same.png"), red, png.BestCompression)
	save(t, filepath.Join(before, "moved.png"), red, png.DefaultCompression)
	save(t, filepath.Join(after, "moved.png"), blue, png.DefaultCompression)
	save(t, filepath.Join(before, "gone.png"), red, png.DefaultCompression)
	save(t, filepath.Join(after, "new.png"), red, png.DefaultCompression)
	return before, after
}

func TestCompareSortsPicturesByWhatHappenedToThem(t *testing.T) {
	for _, c := range []struct {
		answer    string
		threshold float64
		status    string
		change    string
	}{
		{`{"same":false,"pixels":48}`, 0, Changed, "48 pixels"},
		{`{"same":false,"pixels":1}`, 0, Changed, "1 pixel"},
		{`{"same":false,"pixels":9,"note":"was 8 by 6, is 9 by 6"}`, 0, Changed, "was 8 by 6, is 9 by 6"},
		{`{"same":true}`, 0, Changed, "too little to mark"},
		{`{"same":true}`, 0.2, Same, ""},
	} {
		before, after := twoFolders(t)
		fakeAdapter(t, c.answer)
		g, err := Read(after)
		if err != nil {
			t.Fatal(err)
		}
		if err := g.Compare(context.Background(), before, t.TempDir(), c.threshold); err != nil {
			t.Fatal(err)
		}
		got := map[string]string{}
		for _, p := range g.Pictures {
			got[p.File] = p.Status
			if p.File == "moved.png" && p.Change != c.change {
				t.Errorf("%s: change is %q, not %q", c.answer, p.Change, c.change)
			}
		}
		want := map[string]string{"same.png": Same, "moved.png": c.status, "new.png": New, "gone.png": Gone}
		for f, s := range want {
			if got[f] != s {
				t.Errorf("%s: %s is %q, not %q", c.answer, f, got[f], s)
			}
		}
	}
}

func TestCompareSaysWhenTheAdapterIsMissing(t *testing.T) {
	before, after := twoFolders(t)
	t.Setenv("PATH", t.TempDir())
	g, err := Read(after)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Compare(context.Background(), before, t.TempDir(), 0); !errors.Is(err, ErrNoAdapter) {
		t.Errorf("got %v", err)
	}
}

func TestWriteReplacesAGalleryAndNothingElse(t *testing.T) {
	dir, out := t.TempDir(), filepath.Join(t.TempDir(), "page")
	save(t, filepath.Join(dir, "50% #1?.png"), red, png.DefaultCompression)
	g, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	g.Title = "<b>Screens</b>"
	for range 2 {
		if err := g.Write(out); err != nil {
			t.Fatal(err)
		}
	}
	page, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(page), `src="after/50%25%20%231%3F.png"`) || strings.Contains(string(page), "<b>Screens") {
		t.Error("the page doesn't escape names")
	}
	var saved Gallery
	b, err := os.ReadFile(filepath.Join(out, RecordFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &saved); err != nil || len(saved.Pictures) != 1 {
		t.Errorf("got %v, %v", saved, err)
	}
	for name, record := range map[string]string{"no record": "", "their own record": `{"photos":[]}`, "not JSON": "x"} {
		other := t.TempDir()
		kept := filepath.Join(other, "before", "notes.txt")
		if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, kept, "keep")
		if record != "" {
			write(t, filepath.Join(other, RecordFile), record)
		}
		if err := g.Write(other); !errors.Is(err, ErrNotOurs) {
			t.Errorf("%s: got %v", name, err)
		}
		if b, err := os.ReadFile(kept); err != nil || string(b) != "keep" {
			t.Errorf("%s: the file that was there is now %q, %v", name, b, err)
		}
	}
}

func TestPictureIDsNeverMeetThePagesOwn(t *testing.T) {
	dir := t.TempDir()
	names := []string{"moved", "picture", "view", "group-1", "東京", "大阪"}
	for _, n := range names {
		save(t, filepath.Join(dir, n+".png"), red, png.DefaultCompression)
	}
	g, err := Read(dir)
	if err != nil {
		t.Fatal(err)
	}
	g.name()
	page, err := g.Page()
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range g.Pictures {
		if n := strings.Count(string(page), `id="`+p.ID+`"`); n != 1 || !strings.HasPrefix(p.ID, "shot") {
			t.Errorf("%s has the id %q, %d times", p.File, p.ID, n)
		}
	}
}

func TestReadFollowsALinkToTheFolderItself(t *testing.T) {
	dir := t.TempDir()
	save(t, filepath.Join(dir, "a.png"), red, png.DefaultCompression)
	link := filepath.Join(t.TempDir(), "latest")
	if err := os.Symlink(dir, link); err != nil {
		t.Skip(err)
	}
	if g, err := Read(link); err != nil || len(g.Pictures) != 1 {
		t.Errorf("got %v, %v", g, err)
	}
}

func TestReadRefusesACutOffPicture(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "a.png")
	save(t, path, red, png.DefaultCompression)
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	write(t, path, string(b[:len(b)-14]))
	if _, err := Read(dir); !errors.Is(err, ErrBadList) || !strings.Contains(err.Error(), "cut off") {
		t.Errorf("got %v", err)
	}
}
