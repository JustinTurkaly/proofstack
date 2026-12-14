// Command notesapp is both services in the envstack ensure example; ROLE
// picks which. The api answers GET /status once Postgres and prices
// answer, saying where prices came from, and GET /notes with how many
// notes there are. prices answers GET /price.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
)

func main() {
	addr := os.Getenv("ADDR")
	if os.Getenv("ROLE") == "prices" {
		http.HandleFunc("GET /price", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintln(w, `{"source":"real"}`)
		})
	} else {
		http.HandleFunc("GET /status", status)
		http.HandleFunc("GET /notes", notes)
	}
	log.Printf("%s listening on %s", os.Getenv("ROLE"), addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func count(ctx context.Context) (int, error) {
	c, err := pgx.Connect(ctx, os.Getenv("DB_URL"))
	if err != nil {
		return 0, err
	}
	defer c.Close(ctx)
	var n int
	err = c.QueryRow(ctx, "select count(*) from notes").Scan(&n)
	return n, err
}

func status(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if _, err := count(ctx); err != nil {
		http.Error(w, "db: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	resp, err := http.Get(os.Getenv("PRICES_URL") + "/price")
	if err != nil {
		http.Error(w, "prices: "+err.Error(), http.StatusServiceUnavailable)
		return
	}
	defer resp.Body.Close()
	var p struct{ Source string }
	if err := json.NewDecoder(resp.Body).Decode(&p); err != nil || resp.StatusCode != 200 {
		http.Error(w, "prices answered badly", http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintf(w, "db ok, prices %s\n", p.Source)
}

func notes(w http.ResponseWriter, r *http.Request) {
	n, err := count(r.Context())
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return
	}
	fmt.Fprintf(w, "{\"count\":%d}\n", n)
}
