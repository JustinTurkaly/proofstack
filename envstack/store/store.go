// Package store gives every place data lives the same small interface:
// insert a record, clear what the store manages, and describe its schema.
// Factories, datasets and reset points use it; checking data after a test
// is Proofstack's job.
//
// A store is named after the stack file's component and a path inside it:
// db.app.campaigns is table campaigns in database app of dependency db,
// cache or cache.session:* is a Redis key pattern, bus.orders is a Pulsar
// topic, kv.test.users an Aerospike set, a mock's name is its
// WireMock stubs, and a real service's name is its HTTP API.
package store

import (
	"context"
	"fmt"
	"net/url"
	"sort"
	"strings"
)

// Record is one record, as JSON would hold it.
type Record = map[string]any

// Store is one place data lives.
type Store interface {
	Name() string
	Kind() string
	// Insert writes rec and returns it as the store kept it, with the
	// values the store filled in (a generated key, a default).
	Insert(ctx context.Context, rec Record) (Record, error)
	// Clear removes the data the store manages for the instance.
	Clear(ctx context.Context) error
	// Schema describes the fields, keys and references the store can see.
	Schema(ctx context.Context) (*Schema, error)
}

// Schema is one store's shape, the same JSON for every kind.
type Schema struct {
	Store      string   `json:"store"`
	Kind       string   `json:"kind"`
	Key        []string `json:"key"`
	Fields     []*Field `json:"fields"`
	References []*Ref   `json:"references"`
	// Checks are the table's checks over more than one field; a check on
	// one field is that field's Check.
	Checks []*TableCheck `json:"checks,omitempty"`
	Note   string        `json:"note,omitempty"`
}

// TableCheck is a check over several fields.
type TableCheck struct {
	Fields []string `json:"fields"`
	Check  string   `json:"check"`
}

// Field is one field of a store.
type Field struct {
	Name     string   `json:"name"`
	Type     string   `json:"type"`
	Nullable bool     `json:"nullable"`
	Default  string   `json:"default,omitempty"`
	Enum     []string `json:"enum,omitempty"`
	Check    string   `json:"check,omitempty"`
}

// Ref says that fields point at another store's key.
type Ref struct {
	Fields []string `json:"fields"`
	Store  string   `json:"store"`
	To     []string `json:"to"`
}

// Component is one part of the stack, with its real address.
type Component struct {
	Name string
	Mode string // real or mock
	Dep  bool   // a dependency, not a host service
	URL  string
	// Ports maps the container's ports to the host's, for a dependency.
	Ports map[string]int
}

// kind says which store a component's address makes.
func (c Component) kind() string {
	if c.Mode == "mock" {
		return "wiremock"
	}
	u, err := url.Parse(c.URL)
	if err != nil {
		return ""
	}
	switch u.Scheme {
	case "postgres", "postgresql":
		return "postgres"
	case "redis":
		return "redis"
	case "pulsar":
		return "pulsar"
	case "aerospike":
		return "aerospike"
	case "http", "https":
		if !c.Dep {
			return "http"
		}
	}
	return ""
}

// Info is one store a stack offers.
type Info struct {
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Component string `json:"component"`
}

// UnreachableError is a store whose component didn't answer.
type UnreachableError struct {
	Store string
	Err   error
}

func (e *UnreachableError) Error() string {
	return fmt.Sprintf("store %s can't be reached: %v", e.Store, e.Err)
}

func (e *UnreachableError) Unwrap() error { return e.Err }

// RefusedError is a record the store refused, with the store's words.
type RefusedError struct {
	Store string
	Err   error
	// Field is the field the store blamed, when it said which.
	Field string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("store %s refused the record: %v", e.Store, e.Err)
}

func (e *RefusedError) Unwrap() error { return e.Err }

// UnsupportedError is an action a kind of store can't do.
type UnsupportedError struct{ Store, Why string }

func (e *UnsupportedError) Error() string { return "store " + e.Store + " can't do that: " + e.Why }

// NotFoundError is a store name the stack doesn't offer.
type NotFoundError struct{ Name, Why string }

func (e *NotFoundError) Error() string { return "no store named " + e.Name + ": " + e.Why }

// List names every store the components offer. Postgres tables are read
// from the live databases.
func List(ctx context.Context, comps []Component) ([]*Info, error) {
	out := []*Info{}
	for _, c := range comps {
		switch k := c.kind(); k {
		case "postgres":
			tables, err := pgTables(ctx, c)
			if err != nil {
				return nil, &UnreachableError{Store: c.Name, Err: err}
			}
			for _, t := range tables {
				out = append(out, &Info{Name: c.Name + "." + t, Kind: k, Component: c.Name})
			}
		case "pulsar", "aerospike":
			var names []string
			var err error
			if k == "pulsar" {
				names, err = pulsarTopics(ctx, c)
			} else {
				names, err = aeroSets(c)
			}
			if err != nil {
				return nil, &UnreachableError{Store: c.Name, Err: err}
			}
			for _, n := range names {
				out = append(out, &Info{Name: c.Name + "." + n, Kind: k, Component: c.Name})
			}
		case "":
			// A plugin that won't describe itself is left out here; data
			// schema or insert on that store shows why.
			if p, err := pluginKind(ctx, c); err == nil && p != nil {
				out = append(out, &Info{Name: c.Name, Kind: p.Name, Component: c.Name})
			}
		default:
			out = append(out, &Info{Name: c.Name, Kind: k, Component: c.Name})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// Open finds the store called name.
func Open(ctx context.Context, comps []Component, name string) (Store, error) {
	head, path, _ := strings.Cut(name, ".")
	for _, c := range comps {
		if c.Name != head {
			continue
		}
		switch c.kind() {
		case "postgres":
			return openPostgres(ctx, c, name, path)
		case "redis":
			return &redisStore{name: name, url: c.URL, pattern: path}, nil
		case "pulsar":
			return openPulsar(c, name, path)
		case "aerospike":
			return openAerospike(c, name, path)
		case "wiremock":
			if path != "" {
				return nil, &NotFoundError{Name: name, Why: "a mock's store is its name alone: " + head}
			}
			return &wiremockStore{name: name, base: strings.TrimRight(c.URL, "/")}, nil
		case "http":
			if path != "" {
				return nil, &NotFoundError{Name: name, Why: "a service's store is its name alone: " + head}
			}
			return &httpStore{name: name, base: strings.TrimRight(c.URL, "/")}, nil
		}
		p, err := pluginKind(ctx, c)
		if err != nil {
			return nil, err
		}
		if p != nil {
			return &pluginStore{name: name, url: c.URL, path: path, p: p}, nil
		}
		return nil, &NotFoundError{Name: name, Why: head + " has no store envstack can write to; a store plugin named " + "envstack-store-SCHEME on PATH adds one, where SCHEME is its address's scheme"}
	}
	return nil, &NotFoundError{Name: name, Why: "the stack has no part named " + head}
}
