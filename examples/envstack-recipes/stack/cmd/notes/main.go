// Command notes is the recipes example's service: its /health says
// whether it can reach the database and what the mock server answers.
package main

import (
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"time"
)

func main() {
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		c, err := net.DialTimeout("tcp", os.Getenv("DB_ADDR"), 2*time.Second)
		if err != nil {
			http.Error(w, "db: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		c.Close()
		resp, err := http.Get(os.Getenv("MOCKS_URL") + "/ping")
		if err != nil {
			http.Error(w, "mocks: "+err.Error(), http.StatusServiceUnavailable)
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		fmt.Fprintf(w, "db reachable, mocks say %s\n", b)
	})
	log.Printf("notes listening on %s", os.Getenv("ADDR"))
	log.Fatal(http.ListenAndServe(os.Getenv("ADDR"), nil))
}
