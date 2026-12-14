package store

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

var client = &http.Client{Timeout: 30 * time.Second}

// call sends one request and decodes a JSON answer, or keeps it as text.
func call(ctx context.Context, store, method, url string, body any, headers map[string]string) (int, any, error) {
	var rd io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, err
		}
		rd = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, url, rd)
	if err != nil {
		return 0, nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := client.Do(req)
	if err != nil {
		return 0, nil, &UnreachableError{Store: store, Err: err}
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 4<<20))
	if err != nil {
		return 0, nil, err
	}
	var v any
	if json.Unmarshal(b, &v) != nil {
		v = strings.TrimSpace(string(b))
	}
	return res.StatusCode, v, nil
}

// httpStore is a host service's own API: a record is a request, so the
// service's rules and side effects run.
type httpStore struct{ name, base string }

func (s *httpStore) Name() string { return s.name }
func (s *httpStore) Kind() string { return "http" }

// Insert sends {method, path, body, headers} and returns {status, body}.
// An answer of 400 or more is a refusal.
func (s *httpStore) Insert(ctx context.Context, rec Record) (Record, error) {
	path, _ := rec["path"].(string)
	if !strings.HasPrefix(path, "/") {
		return nil, &RefusedError{Store: s.name, Err: errors.New(`an http record needs "path", starting with /`)}
	}
	method, _ := rec["method"].(string)
	if method == "" {
		method = http.MethodPost
	}
	headers := map[string]string{}
	if h, ok := rec["headers"].(map[string]any); ok {
		for k, v := range h {
			headers[k] = scalar(v)
		}
	}
	status, body, err := call(ctx, s.name, strings.ToUpper(method), s.base+path, rec["body"], headers)
	if err != nil {
		return nil, err
	}
	if status >= 400 {
		return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("%s %s answered %d: %s", method, path, status, show(body))}
	}
	return Record{"status": status, "body": body}, nil
}

func (s *httpStore) Clear(context.Context) error {
	return &UnsupportedError{Store: s.name, Why: "a service's API has nothing envstack can clear; clear the stores it writes to, or run envstack reset"}
}

func (s *httpStore) Schema(context.Context) (*Schema, error) {
	return &Schema{Store: s.name, Kind: "http", Key: []string{}, References: []*Ref{},
		Fields: []*Field{{Name: "method", Type: "string", Default: "POST"}, {Name: "path", Type: "string"},
			{Name: "body", Type: "json", Nullable: true}, {Name: "headers", Type: "object", Nullable: true}},
		Note: "a record is a request to the service's own API"}, nil
}

// wiremockStore is a mock's stubs and its log of recorded requests.
type wiremockStore struct{ name, base string }

func (s *wiremockStore) Name() string { return s.name }
func (s *wiremockStore) Kind() string { return "wiremock" }

// Insert adds a stub, written as WireMock's own mapping JSON.
func (s *wiremockStore) Insert(ctx context.Context, rec Record) (Record, error) {
	if _, ok := rec["request"]; !ok {
		return nil, &RefusedError{Store: s.name, Err: errors.New(`a WireMock record is a stub mapping, with "request" and "response"`)}
	}
	status, body, err := call(ctx, s.name, http.MethodPost, s.base+"/__admin/mappings", rec, nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("WireMock answered %d: %s", status, show(body))}
	}
	if m, ok := body.(map[string]any); ok {
		return m, nil
	}
	return rec, nil
}

// Clear puts the stubs back to the mapping files and empties the log.
func (s *wiremockStore) Clear(ctx context.Context) error {
	for _, c := range [][2]string{{http.MethodPost, "/__admin/mappings/reset"}, {http.MethodDelete, "/__admin/requests"}} {
		status, body, err := call(ctx, s.name, c[0], s.base+c[1], nil, nil)
		if err != nil {
			return err
		}
		if status >= 300 {
			return fmt.Errorf("%s %s answered %d: %s", c[0], c[1], status, show(body))
		}
	}
	return nil
}

// Schema lists the stubs, one field per stub, named by method and URL.
func (s *wiremockStore) Schema(ctx context.Context) (*Schema, error) {
	status, body, err := call(ctx, s.name, http.MethodGet, s.base+"/__admin/mappings", nil, nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 {
		return nil, fmt.Errorf("WireMock answered %d: %s", status, show(body))
	}
	sc := &Schema{Store: s.name, Kind: "wiremock", Key: []string{"id"}, Fields: []*Field{}, References: []*Ref{}}
	m, _ := body.(map[string]any)
	list, _ := m["mappings"].([]any)
	for _, x := range list {
		mp, _ := x.(map[string]any)
		req, _ := mp["request"].(map[string]any)
		method, _ := req["method"].(string)
		u := ""
		for _, k := range []string{"url", "urlPath", "urlPattern", "urlPathPattern"} {
			if v, ok := req[k].(string); ok {
				u = v
			}
		}
		sc.Fields = append(sc.Fields, &Field{Name: strings.TrimSpace(method + " " + u), Type: "stub"})
	}
	sc.Note = fmt.Sprintf("%d stubs", len(sc.Fields))
	return sc, nil
}

// show writes an answer's body back as the JSON it came as.
func show(body any) string {
	if s, ok := body.(string); ok {
		return s
	}
	b, _ := json.Marshal(body)
	return string(b)
}
