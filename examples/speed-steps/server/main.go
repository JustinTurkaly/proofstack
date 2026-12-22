// A small server for the speed-steps example, with pages of known speed:
// /quick answers at once, /slow takes 30 ms, /flaky fails one request in
// four, and /busy is slow for one stretch of requests, as a server is when
// something else takes the machine for a moment. -boot delays its start.
package main

import (
	"flag"
	"fmt"
	"log"
	"net/http"
	"sync/atomic"
	"time"
)

func main() {
	addr := flag.String("addr", "127.0.0.1:8129", "address to listen on")
	boot := flag.Duration("boot", 0, "how long to take before listening")
	flag.Parse()
	time.Sleep(*boot)
	page := func(path string, f func(n int64) (time.Duration, int)) {
		var n atomic.Int64
		http.HandleFunc(path, func(w http.ResponseWriter, _ *http.Request) {
			wait, code := f(n.Add(1))
			time.Sleep(wait)
			w.WriteHeader(code)
			fmt.Fprintln(w, "ok")
		})
	}
	page("/quick", func(int64) (time.Duration, int) { return 0, 200 })
	page("/slow", func(int64) (time.Duration, int) { return 30 * time.Millisecond, 200 })
	page("/flaky", func(n int64) (time.Duration, int) {
		if n%4 == 0 {
			return 0, 503
		}
		return 0, 200
	})
	// Requests 21 to 40 of every 60 are slow: the middle round of three
	// rounds of 20, with nothing before them.
	page("/busy", func(n int64) (time.Duration, int) {
		if m := (n - 1) % 60; m >= 20 && m < 40 {
			return 60 * time.Millisecond, 200
		}
		return 0, 200
	})
	fmt.Println("ready on", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil)) // #nosec G114 -- a local example
}
