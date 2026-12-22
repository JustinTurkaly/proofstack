package live

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
)

// TestMain lets the test binary be the driver: withDriver puts it on PATH.
func TestMain(m *testing.M) {
	if how := os.Getenv("FAKE_DRIVER"); how != "" {
		fakeDriver(how)
		return
	}
	os.Exit(m.Run())
}

func fakeDriver(how string) {
	switch how {
	case "old":
		fmt.Println(`{"driver":"live-driver/v0"}`)
		time.Sleep(time.Minute)
	case "deaf":
		fmt.Println(`{"driver":"live-driver/v1"}`)
		time.Sleep(time.Minute)
	case "broken":
		fmt.Fprintln(os.Stderr, "no sound card")
		os.Exit(3)
	}
	fmt.Println(`{"driver":"live-driver/v1"}`)
	in := bufio.NewScanner(os.Stdin)
	for in.Scan() {
		var r Request
		_ = json.Unmarshal(in.Bytes(), &r)
		switch {
		case r.Do == "open" && r.Params["token"] == "bad":
			fmt.Printf(`{"id":%d,"refused":{"reason":"unauthorized"}}`+"\n", r.ID)
		case r.Do == "open" && r.Params["token"] == "slow":
		case r.Do == "open":
			// Someone was there before the open is answered.
			fmt.Printf(`{"client":%q,"event":"joined","payload":{"who":"early"}}`+"\n", r.Client)
			fmt.Printf(`{"id":%d}`+"\n", r.ID)
		case r.Text == "die":
			fmt.Fprintln(os.Stderr, "out of memory")
			os.Exit(1)
		case r.Text == "garble":
			fmt.Println("not json")
		case r.Text == "end":
			fmt.Printf(`{"id":%d}`+"\n", r.ID)
			fmt.Printf(`{"client":%q,"ended":"room closed"}`+"\n", r.Client)
			fmt.Printf(`{"client":%q,"event":"heard"}`+"\n", r.Client)
		case r.Text == "no":
			fmt.Printf(`{"id":%d,"error":"nothing to caption"}`+"\n", r.ID)
		case r.Do == "play":
			fmt.Printf(`{"id":%d}`+"\n", r.ID)
			fmt.Printf(`{"client":%q,"event":"heard","payload":{"tone":%d,"ms":%d}}`+"\n", r.Client, r.Tone, r.Ms)
		default:
			fmt.Printf(`{"id":%d}`+"\n", r.ID)
		}
	}
}

func withDriver(t *testing.T, how string) *Session {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("the fake driver is a shell script")
	}
	dir := t.TempDir()
	script := fmt.Sprintf("#!/bin/sh\nFAKE_DRIVER=%s exec '%s'\n", how, os.Args[0])
	if err := os.WriteFile(filepath.Join(dir, "prooflive-livekit"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir+":"+os.Getenv("PATH"))
	s := New()
	t.Cleanup(s.Close)
	return s
}

func call(client, token string) plan.LiveAction {
	return plan.LiveAction{Do: plan.DoOpen, Client: client, Protocol: plan.ProtocolLiveKit, URL: "ws://x", Query: []plan.Pair{{Name: "token", Value: token}}}
}

func events(s *Session) string {
	var out []string
	for _, r := range s.Records() {
		out = append(out, r.Client+" "+r.Dir+" "+r.Event)
	}
	return strings.Join(out, ", ")
}

func TestDriverCall(t *testing.T) {
	s := withDriver(t, "ok")
	for _, a := range []plan.LiveAction{call("ana", "t"), {Do: plan.DoPlay, Client: "ana", Tone: 440}} {
		if err := do(t, s, a); err != nil {
			t.Fatal(err)
		}
	}
	heard := waitFor(t, s, "heard")
	if got := fmt.Sprint(heard.Payload); got != "map[ms:1000 tone:440]" {
		t.Errorf("heard %s; an ms left out should be the default", got)
	}
	if err := do(t, s, plan.LiveAction{Do: plan.DoSend, Client: "ana", Text: "no"}); err == nil || !strings.Contains(err.Error(), "ana could not send: nothing to caption") {
		t.Errorf("send: %v", err)
	}
	if err := do(t, s, plan.LiveAction{Do: plan.DoClose, Client: "ana"}); err != nil {
		t.Fatal(err)
	}
	// What was heard before the open was answered comes after "opened".
	if got, want := events(s), "ana state opened, ana in joined, ana out play, ana in heard, ana out , ana state closed"; got != want {
		t.Errorf("records\n got %s\nwant %s", got, want)
	}
	_ = do(t, s, plan.LiveAction{Do: plan.DoOpen, Client: "zed", URL: "http://127.0.0.1:1"})
	if got := fmt.Sprint(s.InCall()); got != "[ana]" {
		t.Errorf("in a call: %s", got)
	}
}

func TestDriverRefusal(t *testing.T) {
	s := withDriver(t, "ok")
	err := do(t, s, call("ana", "bad"))
	r := waitFor(t, s, Refused)
	if got := fmt.Sprint(r.Payload); got != "map[reason:unauthorized]" {
		t.Errorf("payload %s, err %v", got, err)
	}
}

func TestDriverEndsAConnection(t *testing.T) {
	s := withDriver(t, "ok")
	_ = do(t, s, call("ana", "t"))
	_ = do(t, s, plan.LiveAction{Do: plan.DoSend, Client: "ana", Text: "end"})
	r := waitFor(t, s, Closed)
	if got := fmt.Sprint(r.Payload); got != "map[by:server reason:room closed]" {
		t.Error(got)
	}
	_ = do(t, s, call("ben", "t")) // answered after ana's late "heard"
	if strings.Contains(events(s), "ana in heard") {
		t.Error("ana heard something after her connection ended")
	}
}

func TestDriverDies(t *testing.T) {
	for text, want := range map[string]string{"die": "exit status 1, saying: out of memory", "garble": "wrote a line that isn't JSON"} {
		t.Run(text, func(t *testing.T) {
			s := withDriver(t, "ok")
			_ = do(t, s, call("ana", "t"))
			if err := do(t, s, plan.LiveAction{Do: plan.DoSend, Client: "ana", Text: text}); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("send: %v, want %q", err, want)
			}
			waitFor(t, s, Dropped)
			// The next open starts another.
			if err := do(t, s, call("ben", "t")); err != nil {
				t.Errorf("open after the driver died: %v", err)
			}
		})
	}
}

// A driver that reads nothing can't hold a step past its time, nor can one
// whose child process keeps its output open.
func TestDriverStuck(t *testing.T) {
	s := withDriver(t, "deaf")
	a := call("ana", strings.Repeat("x", 200<<10))
	start := time.Now()
	if err := do(t, s, a); err == nil || !strings.Contains(err.Error(), "didn't answer in time") {
		t.Errorf("open: %v", err)
	}
	s.Close()
	if took := time.Since(start); took > 2500*time.Millisecond {
		t.Errorf("a one second step took %s", took)
	}
}

func TestDriverIsAWrapper(t *testing.T) {
	s := withDriver(t, "deaf")
	bin := filepath.Join(strings.Split(os.Getenv("PATH"), ":")[0], "prooflive-livekit")
	if err := os.WriteFile(bin, []byte(fmt.Sprintf("#!/bin/sh\nFAKE_DRIVER=deaf '%s'\n:\n", os.Args[0])), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = do(t, s, call("ana", "t"))
	closed := make(chan struct{})
	go func() { s.Close(); close(closed) }()
	select {
	case <-closed:
	case <-time.After(6 * time.Second):
		t.Fatal("Close is stuck")
	}
}

func TestDriverNeverStarts(t *testing.T) {
	for how, want := range map[string]string{"old": `speaks "live-driver/v0"`, "broken": "exit status 3, saying: no sound card"} {
		t.Run(how, func(t *testing.T) {
			if err := do(t, withDriver(t, how), call("ana", "t")); err == nil || !strings.Contains(err.Error(), want) {
				t.Errorf("open: %v, want %q", err, want)
			}
		})
	}
	t.Run("missing", func(t *testing.T) {
		t.Setenv("PATH", t.TempDir())
		if err := do(t, New(), call("ana", "t")); err == nil || !strings.Contains(err.Error(), "needs the program prooflive-livekit on PATH") {
			t.Errorf("open: %v", err)
		}
	})
}
