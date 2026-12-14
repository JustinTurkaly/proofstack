package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

// pulsarStore is one Pulsar topic, written and described through the
// broker's HTTP API, so envstack needs no Pulsar client.
type pulsarStore struct {
	name, admin string
	topic       string // tenant/namespace/topic
	path        string // the topic with each part escaped, for URLs
}

func (s *pulsarStore) Name() string { return s.name }
func (s *pulsarStore) Kind() string { return "pulsar" }

// pulsarAdmin is the broker's HTTP address: its published port 8080.
func pulsarAdmin(c Component) (string, error) {
	u, err := url.Parse(c.URL)
	if err != nil {
		return "", err
	}
	p := c.Ports["8080"]
	if p == 0 {
		return "", fmt.Errorf("%s publishes no port 8080, the broker's HTTP API; publish it in the compose file", c.Name)
	}
	return fmt.Sprintf("http://%s:%d", u.Hostname(), p), nil
}

func openPulsar(c Component, name, path string) (Store, error) {
	admin, err := pulsarAdmin(c)
	if err != nil {
		return nil, &NotFoundError{Name: name, Why: err.Error()}
	}
	if path == "" {
		return nil, &NotFoundError{Name: name, Why: "a Pulsar store is " + c.Name + ".TOPIC, or " + c.Name + ".TENANT/NAMESPACE/TOPIC"}
	}
	topic := path
	if strings.Count(path, "/") == 0 {
		topic = "public/default/" + path
	}
	parts := strings.Split(topic, "/")
	if len(parts) != 3 || parts[0] == "" || parts[1] == "" || parts[2] == "" {
		return nil, &NotFoundError{Name: name, Why: "a Pulsar topic is TOPIC, in public/default, or TENANT/NAMESPACE/TOPIC"}
	}
	for i, p := range parts {
		parts[i] = url.PathEscape(p)
	}
	return &pulsarStore{name: name, admin: admin, topic: topic, path: strings.Join(parts, "/")}, nil
}

// pulsarTopics lists the persistent topics of every tenant but Pulsar's
// own, as the store names them.
func pulsarTopics(ctx context.Context, c Component) ([]string, error) {
	admin, err := pulsarAdmin(c)
	if err != nil {
		return nil, err
	}
	get := func(path string) ([]string, error) {
		status, body, err := call(ctx, c.Name, http.MethodGet, admin+path, nil, nil)
		if err != nil {
			return nil, err
		}
		if status >= 300 {
			return nil, fmt.Errorf("GET %s answered %d: %s", path, status, show(body))
		}
		var out []string
		b, _ := json.Marshal(body)
		return out, json.Unmarshal(b, &out)
	}
	tenants, err := get("/admin/v2/tenants")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, t := range tenants {
		if t == "pulsar" || t == "sample" {
			continue
		}
		nss, err := get("/admin/v2/namespaces/" + t)
		if err != nil {
			return nil, err
		}
		for _, ns := range nss {
			topics, err := get("/admin/v2/persistent/" + ns)
			if err != nil {
				return nil, err
			}
			for _, full := range topics {
				short := strings.TrimPrefix(full, "persistent://")
				if strings.Contains(short, "/__") { // system topics
					continue
				}
				out = append(out, strings.TrimPrefix(short, "public/default/"))
			}
		}
	}
	sort.Strings(out)
	return out, nil
}

func (s *pulsarStore) adminCall(ctx context.Context, method, path string, body any) (int, any, error) {
	return call(ctx, s.name, method, s.admin+path, body, nil)
}

// Insert publishes {value, key, properties}: a string value as it is,
// anything else as JSON. The topic is made when it doesn't exist yet.
func (s *pulsarStore) Insert(ctx context.Context, rec Record) (Record, error) {
	for k := range rec {
		if k != "value" && k != "key" && k != "properties" {
			return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("a Pulsar record has value, key and properties, not %s", k)}
		}
	}
	if rec["value"] == nil {
		return nil, &RefusedError{Store: s.name, Err: errors.New(`a Pulsar record needs "value"`)}
	}
	msg := map[string]any{"payload": scalar(rec["value"])}
	if k := rec["key"]; k != nil {
		msg["key"] = scalar(k)
	}
	if p, ok := rec["properties"].(map[string]any); ok {
		props := map[string]string{}
		for k, v := range p {
			props[k] = scalar(v)
		}
		msg["properties"] = props
	} else if rec["properties"] != nil {
		return nil, &RefusedError{Store: s.name, Err: errors.New(`"properties" must be an object`)}
	}
	status, body, err := s.adminCall(ctx, http.MethodPut, "/admin/v2/persistent/"+s.path, nil)
	if err != nil {
		return nil, err
	}
	if status >= 300 && status != http.StatusConflict {
		return nil, s.statusErr(fmt.Sprintf("making topic %s", s.topic), status, body)
	}
	req := map[string]any{"producerName": "envstack", "messages": []any{msg}}
	// A topic with a registered schema takes messages under that schema;
	// without its version the REST producer offers a string schema, which
	// the broker refuses.
	if st, sb, err := s.adminCall(ctx, http.MethodGet, "/admin/v2/schemas/"+s.path+"/schema", nil); err == nil && st < 300 {
		if m, ok := sb.(map[string]any); ok {
			if v, ok := m["version"].(float64); ok {
				req["schemaVersion"] = int64(v)
			}
		}
	}
	status, body, err = s.adminCall(ctx, http.MethodPost, "/topics/persistent/"+s.path, req)
	if err != nil {
		return nil, err
	}
	var res struct {
		Results []struct {
			MessageID string `json:"messageId"`
			ErrorCode int    `json:"errorCode"`
			ErrorMsg  string `json:"errorMsg"`
		} `json:"messagePublishResults"`
	}
	if status >= 300 {
		return nil, s.statusErr("publishing", status, body)
	}
	b, _ := json.Marshal(body)
	if json.Unmarshal(b, &res) != nil || len(res.Results) != 1 || res.Results[0].ErrorCode != 0 {
		return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("publishing answered %d: %s", status, show(body))}
	}
	out := Record{"message_id": res.Results[0].MessageID, "topic": s.topic, "value": rec["value"]}
	if k := rec["key"]; k != nil {
		out["key"] = k
	}
	if p := rec["properties"]; p != nil {
		out["properties"] = p
	}
	return out, nil
}

// statusErr sorts a broker's answer: a missing tenant or namespace is
// not found, a broker error is unreachable, anything else a refusal.
func (s *pulsarStore) statusErr(what string, status int, body any) error {
	err := fmt.Errorf("%s answered %d: %s", what, status, show(body))
	switch {
	case status == http.StatusNotFound:
		return &NotFoundError{Name: s.name, Why: err.Error()}
	case status >= 500:
		return &UnreachableError{Store: s.name, Err: err}
	}
	return &RefusedError{Store: s.name, Err: err}
}

func (s *pulsarStore) subscriptions(ctx context.Context) ([]string, bool, error) {
	status, body, err := s.adminCall(ctx, http.MethodGet, "/admin/v2/persistent/"+s.path+"/subscriptions", nil)
	if err != nil {
		return nil, false, err
	}
	if status == http.StatusNotFound {
		return nil, false, nil
	}
	if status >= 300 {
		return nil, false, fmt.Errorf("listing subscriptions answered %d: %s", status, show(body))
	}
	var subs []string
	b, _ := json.Marshal(body)
	if err := json.Unmarshal(b, &subs); err != nil {
		return nil, false, err
	}
	sort.Strings(subs)
	return subs, true, nil
}

// Clear marks every message read on every subscription, so consumers
// see nothing left, and truncates the topic's closed ledgers. A topic
// that doesn't exist yet has nothing to clear.
func (s *pulsarStore) Clear(ctx context.Context) error {
	subs, exists, err := s.subscriptions(ctx)
	if err != nil || !exists {
		return err
	}
	for _, sub := range subs {
		status, body, err := s.adminCall(ctx, http.MethodPost,
			"/admin/v2/persistent/"+s.path+"/subscription/"+url.PathEscape(sub)+"/skip_all", nil)
		if err != nil {
			return err
		}
		if status >= 300 {
			return fmt.Errorf("skipping subscription %s answered %d: %s", sub, status, show(body))
		}
	}
	status, body, err := s.adminCall(ctx, http.MethodDelete, "/admin/v2/persistent/"+s.path+"/truncate", nil)
	if err != nil {
		return err
	}
	if status >= 300 {
		return fmt.Errorf("truncating %s answered %d: %s", s.topic, status, show(body))
	}
	return nil
}

// Schema gives the topic's registered schema, its fields when the schema
// is JSON or Avro, and each subscription's backlog.
func (s *pulsarStore) Schema(ctx context.Context) (*Schema, error) {
	subs, exists, err := s.subscriptions(ctx)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, &NotFoundError{Name: s.name, Why: "the broker has no topic " + s.topic + " yet; envstack data insert makes it"}
	}
	sc := &Schema{Store: s.name, Kind: "pulsar", Key: []string{"key"}, Fields: []*Field{}, References: []*Ref{}}
	status, body, err := s.adminCall(ctx, http.MethodGet, "/admin/v2/schemas/"+s.path+"/schema", nil)
	if err != nil {
		return nil, err
	}
	typ := "bytes"
	if m, ok := body.(map[string]any); ok && status < 300 {
		if t, ok := m["type"].(string); ok {
			typ = strings.ToLower(t)
		}
		var def struct {
			Fields []struct {
				Name string `json:"name"`
				Type any    `json:"type"`
			} `json:"fields"`
		}
		if d, ok := m["data"].(string); ok && json.Unmarshal([]byte(d), &def) == nil {
			for _, f := range def.Fields {
				t, null := avroType(f.Type)
				sc.Fields = append(sc.Fields, &Field{Name: f.Name, Type: t, Nullable: null})
			}
		}
	}
	if len(sc.Fields) == 0 {
		sc.Fields = append(sc.Fields, &Field{Name: "value", Type: typ})
	}
	backlog := []string{}
	_, st, err := s.adminCall(ctx, http.MethodGet, "/admin/v2/persistent/"+s.path+"/stats", nil)
	if err != nil {
		return nil, err
	}
	stats, _ := st.(map[string]any)
	subStats, _ := stats["subscriptions"].(map[string]any)
	for _, sub := range subs {
		n := 0.0
		if x, ok := subStats[sub].(map[string]any); ok {
			n, _ = x["msgBacklog"].(float64)
		}
		backlog = append(backlog, fmt.Sprintf("%s %d", sub, int64(n)))
	}
	sc.Note = fmt.Sprintf("schema %s; subscriptions with their backlog: %s", typ, strings.Join(backlog, ", "))
	if len(subs) == 0 {
		sc.Note = fmt.Sprintf("schema %s; no subscriptions", typ)
	}
	return sc, nil
}

// avroType names an Avro field's type, and whether it can be null.
func avroType(t any) (string, bool) {
	switch x := t.(type) {
	case string:
		return x, false
	case []any:
		var names []string
		null := false
		for _, e := range x {
			if e == "null" {
				null = true
				continue
			}
			n, _ := avroType(e)
			names = append(names, n)
		}
		return strings.Join(names, "|"), null
	case map[string]any:
		if n, ok := x["type"].(string); ok {
			return n, false
		}
	}
	return "unknown", false
}
