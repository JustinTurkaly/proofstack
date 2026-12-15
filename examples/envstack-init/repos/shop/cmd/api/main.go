// Command api serves the shop's orders.
package main

import (
	"net/http"
	"os"
)

func main() {
	_ = os.Getenv("DATABASE_URL")
	_ = os.Getenv("REDIS_URL")
	_ = os.Getenv("CONFIG_FILE")
	http.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {})
	_ = http.ListenAndServe(os.Getenv("ADDR"), nil)
}
