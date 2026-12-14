// Package points saves and restores reset points: the data in an
// instance's stores at one moment, so reset can put it back in seconds
// without restarting anything.
//
// Postgres databases are copied to template databases inside the same
// server, which makes a restore a fast file copy. Redis keys are dumped to
// the instance's folder. WireMock mocks go back to their mapping files.
// Aerospike and Pulsar are listed as not reset here; the command clears
// them and writes the records a point keeps for them again.
package points

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/health"
)

// Default is the point up saves once the stack is first healthy, and the
// one reset goes back to.
const Default = "reset"

var reName = regexp.MustCompile(`^[a-z][a-z0-9_]{0,20}$`)

// Valid checks a point name: it becomes part of a Postgres database name.
func Valid(name string) error {
	if !reName.MatchString(name) {
		return fmt.Errorf("point name %q must start with a letter and use a-z, 0-9 and _, 21 characters at most", name)
	}
	return nil
}

// Store is one data store the instance runs.
type Store struct {
	Name string
	Mode string // real or mock
	URL  string // the real address, with its password
}

// Kind says how a store is saved, from its address.
func (s Store) Kind() string {
	if s.Mode == "mock" {
		return "wiremock"
	}
	u, err := url.Parse(s.URL)
	if err != nil || u.Scheme == "" {
		return "unknown"
	}
	switch u.Scheme {
	case "postgres", "postgresql":
		return "postgres"
	case "redis":
		return "redis"
	case "rediss":
		return "redis over TLS"
	case "pulsar", "pulsar+ssl":
		return "pulsar"
	case "aerospike":
		return "aerospike"
	case "http", "https":
		return "http"
	}
	return u.Scheme
}

// record is what a point remembers, written once every store is saved.
type record struct {
	Point   string     `json:"point"`
	Created time.Time  `json:"created"`
	Stores  []recStore `json:"stores"`
}

type recStore struct {
	Name      string   `json:"name"`
	Kind      string   `json:"kind"`
	Databases []string `json:"databases,omitempty"`
}

func pointDir(dir, point string) string { return filepath.Join(dir, "points", point) }

// Dir is the folder a point is saved in, where other files about it can go.
func Dir(dir, point string) string { return pointDir(dir, point) }

// Exists reports whether point was saved for the instance in dir.
func Exists(dir, point string) bool {
	_, err := os.Stat(filepath.Join(pointDir(dir, point), "point.json"))
	return err == nil
}

// RemoveAll forgets every point of the instance in dir. The Postgres
// templates go with the volumes when down removes them.
func RemoveAll(dir string) error { return os.RemoveAll(filepath.Join(dir, "points")) }

// Save saves the stores as point, replacing a point of that name.
func Save(ctx context.Context, dir, point string, stores []Store) (*health.Reset, error) {
	if err := Valid(point); err != nil {
		return nil, err
	}
	start := time.Now()
	r := &health.Reset{Point: point, Action: "saved", Stores: []*health.Store{}}
	pd := pointDir(dir, point)
	if err := os.MkdirAll(pd, 0o700); err != nil {
		return nil, err
	}
	rec := record{Point: point, Created: time.Now().UTC()}
	for _, s := range stores {
		res := &health.Store{Name: s.Name, Kind: s.Kind()}
		if res.Kind == "postgres" && maintenanceDB(s.URL) {
			res.Kind = "postgres (its postgres database)"
		}
		switch res.Kind {
		case "postgres":
			dbs, closed, err := pgSave(ctx, s.URL, point)
			res.Databases, res.ClosedConnections = dbs, closed
			fail(res, err, "check that the Postgres user may create databases (the image's default superuser can)")
		case "redis":
			n, err := redisSave(ctx, s.URL, filepath.Join(pd, "redis-"+s.Name+".json.new"))
			res.Keys = &n
			fail(res, err, "check that "+s.Name+" answers and allows DUMP")
		case "wiremock":
			res.State, res.Detail = "saved", "a mock goes back to its mapping files, with its request log cleared"
		default:
			notReset(res)
		}
		if res.State == "" {
			res.State = "saved"
		}
		rec.Stores = append(rec.Stores, recStore{Name: s.Name, Kind: res.Kind, Databases: res.Databases})
		r.Stores = append(r.Stores, res)
	}
	r.TookMS = time.Since(start).Milliseconds()
	if r.Failed() {
		for _, st := range rec.Stores {
			_ = os.Remove(filepath.Join(pd, "redis-"+st.Name+".json.new"))
		}
		return r, nil
	}
	// Every store is saved: the new Redis dumps replace the old ones,
	// then the record says the point is whole.
	for _, st := range rec.Stores {
		if st.Kind == "redis" {
			f := filepath.Join(pd, "redis-"+st.Name+".json")
			if err := os.Rename(f+".new", f); err != nil {
				return nil, err
			}
		}
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return nil, err
	}
	tmp := filepath.Join(pd, "point.json.new")
	if err := os.WriteFile(tmp, append(b, '\n'), 0o600); err != nil {
		return nil, err
	}
	return r, os.Rename(tmp, filepath.Join(pd, "point.json"))
}

// Restore puts the stores back as point saved them.
func Restore(ctx context.Context, dir, point string, stores []Store) (*health.Reset, error) {
	if err := Valid(point); err != nil {
		return nil, err
	}
	pd := pointDir(dir, point)
	b, err := os.ReadFile(filepath.Join(pd, "point.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, &MissingError{Point: point}
	}
	if err != nil {
		return nil, err
	}
	var rec record
	if err := json.Unmarshal(b, &rec); err != nil {
		return nil, fmt.Errorf("point %s is unreadable: %w", point, err)
	}
	saved := map[string]recStore{}
	for _, s := range rec.Stores {
		saved[s.Name] = s
	}
	start := time.Now()
	r := &health.Reset{Point: point, Action: "restored", Stores: []*health.Store{}}
	for _, s := range stores {
		res := &health.Store{Name: s.Name, Kind: s.Kind()}
		if res.Kind == "postgres" && maintenanceDB(s.URL) {
			res.Kind = "postgres (its postgres database)"
		}
		rs, ok := saved[s.Name]
		if !ok && (res.Kind == "postgres" || res.Kind == "redis") {
			res.State, res.Detail = "failed", s.Name+" wasn't in the stack when point "+point+" was saved"
			res.Fix = "run envstack data snapshot " + point + " to save it again with every store"
			r.Stores = append(r.Stores, res)
			continue
		}
		switch res.Kind {
		case "postgres":
			res.Databases = rs.Databases
			closed, err := pgRestore(ctx, s.URL, point, rs.Databases)
			res.ClosedConnections = closed
			fail(res, err, "run envstack data snapshot "+point+" to save the point again, or envstack down and up to start fresh")
		case "redis":
			n, err := redisRestore(ctx, s.URL, filepath.Join(pd, "redis-"+s.Name+".json"))
			res.Keys = &n
			fail(res, err, "check that "+s.Name+" answers and allows FLUSHDB and RESTORE")
		case "wiremock":
			fail(res, wiremockReset(ctx, s.URL), "check that the mock "+s.Name+" answers on "+s.URL+"/__admin")
		default:
			notReset(res)
		}
		if res.State == "" {
			res.State = "restored"
		}
		r.Stores = append(r.Stores, res)
	}
	r.TookMS = time.Since(start).Milliseconds()
	return r, nil
}

// MissingError is a point that was never saved.
type MissingError struct{ Point string }

func (e *MissingError) Error() string { return "point " + e.Point + " wasn't saved" }

func fail(res *health.Store, err error, fix string) {
	if err != nil {
		res.State, res.Detail, res.Fix = "failed", err.Error(), fix
	}
}

func notReset(res *health.Store) {
	res.State = "not_reset"
	res.Detail = "envstack can't copy " + res.Kind + " data; only a point saved by up or data load puts it back"
	if strings.HasPrefix(res.Kind, "postgres") {
		res.Detail = "the data is in the postgres database, which envstack can't copy while connected to it"
		res.Fix = "keep the data in a database of its own: set POSTGRES_DB and put its name in the url"
	}
}

func wiremockReset(ctx context.Context, base string) error {
	base = strings.TrimRight(base, "/")
	for _, c := range []struct{ method, path string }{
		{http.MethodPost, "/__admin/mappings/reset"},
		{http.MethodDelete, "/__admin/requests"},
	} {
		req, err := http.NewRequestWithContext(ctx, c.method, base+c.path, nil)
		if err != nil {
			return err
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return err
		}
		resp.Body.Close()
		if resp.StatusCode >= 300 {
			return fmt.Errorf("%s %s answered %d", c.method, c.path, resp.StatusCode)
		}
	}
	return nil
}
