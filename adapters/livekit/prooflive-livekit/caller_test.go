package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func said(t *testing.T) *bytes.Buffer {
	t.Helper()
	var b bytes.Buffer
	was := out
	out = json.NewEncoder(&b)
	t.Cleanup(func() { out = was })
	return &b
}

// A caption still on its way when a participant leaves must not turn up in
// the call it joins next.
func TestNothingAfterLeaving(t *testing.T) {
	b := said(t)
	c := &caller{name: "ana"}
	c.caption("ben", "late words", true, 1)
	c.mu.Lock()
	c.leaving = true
	c.mu.Unlock()
	time.Sleep(3 * inOrder)
	outMu.Lock()
	defer outMu.Unlock()
	if b.Len() > 0 {
		t.Errorf("after leaving, it said %s", b)
	}
}

func TestCaptionsInOrder(t *testing.T) {
	b := said(t)
	c := &caller{name: "ana"}
	c.caption("ben", "second", true, 2)
	c.caption("ben", "first", false, 1)
	time.Sleep(3 * inOrder)
	outMu.Lock()
	defer outMu.Unlock()
	if got := b.String(); strings.Index(got, "first") > strings.Index(got, "second") || !strings.Contains(got, "first") {
		t.Errorf("said %s", got)
	}
}

func TestDataKeepsItsNumbers(t *testing.T) {
	for in, want := range map[string]string{`{"id":9007199254740993}`: `{"id":9007199254740993}`, `hello`: `"hello"`} {
		b, err := json.Marshal(decode([]byte(in)))
		if err != nil || string(b) != want {
			t.Errorf("%s came out as %s, %v", in, b, err)
		}
	}
}
