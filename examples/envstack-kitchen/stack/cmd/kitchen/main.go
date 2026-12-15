// Command kitchen is the kitchen-sink stack's service. POST /orders keeps
// an order in Postgres, Redis, Aerospike and a Pulsar topic, after asking
// the mocked rates API; with later_ms it writes the order after that pause. GET /orders/ID reads it back from each store, and
// GET /roundtrip posts one to the writer and reads it back.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	aero "github.com/aerospike/aerospike-client-go/v8"
	"github.com/jackc/pgx/v5"

	"github.com/JustinTurkaly/proofstack/internal/resp"
)

func main() {
	http.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("ok")) })
	http.HandleFunc("POST /orders", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.URL.Query().Get("id"), 10, 64)
		item := r.URL.Query().Get("item")
		if err != nil || item == "" {
			http.Error(w, "id and item are required", http.StatusBadRequest)
			return
		}
		// later_ms answers at once and writes the order after a pause, like
		// a queue worker, so a check has to wait for it.
		if ms, _ := strconv.Atoi(r.URL.Query().Get("later_ms")); ms > 0 {
			go func() {
				time.Sleep(time.Duration(ms) * time.Millisecond)
				if err := write(context.Background(), id, item); err != nil {
					log.Printf("order %d, written later: %v", id, err)
				}
			}()
			reply(w, map[string]any{"id": id, "item": item, "written": false, "queued": true})
			return
		}
		if err := write(r.Context(), id, item); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		reply(w, map[string]any{"id": id, "item": item, "written": true})
	})
	http.HandleFunc("GET /orders/{id}", func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
		if err != nil {
			http.Error(w, "bad id", http.StatusBadRequest)
			return
		}
		reply(w, read(r.Context(), id))
	})
	http.HandleFunc("GET /roundtrip", func(w http.ResponseWriter, r *http.Request) {
		id := time.Now().UnixNano() % 1e9
		res, err := http.Post(fmt.Sprintf("%s/orders?id=%d&item=roundtrip", os.Getenv("WRITER_URL"), id), "", nil)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		b, _ := io.ReadAll(res.Body)
		res.Body.Close()
		if res.StatusCode != http.StatusOK {
			http.Error(w, "writer: "+string(b), http.StatusBadGateway)
			return
		}
		reply(w, read(r.Context(), id))
	})
	log.Fatal(http.ListenAndServe(os.Getenv("ADDR"), nil))
}

func reply(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

func write(ctx context.Context, id int64, item string) error {
	res, err := http.Get(os.Getenv("RATES_URL") + "/rate")
	if err != nil {
		return fmt.Errorf("rates: %w", err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("rates: %d", res.StatusCode)
	}
	db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL"))
	if err != nil {
		return err
	}
	defer db.Close(context.Background())
	if _, err := db.Exec(ctx, "INSERT INTO orders (id, item) VALUES ($1, $2) ON CONFLICT (id) DO UPDATE SET item = $2", id, item); err != nil {
		return err
	}
	rc, err := resp.Dial(ctx, os.Getenv("REDIS_URL"))
	if err != nil {
		return err
	}
	defer rc.Close()
	if _, err := rc.Do("SET", fmt.Sprintf("order:%d", id), item); err != nil {
		return err
	}
	kv, key, err := aerospike(id)
	if err != nil {
		return err
	}
	defer kv.Close()
	if err := kv.Put(nil, key, aero.BinMap{"item": item}); err != nil {
		return err
	}
	topic := os.Getenv("PULSAR_HTTP") + "/admin/v2/persistent/public/default/orders"
	req, _ := http.NewRequestWithContext(ctx, http.MethodPut, topic, nil)
	if res, err := http.DefaultClient.Do(req); err == nil {
		res.Body.Close()
	}
	body, _ := json.Marshal(map[string]any{"producerName": "kitchen",
		"messages": []any{map[string]any{"payload": item, "key": strconv.FormatInt(id, 10)}}})
	res, err = http.Post(os.Getenv("PULSAR_HTTP")+"/topics/persistent/public/default/orders", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("pulsar: %d %s", res.StatusCode, b)
	}
	// The broker answers 200 even when a message fails; each result says.
	var out struct {
		Results []struct {
			ErrorCode int    `json:"errorCode"`
			ErrorMsg  string `json:"errorMsg"`
		} `json:"messagePublishResults"`
	}
	if err := json.Unmarshal(b, &out); err != nil || len(out.Results) != 1 || out.Results[0].ErrorCode != 0 {
		return fmt.Errorf("pulsar: %s", b)
	}
	return nil
}

func aerospike(id int64) (*aero.Client, *aero.Key, error) {
	u, err := url.Parse(os.Getenv("AEROSPIKE_URL"))
	if err != nil {
		return nil, nil, err
	}
	port, _ := strconv.Atoi(u.Port())
	c, aerr := aero.NewClient(u.Hostname(), port)
	if aerr != nil {
		return nil, nil, aerr
	}
	key, aerr := aero.NewKey("test", "orders", id)
	if aerr != nil {
		c.Close()
		return nil, nil, aerr
	}
	return c, key, nil
}

// read gives the order as each store has it, and whether they agree.
func read(ctx context.Context, id int64) map[string]any {
	out := map[string]any{"id": id}
	got := map[string]string{}
	if db, err := pgx.Connect(ctx, os.Getenv("DATABASE_URL")); err == nil {
		var item string
		if db.QueryRow(ctx, "SELECT item FROM orders WHERE id = $1", id).Scan(&item) == nil {
			got["postgres"] = item
		}
		db.Close(context.Background())
	}
	if rc, err := resp.Dial(ctx, os.Getenv("REDIS_URL")); err == nil {
		if v, err := rc.Do("GET", fmt.Sprintf("order:%d", id)); err == nil {
			if s, ok := v.(string); ok {
				got["redis"] = s
			}
		}
		rc.Close()
	}
	if kv, key, err := aerospike(id); err == nil {
		if rec, err := kv.Get(nil, key); err == nil {
			if s, ok := rec.Bins["item"].(string); ok {
				got["aerospike"] = s
			}
		}
		kv.Close()
	}
	out["stores"] = got
	agree := len(got) == 3 && got["postgres"] == got["redis"] && got["redis"] == got["aerospike"]
	out["stores_agree"] = agree
	return out
}
