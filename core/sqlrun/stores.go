package sqlrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	aero "github.com/aerospike/aerospike-client-go/v8"
	"github.com/aerospike/aerospike-client-go/v8/types"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/internal/resp"
	"github.com/JustinTurkaly/proofstack/internal/storeplugin"
)

// Read reads a data step's records with plain clients: Redis over its
// own protocol, Aerospike with its Go client, and Pulsar and WireMock
// over HTTP. It sends reads only.
func Read(ctx context.Context, conn string, d plan.Data) ([]Record, error) {
	switch d.Store {
	case plan.StoreRedis:
		return readRedis(ctx, conn, d.Command)
	case plan.StoreAerospike:
		return readAerospike(ctx, conn, d)
	case plan.StorePulsar:
		return readPulsar(ctx, conn, d.Topic)
	case plan.StoreWireMock:
		return readWireMock(ctx, conn, d.Method, d.Path)
	}
	return readPlugin(ctx, conn, d)
}

// readPlugin reads through the store plugin envstack-store-STORE on PATH.
func readPlugin(ctx context.Context, conn string, d plan.Data) ([]Record, error) {
	p, err := storeplugin.Find(ctx, d.Store)
	if errors.Is(err, storeplugin.ErrNotFound) {
		return nil, fmt.Errorf("%q isn't a built-in store, and no %s%s is on PATH to read it", d.Store, storeplugin.Prefix, d.Store)
	}
	if err != nil {
		return nil, err
	}
	recs, err := p.Read(ctx, storeplugin.Request{URL: conn, Path: d.Path, Key: d.Key})
	if err != nil {
		return nil, err
	}
	out := make([]Record, len(recs))
	for i, r := range recs {
		out[i] = r
	}
	return out, nil
}

func readRedis(ctx context.Context, conn string, cmd []string) ([]Record, error) {
	if len(cmd) == 0 {
		return nil, errors.New("a redis read needs a command")
	}
	name := strings.ToUpper(cmd[0])
	if n, ok := plan.RedisReads[name]; !ok || len(cmd) != n {
		return nil, fmt.Errorf("%q is not a read a data step sends", strings.Join(cmd, " "))
	}
	if !strings.HasPrefix(conn, "redis://") && !strings.HasPrefix(conn, "rediss://") {
		return nil, errors.New("a redis connection is a redis:// address")
	}
	rc, err := resp.Dial(ctx, conn)
	if err != nil {
		return nil, fmt.Errorf("can't reach Redis: %v", err)
	}
	defer rc.Close()
	if name == "SCAN" {
		return redisScan(rc, cmd[1])
	}
	key := cmd[1]
	args := append([]string{name}, cmd[1:]...)
	if name != "GET" {
		n, err := rc.Do("EXISTS", key)
		if err != nil {
			return nil, err
		}
		if n == int64(0) {
			return nil, missing("Redis has no key %q", key)
		}
	}
	v, err := rc.Do(args...)
	if err != nil {
		return nil, err
	}
	switch name {
	case "GET":
		s, ok := v.(string)
		if !ok {
			return nil, missing("Redis has no key %q", key)
		}
		return []Record{keyed(key, decodeValue(s))}, nil
	case "HGET":
		s, ok := v.(string)
		if !ok {
			return nil, missing("Redis key %q has no field %q", key, cmd[2])
		}
		return []Record{{"key": key, "field": cmd[2], "value": decodeValue(s)}}, nil
	case "HGETALL":
		return []Record{hashRecord(key, v)}, nil
	}
	var out []Record // SMEMBERS, LRANGE, ZRANGE: one record per member
	list, _ := v.([]any)
	for _, m := range list {
		s, _ := m.(string)
		out = append(out, keyed(key, decodeValue(s)))
	}
	return out, nil
}

// redisScan reads every key that matches a pattern, each as one record.
func redisScan(rc *resp.Conn, pattern string) ([]Record, error) {
	var keys []string
	cursor := "0"
	for {
		v, err := rc.Do("SCAN", cursor, "MATCH", pattern, "COUNT", "200")
		if err != nil {
			return nil, err
		}
		pair, _ := v.([]any)
		if len(pair) != 2 {
			return nil, errors.New("unexpected SCAN reply from Redis")
		}
		cursor, _ = pair[0].(string)
		batch, _ := pair[1].([]any)
		for _, k := range batch {
			if s, ok := k.(string); ok {
				keys = append(keys, s)
			}
		}
		if len(keys) > MaxRecords {
			return nil, fmt.Errorf("more than %d keys match %q; narrow the pattern", MaxRecords, pattern)
		}
		if cursor == "0" || cursor == "" {
			break
		}
	}
	sort.Strings(keys)
	keys = uniq(keys)
	var out []Record
	for _, k := range keys {
		t, err := rc.Do("TYPE", k)
		if err != nil {
			return nil, err
		}
		switch t {
		case "string":
			v, err := rc.Do("GET", k)
			if err != nil {
				return nil, err
			}
			s, _ := v.(string)
			out = append(out, keyed(k, decodeValue(s)))
		case "hash":
			v, err := rc.Do("HGETALL", k)
			if err != nil {
				return nil, err
			}
			out = append(out, hashRecord(k, v))
		case "list", "set", "zset":
			cmd := map[string][]string{"list": {"LRANGE", k, "0", "-1"}, "set": {"SMEMBERS", k}, "zset": {"ZRANGE", k, "0", "-1"}}[t.(string)]
			v, err := rc.Do(cmd...)
			if err != nil {
				return nil, err
			}
			var vals []any
			list, _ := v.([]any)
			for _, m := range list {
				s, _ := m.(string)
				vals = append(vals, decodeValue(s))
			}
			out = append(out, Record{"key": k, "value": vals})
		case "none":
			// Gone between SCAN and TYPE.
		default:
			out = append(out, Record{"key": k, "type": t})
		}
	}
	return out, nil
}

func hashRecord(key string, v any) Record {
	r := Record{}
	flat, _ := v.([]any)
	for i := 0; i+1 < len(flat); i += 2 {
		f, _ := flat[i].(string)
		s, _ := flat[i+1].(string)
		r[f] = decodeValue(s)
	}
	if _, taken := r["key"]; !taken {
		r["key"] = key
	}
	return r
}

func uniq(xs []string) []string {
	out := xs[:0]
	for i, x := range xs {
		if i == 0 || x != xs[i-1] {
			out = append(out, x)
		}
	}
	return out
}

func readAerospike(ctx context.Context, conn string, d plan.Data) ([]Record, error) {
	u, err := url.Parse(conn)
	if err != nil || u.Scheme != "aerospike" {
		return nil, errors.New("an aerospike connection is an aerospike://host:port address")
	}
	port := 3000
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return nil, errors.New("the aerospike address has a port that is not a number")
		}
	}
	pol := aero.NewClientPolicy()
	pol.Timeout = 10 * time.Second
	if dl, ok := ctx.Deadline(); ok {
		pol.Timeout = time.Until(dl)
	}
	if n := u.User.Username(); n != "" {
		pol.User = n
		pol.Password, _ = u.User.Password()
	}
	cl, aerr := aero.NewClientWithPolicy(pol, u.Hostname(), port)
	if aerr != nil {
		return nil, fmt.Errorf("can't reach Aerospike: %v", firstLine(aerr))
	}
	defer cl.Close()
	if err := aeroHas(cl, d.Namespace, d.Set, d.Key == ""); err != nil {
		return nil, err
	}
	if d.Key != "" {
		var key *aero.Key
		if n, err := strconv.ParseInt(d.Key, 10, 64); err == nil {
			key, aerr = aero.NewKey(d.Namespace, d.Set, n)
		} else {
			key, aerr = aero.NewKey(d.Namespace, d.Set, d.Key)
		}
		if aerr != nil {
			return nil, aerr
		}
		rec, aerr := cl.Get(nil, key)
		if aerr != nil {
			if aerr.Matches(types.KEY_NOT_FOUND_ERROR) {
				return nil, missing("Aerospike has no record with key %s in %s.%s", d.Key, d.Namespace, d.Set)
			}
			return nil, errors.New(firstLine(aerr))
		}
		return []Record{binsRecord(d.Key, rec)}, nil
	}
	sp := aero.NewScanPolicy()
	sp.MaxRecords = MaxRecords + 1
	rs, aerr := cl.ScanAll(sp, d.Namespace, d.Set)
	if aerr != nil {
		return nil, errors.New(firstLine(aerr))
	}
	defer rs.Close()
	var out []Record
	for res := range rs.Results() {
		if res.Err != nil {
			return nil, errors.New(firstLine(res.Err))
		}
		var k any
		if res.Record.Key != nil && res.Record.Key.Value() != nil {
			k = res.Record.Key.Value().GetObject()
		} else if res.Record.Key != nil {
			k = fmt.Sprintf("%x", res.Record.Key.Digest())
		}
		out = append(out, binsRecord(k, res.Record))
		if len(out) > MaxRecords {
			return nil, fmt.Errorf("%s.%s holds more than %d records; look one up by key, or narrow the scan with where", d.Namespace, d.Set, MaxRecords)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return Text(out[i]["key"]) < Text(out[j]["key"]) })
	return out, nil
}

// aeroHas says which of a namespace and set is missing. A set no record
// was ever written to doesn't exist yet, which a key lookup reports as a
// missing record and a scan as a missing set.
func aeroHas(cl *aero.Client, ns, set string, needSet bool) error {
	nodes := cl.GetNodes()
	if len(nodes) == 0 {
		return errors.New("no Aerospike node answered")
	}
	info, aerr := nodes[0].RequestInfo(aero.NewInfoPolicy(), "namespaces", "sets/"+ns)
	if aerr != nil {
		return errors.New(firstLine(aerr))
	}
	if !contains(strings.Split(info["namespaces"], ";"), ns) {
		return missing("Aerospike has no namespace %q", ns)
	}
	if !needSet {
		return nil
	}
	for _, entry := range strings.Split(info["sets/"+ns], ";") {
		for _, kv := range strings.Split(entry, ":") {
			if v, ok := strings.CutPrefix(kv, "set="); ok && v == set {
				return nil
			}
		}
	}
	return missing("Aerospike has no set %q in namespace %q", set, ns)
}

func binsRecord(key any, rec *aero.Record) Record {
	r := Record{}
	for k, v := range rec.Bins {
		r[k] = aeroJSON(v)
	}
	if _, taken := r["key"]; !taken {
		r["key"] = key
	}
	return r
}

// aeroJSON turns what Aerospike returns into JSON's shapes.
func aeroJSON(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = aeroJSON(e)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[fmt.Sprint(k)] = aeroJSON(e)
		}
		return out
	case []byte:
		return string(x)
	case string:
		return decodeValue(x)
	}
	return v
}

// pulsarTopic is a topic as tenant/namespace/topic.
func pulsarTopic(t string) string {
	t = strings.TrimPrefix(strings.TrimPrefix(t, "persistent://"), "/")
	if !strings.Contains(t, "/") {
		t = "public/default/" + t
	}
	return t
}

func readPulsar(ctx context.Context, conn, topic string) ([]Record, error) {
	if !strings.HasPrefix(conn, "http://") && !strings.HasPrefix(conn, "https://") {
		return nil, errors.New("a pulsar connection is the broker's http:// admin address (port 8080), not a pulsar:// one")
	}
	t := pulsarTopic(topic)
	parts := strings.Split(t, "/")
	if len(parts) != 3 {
		return nil, fmt.Errorf("%q is not a topic; use orders, or tenant/namespace/topic", topic)
	}
	for i := range parts {
		parts[i] = url.PathEscape(parts[i])
	}
	base := strings.TrimRight(conn, "/") + "/admin/v2/persistent/" + strings.Join(parts, "/")
	status, body, _, err := get(ctx, base+"/stats")
	if err != nil {
		return nil, fmt.Errorf("can't reach the Pulsar broker: %v", err)
	}
	if status == http.StatusNotFound {
		return nil, missing("Pulsar has no topic %q", t)
	}
	if status != http.StatusOK {
		return nil, fmt.Errorf("the Pulsar broker answered %d for topic %s: %s", status, t, short(body))
	}
	var out []Record
	last := ""
	for pos := 1; ; pos++ {
		status, body, hdr, err := get(ctx, fmt.Sprintf("%s/examinemessage?initialPosition=earliest&messagePosition=%d", base, pos))
		if err != nil {
			return nil, fmt.Errorf("can't reach the Pulsar broker: %v", err)
		}
		if status != http.StatusOK {
			break // an empty topic, or past the last message
		}
		// Past the last message the broker answers with the last one
		// again, so the read stops at the first message seen twice.
		id := messageID(hdr, body)
		if id == last {
			break
		}
		last = id
		if pos > MaxRecords {
			return nil, fmt.Errorf("%s holds more than %d messages; narrow the read with where", t, MaxRecords)
		}
		var key any
		if k := hdr.Get("X-Pulsar-partition-key"); k != "" {
			key = k
		}
		r := keyed(key, decodeValue(string(body)))
		props := map[string]any{}
		for h, vs := range hdr {
			if p, ok := cutFold(h, "X-Pulsar-Property-"); ok && len(vs) > 0 {
				// HTTP folds header case, so property names come back
				// in lower case.
				props[strings.ToLower(p)] = vs[0]
			}
		}
		if _, taken := r["properties"]; !taken && len(props) > 0 {
			r["properties"] = props
		}
		out = append(out, r)
	}
	return out, nil
}

func readWireMock(ctx context.Context, conn, method, path string) ([]Record, error) {
	if !strings.HasPrefix(conn, "http://") && !strings.HasPrefix(conn, "https://") {
		return nil, errors.New("a wiremock connection is WireMock's http:// address")
	}
	q := map[string]any{"method": "ANY"}
	if method != "" {
		q["method"] = strings.ToUpper(method)
	}
	if path != "" {
		q["urlPath"] = path
	} else {
		q["urlPattern"] = ".*"
	}
	b, _ := json.Marshal(q)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(conn, "/")+"/__admin/requests/find", bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("can't reach WireMock: %v", err)
	}
	defer res.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("WireMock answered %d to the request journal: %s", res.StatusCode, short(body))
	}
	var found struct {
		Requests []struct {
			Method string `json:"method"`
			URL    string `json:"url"`
			Body   string `json:"body"`
		} `json:"requests"`
	}
	if err := json.Unmarshal(body, &found); err != nil {
		return nil, fmt.Errorf("WireMock's request journal is not JSON: %v", err)
	}
	if len(found.Requests) > MaxRecords {
		return nil, fmt.Errorf("WireMock holds more than %d matching requests; narrow the read with path or where", MaxRecords)
	}
	var out []Record
	for _, r := range found.Requests {
		rec := Record{"method": r.Method, "url": r.URL}
		if p, _, _ := strings.Cut(r.URL, "?"); p != "" {
			rec["path"] = p
		}
		if r.Body != "" {
			b := decodeValue(r.Body)
			if s, ok := b.(string); ok {
				// A JSON scalar body, or plain text.
				var v any
				if json.Unmarshal([]byte(s), &v) == nil {
					b = v
				}
			}
			rec["body"] = b
		}
		out = append(out, rec)
	}
	return out, nil
}

func get(ctx context.Context, u string) (int, []byte, http.Header, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return 0, nil, nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return 0, nil, nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, 8<<20))
	return res.StatusCode, b, res.Header, err
}

func short(b []byte) string {
	s := strings.TrimSpace(string(b))
	if len(s) > 200 {
		s = s[:200] + "…"
	}
	return s
}

func firstLine(err error) string {
	s, _, _ := strings.Cut(err.Error(), "\n")
	return s
}

func cutFold(s, prefix string) (string, bool) {
	if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
		return s[len(prefix):], true
	}
	return "", false
}

func contains(xs []string, x string) bool {
	for _, v := range xs {
		if v == x {
			return true
		}
	}
	return false
}

// messageID names a message examinemessage returned: its message ID
// where the broker sends one, otherwise what it sent about the message.
func messageID(hdr http.Header, body []byte) string {
	if id := hdr.Get("X-Pulsar-Message-Id"); id != "" {
		return id
	}
	return strings.Join([]string{hdr.Get("X-Pulsar-Publish-Time"), hdr.Get("X-Pulsar-Sequence-Id"),
		hdr.Get("X-Pulsar-Producer-Name"), hdr.Get("X-Pulsar-Partition-Key"), string(body)}, "\x00")
}
