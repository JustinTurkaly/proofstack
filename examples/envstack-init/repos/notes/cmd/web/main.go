// Command web serves notes. It has no compose file yet.
package main

import (
	"net/http"
	"os"
)

func main() {
	_ = os.Getenv("DATABASE_URL")
	_ = os.Getenv("CACHE_URL")
	http.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {})
	_ = http.ListenAndServe(":"+os.Getenv("PORT"), nil)
}
