package dataset

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/store"
)

type memStore struct {
	name string
	recs *[]store.Record
}

func (s memStore) Name() string                                  { return s.name }
func (s memStore) Kind() string                                  { return "postgres" }
func (s memStore) Clear(context.Context) error                   { return nil }
func (s memStore) Schema(context.Context) (*store.Schema, error) { return &store.Schema{}, nil }
func (s memStore) Insert(_ context.Context, rec store.Record) (store.Record, error) {
	*s.recs = append(*s.recs, rec)
	return rec, nil
}

const factories = `
advertiser:
  store: db.app.advertisers
  fields:
    id: { uuid: true }
    name: "Advertiser ${seq}"
  traits:
    west_coast: { time_zone: America/Los_Angeles }
campaign:
  store: db.app.campaigns
  fields:
    id: { uuid: true }
    advertiser_id: { ref: advertiser }
    status: active
    platforms: [social]
  traits:
    paused: { status: paused }
    synced: { synced: true }
`

const datasets = `
base:
  make:
    acme: advertiser
    globex: { advertiser: [west_coast] }
two_advertisers:
  include: [base]
  make:
    acme_spring: { campaign: [synced], advertiser_id: "${acme.id}" }
    acme_paused: "campaign:paused"
    many: { campaign: [], count: 3, advertiser_id: "${globex.id}", platforms: [search] }
  outputs:
    advertiser_id: "${acme.id}"
    spring_id: "${acme_spring.id}"
`

func setup(t *testing.T, ds string) (string, factory.Library) {
	t.Helper()
	dir := t.TempDir()
	for d, body := range map[string]string{factory.Dir: factories, Dir: ds} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, d, "a.yaml"), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := factory.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return dir, lib
}

func run(t *testing.T, dir string, lib factory.Library, dl Library, seed uint64) (*Result, []store.Record) {
	t.Helper()
	var recs []store.Record
	open := func(_ context.Context, n string) (store.Store, error) { return memStore{name: n, recs: &recs}, nil }
	plan, err := dl.Plan("two_advertisers")
	if err != nil {
		t.Fatal(err)
	}
	m := factory.New(lib, open, dir, seed, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), &factory.State{})
	res, err := Run(context.Background(), m, plan)
	if err != nil {
		t.Fatal(err)
	}
	return res, recs
}

func TestLoadReadsEntriesInOrder(t *testing.T) {
	dir, lib := setup(t, datasets)
	dl, err := Load(dir, lib)
	if err != nil {
		t.Fatal(err)
	}
	d := dl["two_advertisers"]
	var names []string
	for _, e := range d.Make {
		names = append(names, e.Name)
	}
	if !reflect.DeepEqual(names, []string{"acme_spring", "acme_paused", "many"}) {
		t.Fatalf("order %v", names)
	}
	if e := d.Make[1]; e.Factory != "campaign" || !reflect.DeepEqual(e.Traits, []string{"paused"}) {
		t.Fatalf("string entry %+v", e)
	}
	if e := d.Make[2]; e.Count != 3 || e.Set["advertiser_id"] != "${globex.id}" || len(e.Traits) != 0 {
		t.Fatalf("map entry %+v", e)
	}
	plan, _ := dl.Plan("two_advertisers")
	if len(plan) != 2 || plan[0].Name != "base" {
		t.Fatalf("plan %v", plan)
	}
}

func TestRunMakesRecordsAndOutputs(t *testing.T) {
	dir, lib := setup(t, datasets)
	dl, _ := Load(dir, lib)
	res, recs := run(t, dir, lib, dl, 7)
	// acme, globex, spring, paused (+ its own advertiser), many x3.
	if len(recs) != 8 {
		t.Fatalf("wrote %d records: %v", len(recs), recs)
	}
	if res.Records["acme_spring"]["advertiser_id"] != res.Records["acme"]["id"] {
		t.Fatal("acme_spring isn't acme's")
	}
	if res.Records["many_3"]["advertiser_id"] != res.Records["globex"]["id"] {
		t.Fatal("many_3 isn't globex's")
	}
	if res.Outputs["advertiser_id"] != res.Records["acme"]["id"] || res.Outputs["spring_id"] == "" {
		t.Fatalf("outputs %v", res.Outputs)
	}
	again, _ := run(t, dir, lib, dl, 7)
	if !reflect.DeepEqual(res.Outputs, again.Outputs) {
		t.Fatal("same seed, different records")
	}
}

func TestLoadProblems(t *testing.T) {
	cases := map[string]string{
		"x:\n  make: { a: nobody }\n":                                                  "there is no factory nobody",
		"x:\n  make: { a: \"advertiser:sleepy\" }\n":                                   "has no trait sleepy",
		"x:\n  make: { a: { name: Acme } }\n":                                          "names no factory",
		"x:\n  make: { a: { advertiser: [], campaign: [] } }\n":                        "names two factories",
		"x:\n  include: [y]\n":                                                         "there is no dataset y",
		"x:\n  include: [y]\ny:\n  include: [x]\n":                                     "cycle",
		"x:\n  make: { a: advertiser }\ny:\n  include: [x]\n  make: { a: campaign }\n": "record a is made by both x and y",
		"x:\n  make: { a: { advertiser: [], count: 0 } }\n":                            "$.x.make.a",
		"x:\n  mak: {}\n":                                                              "$.x",
	}
	for yml, want := range cases {
		dir, lib := setup(t, yml)
		_, err := Load(dir, lib)
		var fe *factory.Error
		if !errors.As(err, &fe) {
			t.Errorf("%q: want problems, got %v", yml, err)
			continue
		}
		all := ""
		for _, p := range fe.Problems {
			all += p.String() + "\n"
		}
		if !strings.Contains(all, want) {
			t.Errorf("%q: problems %s lack %q", yml, all, want)
		}
	}
}

func TestCountOneIsNumbered(t *testing.T) {
	dir, lib := setup(t, "one:\n  make:\n    solo: { advertiser: [], count: 1 }\n    bare: advertiser\n")
	ds, err := Load(dir, lib)
	if err != nil {
		t.Fatal(err)
	}
	if got := ds["one"].Make[0].names(); !reflect.DeepEqual(got, []string{"solo_1"}) {
		t.Errorf("count 1: %v", got)
	}
	if got := ds["one"].Make[1].names(); !reflect.DeepEqual(got, []string{"bare"}) {
		t.Errorf("no count: %v", got)
	}
	dir2, lib2 := setup(t, "bad:\n  make:\n    x: { advertiser: [], count: 2.5 }\n")
	if _, err := Load(dir2, lib2); err == nil {
		t.Errorf("count 2.5: %v", err)
	}
}
