package factory

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/store"
)

// memStore keeps records in memory, gives Postgres-like ids back, and
// refuses a record whose budget is too big, as a check constraint would.
type memStore struct {
	name, kind string
	recs       []store.Record
}

func (s *memStore) Name() string                                  { return s.name }
func (s *memStore) Kind() string                                  { return s.kind }
func (s *memStore) Clear(context.Context) error                   { s.recs = nil; return nil }
func (s *memStore) Schema(context.Context) (*store.Schema, error) { return &store.Schema{}, nil }
func (s *memStore) Insert(_ context.Context, rec store.Record) (store.Record, error) {
	if s.kind == "http" {
		body, _ := rec["body"].(map[string]any)
		s.recs = append(s.recs, rec)
		return store.Record{"status": 201, "body": map[string]any{"campaign": map[string]any{"id": "api-1", "name": body["name"]}}}, nil
	}
	if b, ok := rec["daily_budget_cents"].(json.Number); ok && b.String() == "5000000" {
		return nil, &store.RefusedError{Store: s.name, Err: errors.New(`new row violates check constraint "campaigns_daily_budget_cents_check"`), Field: "daily_budget_cents"}
	}
	out := store.Record{"created_by": "db"}
	for k, v := range rec {
		out[k] = v
	}
	s.recs = append(s.recs, out)
	return out, nil
}

const ads = `
advertiser:
  store: db.app.advertisers
  fields:
    id: { uuid: true }
    name: "Advertiser ${seq}"
    contact: "${_person}"
    _person: { fake: name }
    time_zone: America/Chicago
  traits:
    west_coast: { time_zone: America/Los_Angeles }
campaign:
  store: db.app.campaigns
  fields:
    id: { uuid: true }
    advertiser_id: { ref: advertiser }
    name: { fake: catchphrase }
    objective: { one_of: [awareness, traffic, conversions] }
    daily_budget_cents: 25000
    start_date: { today: true }
    platforms: [social, search]
    label: "${name} (${objective})"
    status: active
  traits:
    paused: { status: paused }
    big_budget: { daily_budget_cents: 5000000 }
    huge: { status: huge }
    synced:
      also:
        - store: db.app.campaign_sync
          each: "${self.platforms}"
          record: { campaign_id: "${self.id}", platform: "${item}", status: synced }
        - store: bus.campaign-events
          record: { key: "${self.id}", value: { type: campaign.synced, campaign_id: "${self.id}" } }
campaign_via_api:
  extends: campaign
  via: api
  store: console
  request: { method: POST, path: "/v1/advertisers/${advertiser_id}/campaigns", body: "${fields}" }
  capture: { id: "$.campaign.id" }
`

func setup(t *testing.T, yml string) (Library, map[string]*memStore, string) {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, Dir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, Dir, "ads.yaml"), []byte(yml), 0o644); err != nil {
		t.Fatal(err)
	}
	lib, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return lib, map[string]*memStore{}, dir
}

func maker(lib Library, stores map[string]*memStore, dir string, seed uint64) *Maker {
	open := func(_ context.Context, name string) (store.Store, error) {
		if s, ok := stores[name]; ok {
			return s, nil
		}
		kind := "postgres"
		if name == "console" {
			kind = "http"
		}
		s := &memStore{name: name, kind: kind}
		stores[name] = s
		return s, nil
	}
	return New(lib, open, dir, seed, time.Date(2026, 12, 14, 0, 0, 0, 0, time.UTC), nil)
}

func TestMakeDefaultsRefAlsoAndTraits(t *testing.T) {
	lib, stores, dir := setup(t, ads)
	m := maker(lib, stores, dir, 7)
	rec, err := m.Make(context.Background(), "campaign", []string{"paused", "synced"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	adv := stores["db.app.advertisers"].recs
	if len(adv) != 1 || rec["advertiser_id"] != adv[0]["id"] {
		t.Fatalf("ref should make one advertiser and use its id: %v / %v", rec["advertiser_id"], adv)
	}
	if _, ok := adv[0]["_person"]; ok || adv[0]["contact"] == "" {
		t.Fatalf("a _ field helps and isn't written: %v", adv[0])
	}
	if adv[0]["name"] != "Advertiser 1" || rec["status"] != "paused" || rec["start_date"] != "2026-12-14" || rec["created_by"] != "db" {
		t.Fatalf("defaults, seq, trait or store value wrong: %v %v", adv[0], rec)
	}
	if want := fmt.Sprintf("%s (%s)", rec["name"], rec["objective"]); rec["label"] != want {
		t.Fatalf("label = %v, want %v", rec["label"], want)
	}
	sync := stores["db.app.campaign_sync"].recs
	if len(sync) != 2 || sync[0]["platform"] != "social" || sync[1]["campaign_id"] != rec["id"] {
		t.Fatalf("each should write one sync row per platform: %v", sync)
	}
	ev := stores["bus.campaign-events"].recs
	if len(ev) != 1 || ev[0]["value"].(map[string]any)["campaign_id"] != rec["id"] {
		t.Fatalf("event: %v", ev)
	}
	if len(m.Written) != 5 {
		t.Fatalf("written %d records, want 5", len(m.Written))
	}
}

func TestSameSeedSameRecords(t *testing.T) {
	lib, _, dir := setup(t, ads)
	run := func(seed uint64) string {
		stores := map[string]*memStore{}
		m := maker(lib, stores, dir, seed)
		for i := 0; i < 3; i++ {
			if _, err := m.Make(context.Background(), "campaign", nil, nil); err != nil {
				t.Fatal(err)
			}
		}
		b, _ := json.Marshal(m.Written)
		return string(b)
	}
	if a, b := run(42), run(42); a != b {
		t.Fatalf("same seed, different records:\n%s\n%s", a, b)
	}
	if run(42) == run(43) {
		t.Fatal("different seeds made the same records")
	}
}

func TestSetWinsAndSkipsRef(t *testing.T) {
	lib, stores, dir := setup(t, ads)
	m := maker(lib, stores, dir, 1)
	acme, err := m.Make(context.Background(), "advertiser", []string{"west_coast"}, map[string]any{"name": "Acme"})
	if err != nil {
		t.Fatal(err)
	}
	m.State.Named["acme"] = acme
	rec, err := m.Make(context.Background(), "campaign", nil, map[string]any{"advertiser_id": "${acme.id}"})
	if err != nil {
		t.Fatal(err)
	}
	if acme["time_zone"] != "America/Los_Angeles" || acme["name"] != "Acme" {
		t.Fatalf("trait or set didn't apply: %v", acme)
	}
	if rec["advertiser_id"] != acme["id"] || len(stores["db.app.advertisers"].recs) != 1 {
		t.Fatalf("a set field should skip the ref: %v", stores["db.app.advertisers"].recs)
	}
}

func TestConstraintErrorNamesFactoryTraitField(t *testing.T) {
	lib, stores, dir := setup(t, ads)
	_, err := maker(lib, stores, dir, 1).Make(context.Background(), "campaign", []string{"big_budget"}, nil)
	var re *store.RefusedError
	if err == nil || !errors.As(err, &re) {
		t.Fatalf("want a refusal, got %v", err)
	}
	for _, want := range []string{"factory campaign", "trait big_budget", "field daily_budget_cents", "check constraint"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q lacks %q", err, want)
		}
	}
}

func TestViaAPICaptures(t *testing.T) {
	lib, stores, dir := setup(t, ads)
	rec, err := maker(lib, stores, dir, 1).Make(context.Background(), "campaign_via_api", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	req := stores["console"].recs[0]
	if rec["id"] != "api-1" || req["path"] != "/v1/advertisers/"+rec["advertiser_id"].(string)+"/campaigns" {
		t.Fatalf("capture or path wrong: %v %v", rec, req)
	}
	if body := req["body"].(map[string]any); body["status"] != "active" {
		t.Fatalf("${fields} should send every field: %v", body)
	}
}

func TestFn(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "token.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\necho \"tok-$ENVSTACK_SEED-$ENVSTACK_SEQ\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	lib, stores, _ := setup(t, "user:\n  store: db.app.users\n  fields:\n    token: { fn: "+script+" }\n")
	rec, err := maker(lib, stores, dir, 9).Make(context.Background(), "user", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rec["token"] != "tok-9-1" {
		t.Fatalf("token = %v", rec["token"])
	}
}

func TestLoadProblems(t *testing.T) {
	cases := map[string]string{
		"x:\n  store: a.b\n  fields: { n: { fake: wizard } }\n": "isn't a kind envstack makes",
		"x:\n  store: a.b\n  fields: { n: { ref: nobody } }\n":  "ref names no factory nobody",
		"x:\n  stor: a.b\n":                                                      "$.x",
		"x:\n  extends: y\ny:\n  extends: x\n":                                   "cycle",
		"x:\n  store: a.b\n  fields: { n: { uuid: true, now: true } }\n":         "one generator",
		"x:\n  store: a.b\n  via: api\n":                                         "needs a request",
		"x:\n  store: a.b\n  traits: { t: { also: [ { store: c } ] } }\n":        "record",
		"x:\n  store: a.b\n  fields: { n: { int: [0, 9223372036854775807] } }\n": "too wide",
	}
	for yml, want := range cases {
		dir := t.TempDir()
		os.MkdirAll(filepath.Join(dir, Dir), 0o755)
		os.WriteFile(filepath.Join(dir, Dir, "f.yaml"), []byte(yml), 0o644)
		_, err := Load(dir)
		var fe *Error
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

func TestInterpolateKeepsTypes(t *testing.T) {
	lib, stores, dir := setup(t, "x:\n  store: a.b\n  fields:\n    n: 3\n    same: \"${n}\"\n    text: \"n=${n} $${literal}\"\n")
	rec, err := maker(lib, stores, dir, 1).Make(context.Background(), "x", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := rec["same"].(json.Number); !ok || rec["text"] != "n=3 ${literal}" {
		t.Fatalf("got %#v", rec)
	}
}

func TestStateCarriesSeqAndChangesIDs(t *testing.T) {
	lib, stores, dir := setup(t, ads)
	m1 := maker(lib, stores, dir, 5)
	a, _ := m1.Make(context.Background(), "advertiser", nil, nil)
	m2 := New(lib, m1.Open, dir, 5, m1.Now, m1.State)
	b, err := m2.Make(context.Background(), "advertiser", nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	if b["name"] != "Advertiser 2" || a["id"] == b["id"] {
		t.Fatalf("second load should go on counting and draw new ids: %v %v", a, b)
	}
}

func TestExtendsChainInAnyNameOrder(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, Dir), 0o755)
	yml := "a_leaf:\n  extends: m_mid\n  fields: { c: 3 }\nm_mid:\n  extends: z_base\n  fields: { b: 2 }\nz_base:\n  store: s.t\n  fields: { a: 1 }\n"
	os.WriteFile(filepath.Join(dir, Dir, "f.yaml"), []byte(yml), 0o644)
	lib, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	f := lib["a_leaf"]
	if f.Store != "s.t" || len(f.Fields) != 3 {
		t.Fatalf("leaf store %q fields %v, want s.t and a, b, c", f.Store, f.Fields)
	}
}
