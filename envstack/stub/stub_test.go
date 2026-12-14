package stub

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestServe(t *testing.T) {
	for _, kind := range []string{"tcp", "http"} {
		t.Run(kind, func(t *testing.T) {
			l, _ := net.Listen("tcp", "127.0.0.1:0")
			addr := l.Addr().String()
			l.Close()
			log := filepath.Join(t.TempDir(), "stub.log")
			ctx, cancel := context.WithCancel(context.Background())
			done := make(chan error, 1)
			go func() { done <- Serve(ctx, kind, addr, "cache", log) }()
			var c net.Conn
			var err error
			for i := 0; i < 50; i++ {
				if c, err = net.Dial("tcp", addr); err == nil {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			if err != nil {
				t.Fatal(err)
			}
			c.Close() // connects and sends nothing: allowed
			if kind == "http" {
				if _, err := http.Get("http://" + addr + HealthPath); err != nil {
					t.Fatal(err)
				}
				if _, err := http.Get("http://" + addr + "/v1/keys/x"); err != nil {
					t.Fatal(err)
				}
			} else {
				// A pooled client keeps its connection open; the hit
				// must show before it closes.
				c, _ := net.Dial("tcp", addr)
				fmt.Fprint(c, "SET x 1\r\n")
				defer c.Close()
			}
			var hits []Hit
			for i := 0; i < 50 && len(hits) == 0; i++ {
				time.Sleep(20 * time.Millisecond)
				hits, _ = Read(log)
			}
			cancel()
			<-done
			if len(hits) != 1 {
				t.Fatalf("hits = %+v, want 1", hits)
			}
			if kind == "http" && hits[0].Detail != "GET /v1/keys/x" {
				t.Errorf("detail = %q", hits[0].Detail)
			}
			who := Callers(hits, nil)
			if len(who) != 1 || !strings.HasSuffix(who[0], " once") {
				t.Errorf("callers = %v", who)
			}
			if hits[0].Pid == 0 && strings.Contains(fmt.Sprint(who), "stub.test") {
				t.Errorf("pid = 0 but callers = %v", who)
			}
		})
	}
}
