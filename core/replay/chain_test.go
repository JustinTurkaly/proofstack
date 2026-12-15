package replay

import (
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/core/run"
)

func TestTraceID(t *testing.T) {
	cases := map[string]string{
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01":       "4bf92f3577b34da6a3ce929d0e0e4736",
		"00-00000000000000000000000000000000-00f067aa0ba902b7-01":       "",
		"00-4BF92F3577B34DA6A3CE929D0E0E4736-00f067aa0ba902b7-01":       "",
		"ff-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01":       "",
		"00-4bf92f3577b34da6a3ce929d0e0e4736-0000000000000000-01":       "",
		"00-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra": "",
		"01-4bf92f3577b34da6a3ce929d0e0e4736-00f067aa0ba902b7-01-extra": "4bf92f3577b34da6a3ce929d0e0e4736",
		"not a traceparent": "",
		"":                  "",
	}
	for in, want := range cases {
		if got := TraceID(in); got != want {
			t.Errorf("TraceID(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestChains(t *testing.T) {
	t0 := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	trace := "4bf92f3577b34da6a3ce929d0e0e4736"
	orders := &Replay{Service: "orders", Requests: []Request{
		{Seq: 1, Method: "POST", Path: "/orders", TraceID: trace, StartedAt: t0, Stops: make([]Stop, 3)},
		{Seq: 2, Method: "GET", Path: "/orders/1", StartedAt: t0.Add(time.Second)},
	}}
	kitchen := &Replay{Service: "kitchen", Requests: []Request{
		{Seq: 1, Kind: KindMessage, Entry: "main.(*kitchen).handle", Topic: "persistent://public/default/tea-orders", TraceID: trace, StartedAt: t0.Add(10 * time.Millisecond), Stops: make([]Stop, 2)},
	}}
	rep := &run.Report{Scenarios: []run.Scenario{{Steps: []run.Step{
		{ID: "SC-1.1", Replay: &run.ReplayRef{Service: "orders", File: "replay/orders.json", Seq: 1}},
		{ID: "SC-1.2", Replay: &run.ReplayRef{Service: "orders", File: "replay/orders.json", Seq: 2}},
	}}}}
	// Kitchen first in the list: the chain still comes out in time order.
	Chains(rep, []Recorded{{File: "replay/kitchen.json", Replay: kitchen}, {File: "replay/orders.json", Replay: orders}})
	ref := rep.Scenarios[0].Steps[0].Replay
	if ref.TraceID != trace || len(ref.Chain) != 2 {
		t.Fatalf("chain = %+v (trace %q), want 2 hops on %s", ref.Chain, ref.TraceID, trace)
	}
	if h := ref.Chain[0]; h.Service != "orders" || h.Kind != KindHTTP || h.Label != "POST /orders" || h.Stops != 3 {
		t.Errorf("hop 1 = %+v", h)
	}
	if h := ref.Chain[1]; h.Service != "kitchen" || h.Kind != KindMessage || h.Label != "message on persistent://public/default/tea-orders" || h.File != "replay/kitchen.json" {
		t.Errorf("hop 2 = %+v", h)
	}
	if ref := rep.Scenarios[0].Steps[1].Replay; ref.Chain != nil || ref.TraceID != "" {
		t.Errorf("a request with no trace got a chain: %+v", ref)
	}
}
