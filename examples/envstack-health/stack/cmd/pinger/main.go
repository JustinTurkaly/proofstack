// Command pinger is the service in the envstack health examples. It
// answers POST /ping with 201 pong once READY_DELAY has passed, and GET
// /status with the status code in STATUS (200 when unset).
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"
	"strconv"
	"time"
)

func main() {
	addr := os.Getenv("ADDR")
	delay, _ := time.ParseDuration(os.Getenv("READY_DELAY"))
	status, err := strconv.Atoi(os.Getenv("STATUS"))
	if err != nil {
		status = http.StatusOK
	}
	started := time.Now()
	http.HandleFunc("POST /ping", func(w http.ResponseWriter, r *http.Request) {
		if time.Since(started) < delay {
			http.Error(w, "warming up", http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusCreated)
		fmt.Fprintln(w, "pong")
	})
	http.HandleFunc("GET /status", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(status)
		fmt.Fprintf(w, "status %d\n", status)
	})
	log.Printf("pinger listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}
