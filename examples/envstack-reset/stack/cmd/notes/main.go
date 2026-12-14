// Command notes is the service in the envstack reset example. POST /notes
// adds a note to Postgres and counts it in Redis; GET /notes answers both
// counts as JSON.
package main

import (
	"bufio"
	"context"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// db keeps one connection open, as a real service's pool would, and opens
// a new one when Postgres closed it (as envstack reset does).
type db struct {
	url string
	mu  sync.Mutex
	c   *pgx.Conn
}

func (d *db) do(ctx context.Context, f func(*pgx.Conn) error) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	var err error
	for try := 0; try < 2; try++ {
		if d.c == nil || d.c.IsClosed() {
			if d.c, err = pgx.Connect(ctx, d.url); err != nil {
				d.c = nil
				return err
			}
		}
		if err = f(d.c); err == nil {
			return nil
		}
		d.c.Close(ctx)
		d.c = nil
	}
	return err
}

func main() {
	addr, redis := os.Getenv("ADDR"), os.Getenv("REDIS_ADDR")
	pool := &db{url: os.Getenv("DATABASE_URL")}
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := pool.do(r.Context(), func(c *pgx.Conn) error { return c.Ping(r.Context()) }); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	http.HandleFunc("/notes", func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			if err := pool.do(r.Context(), func(c *pgx.Conn) error {
				_, err := c.Exec(r.Context(), "INSERT INTO notes (text) VALUES ($1)", r.URL.Query().Get("text"))
				return err
			}); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			if _, err := redisDo(redis, "INCR", "added"); err != nil {
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
		}
		var n int
		if err := pool.do(r.Context(), func(c *pgx.Conn) error {
			return c.QueryRow(r.Context(), "SELECT count(*) FROM notes").Scan(&n)
		}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		added, err := redisDo(redis, "GET", "added")
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		if added == "" {
			added = "0"
		}
		a, _ := strconv.Atoi(added)
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, "{\"notes\":%d,\"added\":%d}\n", n, a)
	})
	log.Printf("notes listening on %s", addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// redisDo sends one command and returns a simple or bulk reply; a nil
// bulk reply comes back as "".
func redisDo(addr string, args ...string) (string, error) {
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return "", err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	var b strings.Builder
	fmt.Fprintf(&b, "*%d\r\n", len(args))
	for _, a := range args {
		fmt.Fprintf(&b, "$%d\r\n%s\r\n", len(a), a)
	}
	if _, err := c.Write([]byte(b.String())); err != nil {
		return "", err
	}
	rd := bufio.NewReader(c)
	line, err := rd.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimSpace(line)
	switch {
	case strings.HasPrefix(line, "-"):
		return "", fmt.Errorf("redis: %s", line[1:])
	case strings.HasPrefix(line, "$-1"):
		return "", nil
	case strings.HasPrefix(line, "$"):
		v, err := rd.ReadString('\n')
		return strings.TrimSpace(v), err
	}
	return strings.TrimLeft(line, "+:"), nil
}
