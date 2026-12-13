// Command mockapi is a small fake campaign-sync API, so the example
// .hurl files have something real to run against.
//
//	go run ./examples/mockapi            # listens on :8099
package main

import (
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

type job struct {
	ID        string
	Name      string
	Cents     int
	Created   time.Time
	Attempts  int
	ExtID     string
	DoneAfter time.Duration
}

type server struct {
	mu     sync.Mutex
	seq    int
	jobs   map[string]*job
	byExt  map[string]*job
	queued map[string][]int // canned partner answers, per partner
}

func main() {
	addr := flag.String("addr", ":8099", "address to listen on")
	flag.Parse()
	s := &server{jobs: map[string]*job{}, byExt: map[string]*job{}}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/campaign-syncs", s.auth(s.createJob))
	mux.HandleFunc("GET /v1/campaign-syncs/{id}", s.auth(s.getJob))
	mux.HandleFunc("GET /v1/partner-campaigns/{id}", s.auth(s.getPartner))
	mux.HandleFunc("POST /v1/test/partner-mock/responses", s.auth(s.queueResponses))
	log.Printf("mock API listening on %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, mux))
}

func (s *server) auth(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			write(w, 401, map[string]any{"error": map[string]any{"message": "missing bearer token"}})
			return
		}
		h(w, r)
	}
}

func (s *server) createJob(w http.ResponseWriter, r *http.Request) {
	var in struct {
		AdvertiserID string `json:"advertiser_id"`
		Partner      string `json:"partner"`
		Campaign     struct {
			Name  string `json:"name"`
			Cents int    `json:"daily_budget_cents"`
		} `json:"campaign"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		write(w, 400, map[string]any{"error": map[string]any{"message": "invalid JSON"}})
		return
	}
	if in.Campaign.Cents <= 0 {
		write(w, 422, map[string]any{"error": map[string]any{"field": "daily_budget_cents", "message": "must be greater than 0"}})
		return
	}
	s.mu.Lock()
	s.seq++
	j := &job{ID: fmt.Sprintf("job_%04d", s.seq), Name: in.Campaign.Name, Cents: in.Campaign.Cents, Created: time.Now()}
	j.ExtID = fmt.Sprintf("pin_%07d", 7730000+s.seq)
	j.Attempts = 1
	if n := len(s.queued[in.Partner]); n > 0 {
		j.Attempts = n
		delete(s.queued, in.Partner)
	}
	j.DoneAfter = time.Duration(j.Attempts) * 700 * time.Millisecond
	s.jobs[j.ID] = j
	s.byExt[j.ExtID] = j
	s.mu.Unlock()
	w.Header().Set("Location", "/v1/campaign-syncs/"+j.ID)
	write(w, 202, map[string]any{"job_id": j.ID, "state": "QUEUED", "partner": in.Partner})
}

func (s *server) getJob(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	j := s.jobs[r.PathValue("id")]
	s.mu.Unlock()
	if j == nil {
		write(w, 404, map[string]any{"error": map[string]any{"message": "no such job"}})
		return
	}
	age := time.Since(j.Created)
	out := map[string]any{"job_id": j.ID}
	switch {
	case age >= j.DoneAfter:
		out["state"], out["external_id"], out["partner_attempts"] = "COMPLETED", j.ExtID, j.Attempts
	case age >= j.DoneAfter/2:
		out["state"] = "PUSHING"
	default:
		out["state"] = "RUNNING"
	}
	write(w, 200, out)
}

func (s *server) getPartner(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	j := s.byExt[r.PathValue("id")]
	s.mu.Unlock()
	if j == nil {
		write(w, 404, map[string]any{"error": map[string]any{"message": "no such campaign"}})
		return
	}
	write(w, 200, map[string]any{"id": j.ExtID, "name": j.Name, "daily_budget": float64(j.Cents) / 100, "status": "ACTIVE"})
}

func (s *server) queueResponses(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Partner   string `json:"partner"`
		Responses []int  `json:"responses"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || len(in.Responses) == 0 {
		write(w, 400, map[string]any{"error": map[string]any{"message": "responses must be a non-empty list"}})
		return
	}
	s.mu.Lock()
	if s.queued == nil {
		s.queued = map[string][]int{}
	}
	s.queued[in.Partner] = in.Responses
	s.mu.Unlock()
	write(w, 201, map[string]any{"queued": len(in.Responses)})
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}
