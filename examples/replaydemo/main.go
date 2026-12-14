// Command replaydemo is a tiny order service for testing execution replay
// (examples/replay). Run it under Delve:
//
//	go build -gcflags=all="-N -l" -o /tmp/replaydemo ./examples/replaydemo
//	DEMO_API_TOKEN=... dlv exec --headless --listen=127.0.0.1:2345 --api-version=2 --accept-multiclient --continue /tmp/replaydemo
//
// It listens on 127.0.0.1:8096 (ADDR to change it) and keeps orders in memory.
package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
)

type order struct {
	ID     string `json:"id"`
	Item   string `json:"item"`
	Qty    int    `json:"qty"`
	Coupon string `json:"coupon,omitempty"`
	Total  int    `json:"total_cents"`
}

type orderIn struct {
	Item   string `json:"item"`
	Qty    int    `json:"qty"`
	Coupon string `json:"coupon"`
}

type server struct {
	apiToken string
	mu       sync.Mutex
	orders   map[string]order
	next     int
}

var prices = map[string]int{"tea": 450, "scone": 325, "jam": 600}

func main() {
	addr := os.Getenv("ADDR")
	if addr == "" {
		addr = "127.0.0.1:8096"
	}
	s := &server{apiToken: os.Getenv("DEMO_API_TOKEN"), orders: map[string]order{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { fmt.Fprintln(w, "ok") })
	mux.HandleFunc("POST /orders", s.authed(s.createOrder))
	mux.HandleFunc("GET /orders/{id}", s.authed(s.getOrder))
	log.Printf("replaydemo on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// authed lets a request through when it carries the API token.
func (s *server) authed(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if s.apiToken == "" || token != s.apiToken {
			http.Error(w, `{"error":"unauthorized"}`, http.StatusUnauthorized)
			return
		}
		next(w, r)
	}
}

func (s *server) createOrder(w http.ResponseWriter, r *http.Request) {
	var in orderIn
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "body is not JSON"})
		return
	}
	if err := in.validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	total := price(in.Item, in.Qty, in.Coupon)
	s.mu.Lock()
	s.next++
	o := order{ID: fmt.Sprintf("ord-%d", s.next), Item: in.Item, Qty: in.Qty, Coupon: in.Coupon, Total: total}
	s.orders[o.ID] = o
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, o)
}

func (s *server) getOrder(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	o, ok := s.orders[r.PathValue("id")]
	s.mu.Unlock()
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "no such order"})
		return
	}
	writeJSON(w, http.StatusOK, o)
}

func (in orderIn) validate() error {
	if _, ok := prices[in.Item]; !ok {
		return errors.New("unknown item " + in.Item)
	}
	if in.Qty < 1 || in.Qty > 20 {
		return errors.New("qty must be 1 to 20")
	}
	return nil
}

// price adds up the order. The discounts are sorted by a function the
// library calls back, so a replay shows code a library ran for us.
func price(item string, qty int, coupon string) int {
	subtotal := prices[item] * qty
	discounts := []int{0}
	if coupon == "TENOFF" {
		discounts = append(discounts, subtotal/10)
	}
	if qty >= 10 {
		discounts = append(discounts, 200)
	}
	sort.Slice(discounts, func(i, j int) bool { return discounts[i] > discounts[j] })
	return subtotal - discounts[0]
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
