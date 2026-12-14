package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	aero "github.com/aerospike/aerospike-client-go/v8"
	"github.com/aerospike/aerospike-client-go/v8/types"
)

// aeroStore is one set in one Aerospike namespace.
type aeroStore struct {
	name, url, ns, set string
}

func (s *aeroStore) Name() string { return s.name }
func (s *aeroStore) Kind() string { return "aerospike" }

func openAerospike(c Component, name, path string) (Store, error) {
	ns, set, ok := strings.Cut(path, ".")
	if !ok || ns == "" || set == "" {
		return nil, &NotFoundError{Name: name, Why: "an Aerospike store is " + c.Name + ".NAMESPACE.SET"}
	}
	return &aeroStore{name: name, url: c.URL, ns: ns, set: set}, nil
}

func aeroDial(raw string) (*aero.Client, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil, err
	}
	port := 3000
	if p := u.Port(); p != "" {
		if port, err = strconv.Atoi(p); err != nil {
			return nil, err
		}
	}
	p := aero.NewClientPolicy()
	p.Timeout = 10 * time.Second
	c, aerr := aero.NewClientWithPolicy(p, u.Hostname(), port)
	if aerr != nil {
		return nil, aerr
	}
	return c, nil
}

func (s *aeroStore) dial() (*aero.Client, error) {
	c, err := aeroDial(s.url)
	if err != nil {
		return nil, &UnreachableError{Store: s.name, Err: err}
	}
	return c, nil
}

// aeroErr tells a refused write from a server that can't be reached.
func aeroErr(store string, err aero.Error) error {
	// The outermost error is the last answer; earlier ones in the chain
	// can be retries that ran out of connections, so only it decides.
	var top *aero.AerospikeError
	if !errors.As(err, &top) {
		return &RefusedError{Store: store, Err: err}
	}
	switch top.ResultCode {
	case types.TIMEOUT, types.NETWORK_ERROR, types.INVALID_NODE_ERROR, types.SERVER_NOT_AVAILABLE,
		types.NO_AVAILABLE_CONNECTIONS_TO_NODE, types.MAX_RETRIES_EXCEEDED:
		return &UnreachableError{Store: store, Err: err}
	}
	msg, _, _ := strings.Cut(top.Error(), "\n")
	return &RefusedError{Store: store, Err: errors.New(msg)}
}

// aeroSets lists the sets with records ever written, as ns.set.
func aeroSets(c Component) ([]string, error) {
	cl, err := aeroDial(c.URL)
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	nodes := cl.GetNodes()
	if len(nodes) == 0 {
		return nil, errors.New("no Aerospike node answered")
	}
	info, aerr := nodes[0].RequestInfo(aero.NewInfoPolicy(), "namespaces")
	if aerr != nil {
		return nil, aerr
	}
	seen := map[string]bool{}
	for _, ns := range strings.Split(info["namespaces"], ";") {
		if ns == "" {
			continue
		}
		cmd := "sets/" + ns
		sets, aerr := nodes[0].RequestInfo(aero.NewInfoPolicy(), cmd)
		if aerr != nil {
			return nil, aerr
		}
		for _, entry := range strings.Split(sets[cmd], ";") {
			for _, kv := range strings.Split(entry, ":") {
				if v, ok := strings.CutPrefix(kv, "set="); ok && v != "" {
					seen[ns+"."+v] = true
				}
			}
		}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out, nil
}

// aeroValue turns a JSON value into one Aerospike keeps: whole numbers
// as integers, lists and objects as Aerospike lists and maps.
func aeroValue(v any) any {
	switch x := v.(type) {
	case json.Number:
		if n, err := x.Int64(); err == nil {
			return n
		}
		f, _ := x.Float64()
		return f
	case float64:
		if x == float64(int64(x)) {
			return int64(x)
		}
		return x
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = aeroValue(e)
		}
		return out
	case map[string]any:
		out := make(map[any]any, len(x))
		for k, e := range x {
			out[k] = aeroValue(e)
		}
		return out
	}
	return v
}

// jsonValue turns what Aerospike returns back into JSON's shapes.
func jsonValue(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = jsonValue(e)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(x))
		for k, e := range x {
			out[fmt.Sprint(k)] = jsonValue(e)
		}
		return out
	case int:
		return int64(x)
	}
	return v
}

// Insert writes {key, bins, ttl_s} and reads the record back.
func (s *aeroStore) Insert(_ context.Context, rec Record) (Record, error) {
	for k := range rec {
		if k != "key" && k != "bins" && k != "ttl_s" {
			return nil, &RefusedError{Store: s.name, Err: fmt.Errorf("an Aerospike record has key, bins and ttl_s, not %s", k)}
		}
	}
	keyVal := aeroValue(rec["key"])
	switch keyVal.(type) {
	case string, int64:
	default:
		return nil, &RefusedError{Store: s.name, Err: errors.New(`an Aerospike record needs "key", a string or a whole number`)}
	}
	bins, ok := rec["bins"].(map[string]any)
	if !ok || len(bins) == 0 {
		return nil, &RefusedError{Store: s.name, Err: errors.New(`an Aerospike record needs "bins", an object with at least one bin`)}
	}
	cl, err := s.dial()
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	key, aerr := aero.NewKey(s.ns, s.set, keyVal)
	if aerr != nil {
		return nil, &RefusedError{Store: s.name, Err: aerr}
	}
	bm := aero.BinMap{}
	for k, v := range bins {
		bm[k] = aeroValue(v)
	}
	wp := aero.NewWritePolicy(0, 0)
	wp.SendKey = true
	if t := rec["ttl_s"]; t != nil {
		n, ok := toInt(t)
		switch {
		case ok && n == -1:
			wp.Expiration = aero.TTLDontExpire
		case !ok || n <= 0 || n > 1<<31:
			return nil, &RefusedError{Store: s.name, Err: errors.New("ttl_s must be a whole number of seconds above 0, or -1 for never")}
		default:
			wp.Expiration = uint32(n)
		}
	}
	if aerr := cl.Put(wp, key, bm); aerr != nil {
		return nil, aeroErr(s.name, aerr)
	}
	got, aerr := cl.Get(nil, key)
	if aerr != nil {
		return nil, aeroErr(s.name, aerr)
	}
	out := map[string]any{}
	for k, v := range got.Bins {
		out[k] = jsonValue(v)
	}
	ttl := int64(got.Expiration)
	if got.Expiration == aero.TTLDontExpire {
		ttl = -1
	}
	return Record{"key": rec["key"], "bins": out, "ttl_s": ttl, "generation": got.Generation}, nil
}

// Clear truncates the set.
func (s *aeroStore) Clear(context.Context) error {
	cl, err := s.dial()
	if err != nil {
		return err
	}
	defer cl.Close()
	// No cut-off time: the server's own clock decides, since the host's
	// can run ahead of the container's.
	if aerr := cl.Truncate(nil, s.ns, s.set, nil); aerr != nil {
		return aeroErr(s.name, aerr)
	}
	return nil
}

// Schema samples up to 100 records and lists the bins they have.
func (s *aeroStore) Schema(context.Context) (*Schema, error) {
	cl, err := s.dial()
	if err != nil {
		return nil, err
	}
	defer cl.Close()
	sp := aero.NewScanPolicy()
	sp.MaxRecords = 100
	rs, aerr := cl.ScanAll(sp, s.ns, s.set)
	if aerr != nil {
		return nil, aeroErr(s.name, aerr)
	}
	defer rs.Close()
	types := map[string]map[string]bool{}
	n := 0
	for r := range rs.Results() {
		if r.Err != nil {
			return nil, aeroErr(s.name, r.Err)
		}
		n++
		for b, v := range r.Record.Bins {
			if types[b] == nil {
				types[b] = map[string]bool{}
			}
			types[b][aeroType(v)] = true
		}
	}
	sc := &Schema{Store: s.name, Kind: "aerospike", Key: []string{"key"}, Fields: []*Field{}, References: []*Ref{},
		Note: fmt.Sprintf("bins seen in %d sampled records", n)}
	for _, b := range sortedKeys(types) {
		ts := sortedKeys(types[b])
		// Aerospike bins are always optional.
		sc.Fields = append(sc.Fields, &Field{Name: b, Type: strings.Join(ts, "|"), Nullable: true})
	}
	return sc, nil
}

func aeroType(v any) string {
	switch v.(type) {
	case string:
		return "string"
	case int, int64:
		return "integer"
	case float64:
		return "float"
	case bool:
		return "bool"
	case []any:
		return "list"
	case map[any]any:
		return "map"
	case []byte:
		return "bytes"
	}
	return fmt.Sprintf("%T", v)
}
