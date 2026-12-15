// Package chaindemo is a small tea shop split in two services that talk over
// Pulsar, for testing a replay that follows one request through both:
// orders takes an order over HTTP and puts it on a Pulsar topic, kitchen
// brews it from the topic and tells orders it's ready over HTTP.
//
// Each hop carries a W3C traceparent: an HTTP header between services and a
// message property on Pulsar. That is all Proofstack reads to link them.
package chaindemo

import (
	"crypto/rand"
	"encoding/hex"
	"strings"
)

// Traceparent keeps the trace ID of an incoming traceparent and gives this
// hop a new span ID, or starts a new trace when there is none.
func Traceparent(incoming string) string {
	trace := ""
	if p := strings.Split(incoming, "-"); len(p) == 4 && len(p[1]) == 32 {
		trace = p[1]
	}
	if trace == "" {
		trace = randHex(16)
	}
	return "00-" + trace + "-" + randHex(8) + "-01"
}

func randHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
