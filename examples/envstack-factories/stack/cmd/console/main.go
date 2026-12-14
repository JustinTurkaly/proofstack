// Command console is a small ads console: its API makes campaigns for an
// advertiser, with a rule of its own on top of the table's, so a factory
// with via: api goes through it.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func main() {
	db := os.Getenv("DATABASE_URL")
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		c, err := pgx.Connect(r.Context(), db)
		if err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		c.Close(context.Background())
		io.WriteString(w, "ok")
	})
	mux.HandleFunc("POST /v1/advertisers/{id}/campaigns", func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&body); err != nil {
			answer(w, http.StatusBadRequest, map[string]any{"error": "the body isn't JSON: " + err.Error()})
			return
		}
		// The console's own rule: a campaign's name is at least 3 letters.
		if name, _ := body["name"].(string); len(strings.TrimSpace(name)) < 3 {
			answer(w, http.StatusUnprocessableEntity, map[string]any{"error": "name must be at least 3 characters"})
			return
		}
		b, _ := json.Marshal(body)
		ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
		defer cancel()
		c, err := pgx.Connect(ctx, db)
		if err != nil {
			answer(w, http.StatusServiceUnavailable, map[string]any{"error": err.Error()})
			return
		}
		defer c.Close(context.Background())
		var row map[string]any
		err = c.QueryRow(ctx, `
			INSERT INTO campaigns (advertiser_id, name, objective, daily_budget_cents, start_date, platforms, status)
			SELECT $1::uuid, b.name, b.objective, b.daily_budget_cents, b.start_date, b.platforms, COALESCE(b.status, 'active')
			FROM jsonb_populate_record(NULL::campaigns, $2::jsonb) b
			RETURNING to_jsonb(campaigns.*)`, r.PathValue("id"), string(b)).Scan(&row)
		var pe *pgconn.PgError
		if errors.As(err, &pe) {
			answer(w, http.StatusUnprocessableEntity, map[string]any{"error": pe.Message})
			return
		}
		if err != nil {
			answer(w, http.StatusInternalServerError, map[string]any{"error": err.Error()})
			return
		}
		answer(w, http.StatusCreated, map[string]any{"campaign": row})
	})
	log.Fatal(http.ListenAndServe(os.Getenv("ADDR"), mux))
}

func answer(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
