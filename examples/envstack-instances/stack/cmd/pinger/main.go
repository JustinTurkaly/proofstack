// Command pinger is the service in the envstack instances example. It
// answers /healthz when Redis answers PING, and says which Redis it uses.
package main

import (
	"bufio"
	"fmt"
	"log"
	"net"
	"net/http"
	"os"
	"strings"
	"time"
)

func main() {
	addr, redis := os.Getenv("ADDR"), os.Getenv("REDIS_ADDR")
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if err := ping(redis); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintf(w, "ok, redis at %s\n", redis)
	})
	log.Printf("pinger listening on %s, Redis at %s", addr, redis)
	log.Fatal(http.ListenAndServe(addr, nil))
}

func ping(addr string) error {
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	if _, err := c.Write([]byte("PING\r\n")); err != nil {
		return err
	}
	line, err := bufio.NewReader(c).ReadString('\n')
	if err != nil {
		return err
	}
	if !strings.HasPrefix(line, "+PONG") {
		return fmt.Errorf("redis answered %q", strings.TrimSpace(line))
	}
	return nil
}
