// Command modesapp is every service in the envstack modes example; ROLE
// picks which. The api answers GET /status only when the platforms and
// billing it calls answer, says whether its cache is on, and on GET
// /audit sends one line to the audit service over TCP. billing answers
// GET /balance. audit takes lines over TCP.
package main

import (
	"bufio"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"time"
)

func main() {
	addr := os.Getenv("ADDR")
	switch os.Getenv("ROLE") {
	case "billing":
		http.HandleFunc("GET /balance", func(w http.ResponseWriter, r *http.Request) {
			fmt.Fprintln(w, `{"balance":42,"source":"billing"}`)
		})
	case "audit":
		l, err := net.Listen("tcp", addr)
		if err != nil {
			log.Fatal(err)
		}
		log.Printf("audit listening on %s", addr)
		for {
			c, err := l.Accept()
			if err != nil {
				log.Fatal(err)
			}
			go func() {
				defer c.Close()
				s := bufio.NewScanner(c)
				for s.Scan() {
					log.Printf("audit: %s", s.Text())
				}
			}()
		}
	default:
		http.HandleFunc("GET /status", status)
		http.HandleFunc("GET /audit", audit)
	}
	log.Printf("%s listening on %s", os.Getenv("ROLE"), addr)
	log.Fatal(http.ListenAndServe(addr, nil))
}

var client = &http.Client{Timeout: 3 * time.Second}

func get(base, path string) error {
	r, err := client.Get(base + path)
	if err != nil {
		return err
	}
	defer r.Body.Close()
	_, _ = io.Copy(io.Discard, r.Body)
	if r.StatusCode != http.StatusOK {
		return fmt.Errorf("%s%s answered %d", base, path, r.StatusCode)
	}
	return nil
}

func status(w http.ResponseWriter, r *http.Request) {
	for _, c := range []struct{ env, path string }{{"PLATFORMS_URL", "/campaigns"}, {"BILLING_URL", "/balance"}} {
		if err := get(os.Getenv(c.env), c.path); err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
	}
	cache := "cache off"
	if os.Getenv("CACHE_ENABLED") != "false" {
		u, err := url.Parse(os.Getenv("CACHE_URL"))
		if err != nil || u.Host == "" {
			http.Error(w, "CACHE_URL isn't set", http.StatusInternalServerError)
			return
		}
		c, err := net.DialTimeout("tcp", u.Host, 2*time.Second)
		if err != nil {
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		c.Close()
		cache = "cache on"
	}
	fmt.Fprintf(w, "platforms ok, billing ok, %s\n", cache)
}

func audit(w http.ResponseWriter, r *http.Request) {
	c, err := net.DialTimeout("tcp", os.Getenv("AUDIT_ADDR"), 2*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer c.Close()
	fmt.Fprintln(c, "campaign 7 paused")
	// Close the sending side and wait for audit to close, like a client
	// that waits for its write to land.
	_ = c.(*net.TCPConn).CloseWrite()
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	_, _ = io.Copy(io.Discard, c)
	w.WriteHeader(http.StatusAccepted)
	fmt.Fprintln(w, "sent to audit")
}
