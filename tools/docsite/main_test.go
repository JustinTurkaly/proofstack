package main

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestStripIgnoresSourceAndLines(t *testing.T) {
	ears := json.RawMessage(`{"source":{"format":"ears"},"requirements":[{"id":"REQ-1","line":7,"text":"x"}]}`)
	gherkin := json.RawMessage(`{"source":{"format":"gherkin"},"requirements":[{"id":"REQ-1","line":18,"text":"x"}]}`)
	if !reflect.DeepEqual(strip(ears), strip(gherkin)) {
		t.Fatal("specs that differ only in source and line numbers should match")
	}
	other := json.RawMessage(`{"requirements":[{"id":"REQ-1","text":"y"}]}`)
	if reflect.DeepEqual(strip(ears), strip(other)) {
		t.Fatal("specs with different text should not match")
	}
}
