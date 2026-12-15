package explain

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
)

var areas = []Area{
	{Area: "Books", About: "the shelf", Capabilities: []Capability{
		{Command: "add", Usage: "lib add TITLE", About: "put a book on the shelf"},
		{Command: "lend", Usage: "lib lend TITLE --to NAME", About: "lend a book out, blocking it for others"},
	}},
	{Area: "For agents", About: "JSON everywhere", Capabilities: []Capability{
		{Command: "explain", Usage: "lib explain [TOPIC]", About: "this list"},
	}},
}

func TestFilter(t *testing.T) {
	if got := Filter(areas, ""); !reflect.DeepEqual(got, areas) {
		t.Errorf("an empty topic should keep everything, got %v", got)
	}
	if got := Filter(areas, "books"); len(got) != 1 || len(got[0].Capabilities) != 2 {
		t.Errorf("an area's name keeps the whole area, got %v", got)
	}
	got := Filter(areas, "LEND")
	if len(got) != 1 || len(got[0].Capabilities) != 1 || got[0].Capabilities[0].Command != "lend" {
		t.Errorf("a command keeps only its capability, case ignored, got %v", got)
	}
	if got := Filter(areas, "locking"); len(got) != 0 {
		t.Errorf("nothing should match, got %v", got)
	}
	// A match starts at a word: "lock" isn't in "blocking".
	if got := Filter(areas, "lock"); len(got) != 0 {
		t.Errorf("lock matched inside a word: %v", got)
	}
	if Count(areas) != 3 {
		t.Errorf("Count = %d, want 3", Count(areas))
	}
}

func TestWithToolsAndWrite(t *testing.T) {
	got := WithTools(areas, map[string]string{"lend": "lend_book"})
	if got[0].Capabilities[1].MCPTool != "lend_book" || got[0].Capabilities[0].MCPTool != "" {
		t.Errorf("tools not filled: %+v", got[0].Capabilities)
	}
	if areas[0].Capabilities[1].MCPTool != "" {
		t.Error("WithTools changed the registry it was given")
	}
	var b bytes.Buffer
	Write(&b, Doc{Tool: "lib", About: "a library", Count: 3, Areas: got, More: []string{"lib guide"}})
	for _, want := range []string{"lib: a library\n", "3 things it can do", "\nBooks: the shelf\n", "  lib lend TITLE --to NAME\n      lend a book out", "\nlib guide\n"} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("Write is missing %q:\n%s", want, b.String())
		}
	}
}

func TestFlagsAndWords(t *testing.T) {
	if got := Flags("x run [--vars FILE] -o F --replay SVC=127.0.0.1:1 --profile P | --requires FILE [-addr :1]"); !reflect.DeepEqual(got, []string{"vars", "o", "replay", "profile", "requires", "addr"}) {
		t.Errorf("Flags = %v", got)
	}
	if got := Flags("x exec -- CMD"); len(got) != 0 {
		t.Errorf("-- is not a flag: %v", got)
	}
	if got := Words("x spec read [--strict] FILE"); !reflect.DeepEqual(got, []string{"spec", "read"}) {
		t.Errorf("Words = %v", got)
	}
	if got := Words("x status [DIR]"); !reflect.DeepEqual(got, []string{"status"}) {
		t.Errorf("Words = %v", got)
	}
}

func TestDispatched(t *testing.T) {
	got, err := Dispatched("testdata/cli.go.txt", "dispatch")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"help", "-h", "add", "lend"}) {
		t.Errorf("Dispatched = %v", got)
	}
	if _, err := Dispatched("testdata/cli.go.txt", "other"); err == nil {
		t.Error("want an error for a function with no switch on cmd")
	}
}
