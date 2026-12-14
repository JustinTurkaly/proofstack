// Command hello is the service in the envstack up example. It answers
// /healthz once it can reach Redis, and /greeting with the value the
// example's seed step wrote. It speaks just enough of Redis's protocol to
// need no client library.
package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"
)

func main() {
	addr, redis := os.Getenv("ADDR"), os.Getenv("REDIS_ADDR")
	http.HandleFunc("/healthz", func(w http.ResponseWriter, r *http.Request) {
		if _, err := get(redis, "greeting"); err != nil {
			http.Error(w, err.Error(), http.StatusServiceUnavailable)
			return
		}
		fmt.Fprintln(w, "ok")
	})
	http.HandleFunc("/greeting", func(w http.ResponseWriter, r *http.Request) {
		v, err := get(redis, "greeting")
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		fmt.Fprintln(w, v)
	})
	log.Printf("hello listening on %s, Redis at %s", addr, redis)
	log.Fatal(http.ListenAndServe(addr, nil))
}

// get reads one string key with the Redis protocol.
func get(addr, key string) (string, error) {
	c, err := net.DialTimeout("tcp", addr, 2*time.Second)
	if err != nil {
		return "", err
	}
	defer c.Close()
	_ = c.SetDeadline(time.Now().Add(2 * time.Second))
	fmt.Fprintf(c, "*2\r\n$3\r\nGET\r\n$%d\r\n%s\r\n", len(key), key)
	r := bufio.NewReader(c)
	line, err := r.ReadString('\n')
	if err != nil {
		return "", err
	}
	line = strings.TrimRight(line, "\r\n")
	if !strings.HasPrefix(line, "$") {
		return "", fmt.Errorf("redis said %s", line)
	}
	n, _ := strconv.Atoi(line[1:])
	if n < 0 {
		return "", fmt.Errorf("%s is not set", key)
	}
	buf := make([]byte, n+2)
	if _, err := io.ReadFull(r, buf); err != nil {
		return "", err
	}
	return string(buf[:n]), nil
}
