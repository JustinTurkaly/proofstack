package infer

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/JustinTurkaly/proofstack/envstack/factory"
	"github.com/JustinTurkaly/proofstack/envstack/store"
)

func TestChecks(t *testing.T) {
	if got := literals(`CHECK ((status = ANY (ARRAY['active'::text, 'it''s'::text])))`); !reflect.DeepEqual(got, []string{"active", "it's"}) {
		t.Fatalf("literals: %v", got)
	}
	if got := literals(`CHECK ((currency = 'USD'::text))`); !reflect.DeepEqual(got, []string{"USD"}) {
		t.Fatalf("one literal: %v", got)
	}
	if got := literals(`CHECK ((status <> 'x'::text))`); got != nil {
		t.Fatalf("not-equal is no list: %v", got)
	}
	for check, want := range map[string][2]int64{
		"CHECK ((width > 0))": {1, 1000},
		"CHECK (((duration_seconds >= 1) AND (duration_seconds <= 600)))": {1, 600},
		"CHECK ((score < 10))":   {1, 9},
		"CHECK ((x >= 2.5))":     {3, 1002},
		"CHECK ((x > (-5)))":     {-4, 995},
		"CHECK ((x <= (-3)))":    {-3, -3},
		"CHECK ((pct <= 100.0))": {1, 100},
	} {
		lo, hi, ok := bounds(check)
		if !ok || lo != want[0] || hi != want[1] {
			t.Errorf("%s: got %d..%d %v, want %v", check, lo, hi, ok, want)
		}
	}
	if _, _, ok := bounds("CHECK ((char_length(name) > 0))"); ok {
		t.Fatal("a length check isn't a range")
	}
}

func TestNames(t *testing.T) {
	for in, want := range map[string]string{"campaigns": "campaign", "sign_in_failures": "sign_in_failure", "companies": "company",
		"addresses": "address", "status": "status", "media": "media", "boxes": "box"} {
		if got := singular(in); got != want {
			t.Errorf("singular(%s) = %s, want %s", in, got, want)
		}
	}
	for in, want := range map[string]string{"createCampaign": "create_campaign", "order-events": "order_events", "db.console": "db_console", "2fa": "t_2fa"} {
		if got := snake(in); got != want {
			t.Errorf("snake(%s) = %s, want %s", in, got, want)
		}
	}
}

func col(name, typ string, opts ...func(*store.Field)) *store.Field {
	f := &store.Field{Name: name, Type: typ}
	for _, o := range opts {
		o(f)
	}
	return f
}

var (
	nullable  = func(f *store.Field) { f.Nullable = true }
	defaulted = func(f *store.Field) { f.Default = "now()" }
	check     = func(c string) func(*store.Field) { return func(f *store.Field) { f.Check = c } }
)

// adSchemas are tables like Ad Tracer's: a key with a default, a check
// over two columns, a short varchar, an enum type and a ref to a column
// that isn't the key.
func adSchemas() []*store.Schema {
	return []*store.Schema{
		{Store: "db.console.advertisers", Kind: "postgres", Key: []string{"id"}, Fields: []*store.Field{
			col("id", "uuid", func(f *store.Field) { f.Default = "gen_random_uuid()" }),
			col("name", "text"), col("code", "character varying(3)"),
			col("currency", "text", check("CHECK ((currency = 'USD'::text))")),
			col("created_at", "timestamp with time zone", defaulted)}},
		{Store: "db.console.media", Kind: "postgres", Key: []string{"id"}, Fields: []*store.Field{
			col("id", "uuid"), col("seq", "bigint", func(f *store.Field) { f.Default = "generated" }),
			col("advertiser_id", "uuid"),
			col("kind", "text", check("CHECK ((kind = ANY (ARRAY['image'::text, 'video'::text])))")),
			col("width", "integer", check("CHECK ((width > 0))")),
			col("duration_seconds", "integer", nullable),
			col("tier", "tier", func(f *store.Field) { f.Enum = []string{"gold", "silver"} }),
			col("tags", "text[]"), col("meta", "jsonb"), col("on", "date"), col("ok", "boolean"), col("body", "bytea")},
			References: []*store.Ref{{Fields: []string{"advertiser_id"}, Store: "db.console.advertisers", To: []string{"id"}}},
			Checks:     []*store.TableCheck{{Fields: []string{"kind", "duration_seconds"}, Check: "CHECK (((kind = 'video'::text) = (duration_seconds IS NOT NULL)))"}}},
		{Store: "db.console.users", Kind: "postgres", Key: []string{"email"}, Fields: []*store.Field{col("email", "text")}},
		{Store: "db.console.tokens", Kind: "postgres", Key: []string{"id"}, Fields: []*store.Field{
			col("id", "uuid"), col("owner", "text")},
			References: []*store.Ref{{Fields: []string{"owner"}, Store: "db.console.users", To: []string{"email"}}}},
		{Store: "db.console.schema_migrations", Kind: "postgres", Fields: []*store.Field{col("name", "text")}},
		{Store: "db.integration.service_info", Kind: "postgres", Key: []string{"key"}, Fields: []*store.Field{col("key", "text"), col("value", "text")}},
		{Store: "db.console.service_info", Kind: "postgres", Key: []string{"key"}, Fields: []*store.Field{col("key", "text"), col("value", "text")}},
	}
}

func field(f *Factory, name string) *Field {
	for _, fl := range f.Fields {
		if fl.Name == name {
			return fl
		}
	}
	return nil
}

func TestPostgres(t *testing.T) {
	ex := &Existing{ByStore: map[string]string{}, Files: map[string]string{}, Keys: map[string]string{}, Names: map[string]bool{}}
	drafts, skips := Postgres(adSchemas(), ex, map[string]bool{})
	if len(drafts) != 2 || drafts[0].File != "envstack/factories/db_console.yaml" || drafts[1].From != "db.integration" {
		t.Fatalf("drafts: %+v", drafts)
	}
	if len(skips) != 1 || skips[0].Store != "db.console.schema_migrations" {
		t.Fatalf("skips: %+v", skips)
	}
	by := map[string]*Factory{}
	for _, d := range drafts {
		for _, f := range d.Factories {
			by[f.Name] = f
		}
	}
	if by["service_info"] == nil || by["integration_service_info"] == nil {
		t.Fatalf("a clashing name gets its database: %v", reflect.ValueOf(by).MapKeys())
	}
	adv, media, token := by["advertiser"], by["media"], by["token"]
	if field(adv, "id") != nil || field(adv, "created_at") != nil {
		t.Fatal("columns with defaults are left to the database")
	}
	if g := field(adv, "code"); g.Value != "CODE"[:3] || g.Guess == "" {
		t.Fatalf("a short varchar gets a fixed value and a guess: %+v", g)
	}
	if v := field(adv, "currency").Value; v != "USD" {
		t.Fatalf("one allowed value: %v", v)
	}
	if v := field(media, "kind").Value; v != "image" {
		t.Fatalf("a check over two columns picks the first value: %v", v)
	}
	if field(media, "seq") != nil || field(media, "duration_seconds") != nil {
		t.Fatal("generated and nullable columns stay out")
	}
	if v := field(media, "width").Value; !reflect.DeepEqual(v, gen("int", []any{int64(1), int64(1000)})) {
		t.Fatalf("width: %v", v)
	}
	if v := field(media, "advertiser_id").Value; !reflect.DeepEqual(v, gen("ref", "advertiser")) {
		t.Fatalf("ref: %v", v)
	}
	if v := field(media, "tier").Value; !reflect.DeepEqual(v, gen("one_of", []any{"gold", "silver"})) {
		t.Fatalf("enum: %v", v)
	}
	if by["user"].Key != "email" {
		t.Fatal("a key that isn't id is named")
	}
	if v := field(token, "owner").Value; !reflect.DeepEqual(v, gen("ref", "user")) {
		t.Fatalf("a ref to the parent's key needs no field: %v", v)
	}

	// Rendered, every draft loads as factories.
	dir := t.TempDir()
	for _, d := range drafts {
		path := filepath.Join(dir, d.File)
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, Render(d), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	lib, err := factory.Load(dir)
	if err != nil {
		t.Fatalf("%v\n%s", err, Render(drafts[0]))
	}
	if lib["media"].Fields["kind"] != "image" || lib["user"].Key != "email" {
		t.Fatalf("read back: %+v", lib["media"].Fields)
	}

	// An existing factory for a table is used, not drafted again.
	ex = &Existing{ByStore: map[string]string{"db.console.advertisers": "brand"}, Files: map[string]string{"brand": "envstack/factories/x.yaml"},
		Keys: map[string]string{}, Names: map[string]bool{"brand": true}}
	drafts, skips = Postgres(adSchemas(), ex, map[string]bool{"brand": true})
	for _, f := range drafts[0].Factories {
		if f.Name == "media" && !reflect.DeepEqual(field(f, "advertiser_id").Value, gen("ref", "brand")) {
			t.Fatalf("ref to the existing factory: %v", field(f, "advertiser_id").Value)
		}
		if f.Name == "advertiser" {
			t.Fatal("covered table drafted again")
		}
	}
	if !strings.Contains(skips[0].Why, "factory brand") {
		t.Fatalf("skips: %+v", skips)
	}
}

func TestOpenAPI(t *testing.T) {
	doc := map[string]any{
		"paths": map[string]any{
			"/v1/advertisers/{id}/campaigns": map[string]any{"post": map[string]any{
				"operationId": "createCampaign",
				"requestBody": map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"$ref": "#/components/schemas/New"}}}},
				"responses": map[string]any{"201": map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{
					"properties": map[string]any{"campaign": map[string]any{"$ref": "#/components/schemas/Campaign"}}}}}}},
			}},
			"/v1/ping": map[string]any{"post": map[string]any{}},
		},
		"components": map[string]any{"schemas": map[string]any{
			"New": map[string]any{"type": "object", "required": []any{"name", "budget", "objective", "platforms", "start"},
				"properties": map[string]any{
					"name":      map[string]any{"type": "string", "minLength": 3},
					"budget":    map[string]any{"type": "integer", "minimum": 100, "maximum": 5000},
					"objective": map[string]any{"type": "string", "enum": []any{"traffic", "awareness"}},
					"platforms": map[string]any{"type": "array", "minItems": 1, "items": map[string]any{"type": "string", "enum": []any{"social"}}},
					"start":     map[string]any{"type": "string", "format": "date"},
					"note":      map[string]any{"type": "string"},
				}},
			"Campaign": map[string]any{"properties": map[string]any{"id": map[string]any{"type": "string"}}},
		}},
	}
	ex := &Existing{ByStore: map[string]string{}, Files: map[string]string{}, Keys: map[string]string{}, Names: map[string]bool{}}
	d, skips := OpenAPI("console", "openapi.yaml", doc, map[string]string{"advertisers": "advertiser"}, ex, map[string]bool{})
	if len(d.Factories) != 1 || len(skips) != 1 {
		t.Fatalf("factories %d, skips %+v", len(d.Factories), skips)
	}
	f := d.Factories[0]
	if f.Name != "create_campaign" || f.Path != "/v1/advertisers/${advertiser_id}/campaigns" {
		t.Fatalf("name %s path %s", f.Name, f.Path)
	}
	if !reflect.DeepEqual(field(f, "advertiser_id").Value, gen("ref", "advertiser")) || field(f, "note") != nil {
		t.Fatalf("fields: %+v", f.Fields)
	}
	if !reflect.DeepEqual(field(f, "budget").Value, gen("int", []any{int64(100), int64(5000)})) {
		t.Fatalf("budget: %v", field(f, "budget").Value)
	}
	if !reflect.DeepEqual(field(f, "platforms").Value, []any{"social"}) {
		t.Fatalf("platforms: %v", field(f, "platforms").Value)
	}
	if !reflect.DeepEqual(f.Capture, [][2]string{{"id", "$.campaign.id"}}) {
		t.Fatalf("capture: %v", f.Capture)
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "envstack/factories"), 0o755)
	os.WriteFile(filepath.Join(dir, "envstack/factories/db.yaml"), []byte("advertiser:\n  store: db.app.advertisers\n  fields: {name: x}\n"), 0o644)
	os.WriteFile(filepath.Join(dir, d.File), Render(d), 0o644)
	if _, err := factory.Load(dir); err != nil {
		t.Fatalf("%v\n%s", err, Render(d))
	}
}

func TestLint(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "envstack/factories"), 0o755)
	os.WriteFile(filepath.Join(dir, "envstack/factories/a.yaml"), []byte(`
advertiser:
  store: db.console.advertisers
  fields: { name: "n ${seq}", code: ABC, currency: EUR }
media:
  store: db.console.media
  fields:
    id: { uuid: true }
    advertiser_id: { ref: advertiser, field: uid }
    kind: { one_of: [image, gif] }
    width: 3
    tags: []
    meta: {}
    "on": { today: true }
    ok: false
    body: b
    tier: gold
    _helper: 1
  also:
    - store: db.console.gone
      record: { x: 1 }
old:
  store: db.console.old
  fields: { x: 1 }
`), 0o644)
	lib, err := factory.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	schemas := map[string]*store.Schema{}
	for _, sc := range adSchemas() {
		schemas[sc.Store] = sc
	}
	// The test migration: advertisers.name became display_name.
	adv := schemas["db.console.advertisers"]
	adv.Fields[1].Name = "display_name"
	res, err := Lint(lib, func(n string) (*store.Schema, error) {
		if sc := schemas[n]; sc != nil {
			return sc, nil
		}
		return nil, &store.NotFoundError{Name: n, Why: "no such table"}
	})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range res.Problems {
		got = append(got, p.Path+" "+p.Message+" | "+p.Fix)
	}
	all := strings.Join(got, "\n")
	for _, want := range []string{
		"$.advertiser.fields.name field name isn't a column of db.console.advertisers any more | it may be the column now called display_name",
		"$.advertiser.fields.currency \"EUR\" isn't allowed",
		"$.advertiser.fields column display_name of db.console.advertisers needs a value",
		"$.media.fields.advertiser_id.ref the ref takes uid from advertiser, but db.console.advertisers has no column uid",
		"$.media.fields.kind \"gif\" isn't allowed",
		"$.media.also[0].store store db.console.gone doesn't exist any more",
		"$.old.store store db.console.old doesn't exist any more",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("missing %q in\n%s", want, all)
		}
	}
	if len(got) != 7 {
		t.Errorf("%d problems:\n%s", len(got), all)
	}
}

func TestDraftEdges(t *testing.T) {
	// OpenAPI 3.0 boolean exclusive bounds.
	v, _ := propValue(nil, "count", map[string]any{"type": "integer", "minimum": 0, "exclusiveMinimum": true, "maximum": 10, "exclusiveMaximum": true})
	if !reflect.DeepEqual(v, gen("int", []any{int64(1), int64(9)})) {
		t.Fatalf("exclusive bounds: %v", v)
	}
	// Bounds no whole number fits.
	if v, g := propValue(nil, "rate", map[string]any{"type": "number", "minimum": 0.1, "maximum": 0.9}); g == "" || v != 0.1 {
		t.Fatalf("fractional bounds: %v %q", v, g)
	}
	// A short minLength the name heuristic would miss.
	if v, _ := propValue(nil, "pin", map[string]any{"type": "string", "minLength": 6}); v != "xxxxxx" {
		t.Fatalf("minLength: %v", v)
	}
	// Literal maps whose keys read as generators.
	if w := genWord(map[string]any{"id": gen("uuid", true), "ref": "x"}); w != "ref" {
		t.Fatalf("genWord: %q", w)
	}
	if w := genWord(map[string]any{"id": gen("uuid", true), "n": gen("int", []any{1, 2})}); w != "" {
		t.Fatalf("genWord on generators: %q", w)
	}
	if OpKey("console", "post", "/v1/a/${advertiser_id}/c") != OpKey("console", "POST", "/v1/a/{id}/c") {
		t.Fatal("OpKey should match whatever the path parameters are called")
	}
	// A body property that a path parameter already sets, and an operation
	// an existing factory already calls.
	doc := map[string]any{"paths": map[string]any{
		"/v1/advertisers/{id}/campaigns": map[string]any{"post": map[string]any{"operationId": "createCampaign",
			"requestBody": map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{
				"required":   []any{"advertiser_id", "name"},
				"properties": map[string]any{"advertiser_id": map[string]any{"type": "string"}, "name": map[string]any{"type": "string"}}}}}}}},
		"/v1/users": map[string]any{"post": map[string]any{"operationId": "createUser",
			"requestBody": map[string]any{"content": map[string]any{"application/json": map[string]any{"schema": map[string]any{
				"required": []any{"email"}, "properties": map[string]any{"email": map[string]any{"type": "string"}}}}}}}},
	}}
	ex := &Existing{ByStore: map[string]string{}, Files: map[string]string{}, Keys: map[string]string{}, Names: map[string]bool{"create_user": true},
		Ops: map[string]string{OpKey("console", "POST", "/v1/users"): "create_user"}}
	d, skips := OpenAPI("console", "openapi.yaml", doc, map[string]string{}, ex, map[string]bool{"create_user": true})
	if len(d.Factories) != 1 || len(skips) != 1 || !strings.Contains(skips[0].Why, "create_user") {
		t.Fatalf("factories %d, skips %+v", len(d.Factories), skips)
	}
	seen := map[string]bool{}
	for _, f := range d.Factories[0].Fields {
		if seen[f.Name] {
			t.Fatalf("field %s twice", f.Name)
		}
		seen[f.Name] = true
	}
	dir := t.TempDir()
	os.MkdirAll(filepath.Join(dir, "envstack/factories"), 0o755)
	os.WriteFile(filepath.Join(dir, d.File), Render(d), 0o644)
	os.WriteFile(filepath.Join(dir, "envstack/factories/users.yaml"), []byte("create_user:\n  via: api\n  store: console\n  request: {method: POST, path: /v1/users, body: {email: x}}\n"), 0o644)
	if _, err := factory.Load(dir); err != nil {
		t.Fatalf("render doesn't load: %v\n%s", err, Render(d))
	}
}
