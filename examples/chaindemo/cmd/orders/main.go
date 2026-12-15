// Command orders takes tea orders over HTTP and puts each on the Pulsar
// topic tea-orders for the kitchen. The kitchen calls back when it's ready.
package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/JustinTurkaly/proofstack/examples/chaindemo"
	"github.com/apache/pulsar-client-go/pulsar"
)

type order struct {
	ID     int    `json:"id"`
	Item   string `json:"item"`
	Qty    int    `json:"qty"`
	Status string `json:"status"`
	Steep  int    `json:"steep_seconds,omitempty"`
}

type shop struct {
	mu       sync.Mutex
	orders   map[int]*order
	next     int
	producer pulsar.Producer
}

func main() {
	client, err := pulsar.NewClient(pulsar.ClientOptions{URL: env("PULSAR_URL", "pulsar://127.0.0.1:6650")})
	if err != nil {
		log.Fatal(err)
	}
	producer, err := client.CreateProducer(pulsar.ProducerOptions{Topic: "tea-orders"})
	if err != nil {
		log.Fatal(err)
	}
	s := &shop{orders: map[int]*order{}, producer: producer}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok\n")) })
	mux.HandleFunc("POST /orders", s.place)
	mux.HandleFunc("GET /orders/{id}", s.get)
	mux.HandleFunc("POST /orders/{id}/ready", s.ready)
	addr := env("ADDR", "127.0.0.1:8188")
	log.Printf("orders on %s", addr)
	log.Fatal(http.ListenAndServe(addr, mux))
}

// place keeps the order and sends it to the kitchen over Pulsar.
func (s *shop) place(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Item string `json:"item"`
		Qty  int    `json:"qty"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Item == "" || in.Qty < 1 {
		http.Error(w, `{"error":"give an item and a qty of 1 or more"}`, http.StatusBadRequest)
		return
	}
	s.mu.Lock()
	s.next++
	o := &order{ID: s.next, Item: in.Item, Qty: in.Qty, Status: "brewing"}
	s.orders[o.ID] = o
	s.mu.Unlock()

	traceparent := chaindemo.Traceparent(r.Header.Get("traceparent"))
	body, _ := json.Marshal(o)
	msg := &pulsar.ProducerMessage{Payload: body, Key: strconv.Itoa(o.ID),
		Properties: map[string]string{"traceparent": traceparent}}
	if _, err := s.producer.Send(context.Background(), msg); err != nil {
		http.Error(w, `{"error":"the kitchen is not taking orders"}`, http.StatusServiceUnavailable)
		return
	}
	writeJSON(w, http.StatusAccepted, o)
}

func (s *shop) get(w http.ResponseWriter, r *http.Request) {
	o := s.find(r.PathValue("id"))
	if o == nil {
		http.Error(w, `{"error":"no such order"}`, http.StatusNotFound)
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	writeJSON(w, http.StatusOK, o)
}

// ready is the kitchen's callback when an order is brewed.
func (s *shop) ready(w http.ResponseWriter, r *http.Request) {
	o := s.find(r.PathValue("id"))
	if o == nil {
		http.Error(w, `{"error":"no such order"}`, http.StatusNotFound)
		return
	}
	var in struct {
		Steep int `json:"steep_seconds"`
	}
	_ = json.NewDecoder(r.Body).Decode(&in)
	s.mu.Lock()
	o.Status, o.Steep = "ready", in.Steep
	s.mu.Unlock()
	w.WriteHeader(http.StatusNoContent)
}

func (s *shop) find(id string) *order {
	n, err := strconv.Atoi(strings.TrimSpace(id))
	if err != nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.orders[n]
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func env(name, def string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return def
}
