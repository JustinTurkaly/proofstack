// Package stub runs the listeners Envstack starts in place of a part that
// runs as a stub: tcp accepts connections, http answers 200 to every
// request. Both log what callers send, so a test that starts using a
// part it promised not to use shows up in the health report.
package stub

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// HealthPath answers Envstack's own checks on an http stub. Requests to
// it aren't logged.
const HealthPath = "/__envstack/stub"

// Hit is one time a caller sent data to a stub.
type Hit struct {
	Time   time.Time `json:"time"`
	From   string    `json:"from"`           // the caller's address
	Pid    int       `json:"pid,omitempty"`  // the caller's process, when it can be found
	Comm   string    `json:"comm,omitempty"` // that process's name
	Bytes  int       `json:"bytes"`
	Detail string    `json:"detail,omitempty"` // the request line, for http
}

// Serve listens on addr as kind (tcp or http) until ctx ends, appending
// a Hit to logPath, one JSON line each, whenever a caller sends data.
func Serve(ctx context.Context, kind, addr, name, logPath string) error {
	l, err := net.Listen("tcp", addr)
	if err != nil {
		return err
	}
	lf, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		l.Close()
		return err
	}
	defer lf.Close()
	var mu sync.Mutex
	port := l.Addr().(*net.TCPAddr).Port
	// The caller is looked up when it connects: once it closes, its
	// socket no longer names a process.
	type who struct {
		pid  int
		comm string
	}
	callers := map[string]who{}
	connected := func(from string) {
		pid, comm := Caller(port, from)
		mu.Lock()
		callers[from] = who{pid, comm}
		mu.Unlock()
	}
	record := func(h Hit) {
		h.Time = time.Now().UTC()
		mu.Lock()
		w := callers[h.From]
		mu.Unlock()
		h.Pid, h.Comm = w.pid, w.comm
		b, _ := json.Marshal(h)
		mu.Lock()
		lf.Write(append(b, '\n'))
		mu.Unlock()
	}
	go func() {
		<-ctx.Done()
		l.Close()
	}()
	fmt.Printf("envstack stub %s listening on %s (%s)\n", name, l.Addr(), kind)
	if kind == "http" {
		srv := &http.Server{ReadHeaderTimeout: 10 * time.Second, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != HealthPath {
				n, _ := io.Copy(io.Discard, io.LimitReader(r.Body, 1<<20))
				record(Hit{From: r.RemoteAddr, Bytes: int(n), Detail: r.Method + " " + r.URL.RequestURI()})
			}
			fmt.Fprintf(w, "envstack stub %s\n", name)
		}), ConnState: func(c net.Conn, st http.ConnState) {
			switch st {
			case http.StateNew:
				connected(c.RemoteAddr().String())
			case http.StateClosed, http.StateHijacked:
				mu.Lock()
				delete(callers, c.RemoteAddr().String())
				mu.Unlock()
			}
		}}
		err := srv.Serve(l)
		if errors.Is(err, net.ErrClosed) || errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
	for {
		c, err := l.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		from := c.RemoteAddr().String()
		connected(from)
		go func(c net.Conn) {
			defer func() {
				c.Close()
				mu.Lock()
				delete(callers, from)
				mu.Unlock()
			}()
			// Record the first data a caller sends, not at EOF: pooled
			// clients keep their connections open for the stack's life.
			buf := make([]byte, 4096)
			n, _ := c.Read(buf)
			if n > 0 {
				record(Hit{From: from, Bytes: n})
				io.Copy(io.Discard, c)
			}
		}(c)
	}
}

// Read returns the hits a stub logged.
func Read(logPath string) ([]Hit, error) {
	f, err := os.Open(logPath)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []Hit
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var h Hit
		if json.Unmarshal(sc.Bytes(), &h) == nil {
			out = append(out, h)
		}
	}
	return out, sc.Err()
}

// Callers groups hits by caller: name gives the name for a pid (a
// service Envstack started), else the process name or address is used.
// It returns each caller with its hit count, sorted.
func Callers(hits []Hit, name func(pid int) string) []string {
	n := map[string]int{}
	for _, h := range hits {
		who := ""
		if h.Pid != 0 && name != nil {
			who = name(h.Pid)
		}
		if who == "" && h.Comm != "" {
			who = fmt.Sprintf("%s (pid %d)", h.Comm, h.Pid)
		}
		if who == "" {
			who = h.From
		}
		n[who]++
	}
	out := make([]string, 0, len(n))
	for who, c := range n {
		if c == 1 {
			out = append(out, who+" once")
		} else {
			out = append(out, fmt.Sprintf("%s %d times", who, c))
		}
	}
	sort.Strings(out)
	return out
}

// hostPort splits an address like 127.0.0.1:5000 or [::1]:5000.
func hostPort(addr string) (string, int) {
	h, p, err := net.SplitHostPort(addr)
	if err != nil {
		return "", 0
	}
	var n int
	fmt.Sscanf(p, "%d", &n)
	return strings.Trim(h, "[]"), n
}
