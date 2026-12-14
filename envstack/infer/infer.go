// Package infer drafts factories from what a stack already describes:
// Postgres tables, Pulsar topics with a registered schema, and a
// service's OpenAPI file. A draft is a starting point a person or agent
// edits; every value infer had to guess is listed, and written as a
// comment beside the field.
package infer

import (
	"fmt"
	"math"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/JustinTurkaly/proofstack/envstack/store"
)

// Draft is one factories file infer would write.
type Draft struct {
	File      string     `json:"file"` // relative to the stack's folder
	From      string     `json:"from"` // the database, topic dependency or OpenAPI file
	Factories []*Factory `json:"-"`
}

// Factory is one drafted factory, fields in the order they're written.
type Factory struct {
	Name        string
	Description string
	Store       string
	Key         string
	Via         string
	Fields      []*Field
	Method      string // via: api
	Path        string
	Body        []string // field names sent in the body
	Capture     [][2]string
}

// Field is one drafted field and, when infer guessed it, why.
type Field struct {
	Name  string
	Value any
	Guess string
}

// Skip is a store infer drafted nothing for, and why.
type Skip struct {
	Store string `json:"store"`
	Why   string `json:"why"`
}

// Guess is a value infer wasn't sure of.
type Guess struct {
	File    string `json:"file"`
	Factory string `json:"factory"`
	Field   string `json:"field"`
	Guess   string `json:"guess"`
}

// Existing is what the repo's factories already cover.
type Existing struct {
	ByStore map[string]string // store → the factory that writes it
	Files   map[string]string // factory → its file
	Keys    map[string]string // factory → its key: field, if set
	Names   map[string]bool   // every factory name in use
	Ops     map[string]string // OpKey → the API factory that calls it
}

// OpKey names an API operation by service, method and path, with every
// path parameter ({id} or ${advertiser_id}) the same.
func OpKey(service, method, path string) string {
	return service + " " + strings.ToUpper(method) + " " + paramRe.ReplaceAllString(path, "{}")
}

var paramRe = regexp.MustCompile(`\$?\{[^}/]*\}`)

// Guesses lists every guess in the drafts.
func Guesses(drafts []*Draft) []Guess {
	out := []Guess{}
	for _, d := range drafts {
		for _, f := range d.Factories {
			for _, fl := range f.Fields {
				if fl.Guess != "" {
					out = append(out, Guess{File: d.File, Factory: f.Name, Field: fl.Name, Guess: fl.Guess})
				}
			}
		}
	}
	return out
}

// bookkeeping are tables migration tools keep for themselves.
var bookkeeping = map[string]bool{
	"schema_migrations": true, "goose_db_version": true, "flyway_schema_history": true, "gorp_migrations": true,
	"ar_internal_metadata": true, "knex_migrations": true, "knex_migrations_lock": true, "__diesel_schema_migrations": true,
	"atlas_schema_revisions": true, "django_migrations": true, "alembic_version": true,
}

// namer hands out factory names no factory has yet.
type namer struct{ taken map[string]bool }

func (n *namer) name(base, prefix string) string {
	for _, c := range []string{base, snake(prefix) + "_" + base} {
		if !n.taken[c] {
			n.taken[c] = true
			return c
		}
	}
	for i := 2; ; i++ {
		c := fmt.Sprintf("%s_%d", base, i)
		if !n.taken[c] {
			n.taken[c] = true
			return c
		}
	}
}

// FileFor names the factories file for a source like db.console.
func FileFor(source string) string {
	return "envstack/factories/" + snake(source) + ".yaml"
}

// splitStore cuts db.console.campaigns into db.console and campaigns.
func splitStore(name string) (source, table string) {
	parts := strings.SplitN(name, ".", 3)
	if len(parts) < 3 {
		return name, ""
	}
	return parts[0] + "." + parts[1], parts[2]
}

// Postgres drafts one file per database from its tables' schemas.
func Postgres(schemas []*store.Schema, ex *Existing, names map[string]bool) ([]*Draft, []Skip) {
	n := &namer{taken: names}
	var skips []Skip
	type table struct {
		sc      *store.Schema
		factory string
		key     string
	}
	var tables []*table
	byStore := map[string]*table{}
	schemas = append([]*store.Schema{}, schemas...)
	sort.SliceStable(schemas, func(i, j int) bool { return schemas[i].Store < schemas[j].Store })
	for _, sc := range schemas {
		_, t := splitStore(sc.Store)
		bare := t[strings.LastIndex(t, ".")+1:]
		switch {
		case bookkeeping[bare]:
			skips = append(skips, Skip{Store: sc.Store, Why: "a migration tool's own table"})
			continue
		case ex.ByStore[sc.Store] != "":
			f := ex.ByStore[sc.Store]
			skips = append(skips, Skip{Store: sc.Store, Why: "factory " + f + " in " + ex.Files[f] + " already writes it"})
			continue
		}
		db, _ := splitStore(sc.Store)
		tb := &table{sc: sc}
		tb.factory = n.name(singular(snake(t)), strings.TrimPrefix(db, strings.SplitN(db, ".", 2)[0]+"."))
		if len(sc.Key) == 1 && sc.Key[0] != "id" {
			tb.key = sc.Key[0]
		}
		tables = append(tables, tb)
		byStore[sc.Store] = tb
	}
	refTo := func(st string) (factory, key string, ok bool) {
		if tb := byStore[st]; tb != nil {
			return tb.factory, tb.key, true
		}
		if f := ex.ByStore[st]; f != "" {
			return f, ex.Keys[f], true
		}
		return "", "", false
	}
	drafts := map[string]*Draft{}
	var order []string
	for _, tb := range tables {
		sc := tb.sc
		db, t := splitStore(sc.Store)
		d := drafts[db]
		if d == nil {
			d = &Draft{File: FileFor(db), From: db}
			drafts[db] = d
			order = append(order, db)
		}
		f := &Factory{Name: tb.factory, Store: sc.Store, Key: tb.key,
			Description: "A row of " + t + ", drafted from its schema."}
		refs := map[string]*store.Ref{}
		for _, r := range sc.References {
			for _, c := range r.Fields {
				refs[c] = r
			}
		}
		inMulti := map[string]string{}
		for _, tc := range sc.Checks {
			for _, c := range tc.Fields {
				inMulti[c] = tc.Check
			}
		}
		for _, col := range sc.Fields {
			if col.Default != "" || col.Nullable {
				continue
			}
			fl := &Field{Name: col.Name}
			if r := refs[col.Name]; r != nil {
				fl.Value, fl.Guess = refValue(sc.Store, col.Name, r, refTo)
			}
			if fl.Value == nil {
				fl.Value, fl.Guess = columnValue(t, col)
			}
			if chk, ok := inMulti[col.Name]; ok {
				if l, isList := oneOf(fl.Value); isList && len(l) > 0 {
					fl.Value = l[0]
					fl.Guess = join(fl.Guess, "the first allowed value, so "+chk+" holds while the empty fields stay empty")
				} else if refs[col.Name] == nil {
					fl.Guess = join(fl.Guess, "check that "+chk+" holds with this value")
				}
			}
			f.Fields = append(f.Fields, fl)
		}
		d.Factories = append(d.Factories, f)
	}
	var out []*Draft
	for _, db := range order {
		out = append(out, drafts[db])
	}
	return out, skips
}

// refValue points a foreign key column at its table's factory.
func refValue(self, col string, r *store.Ref, refTo func(string) (string, string, bool)) (any, string) {
	if len(r.Fields) != 1 {
		return nil, "part of a foreign key over " + strings.Join(r.Fields, ", ") + " to " + r.Store + "; set it to a real row's value"
	}
	if r.Store == self {
		return nil, "refers to its own table; a value has to name a row that exists"
	}
	factory, key, ok := refTo(r.Store)
	if !ok {
		return nil, "refers to " + r.Store + ", which has no factory; set it to a real row's value"
	}
	g := map[string]any{"ref": factory}
	want := "id"
	if key != "" {
		want = key
	}
	if len(r.To) == 1 && r.To[0] != want {
		g["field"] = r.To[0]
	}
	return g, ""
}

// columnValue picks a value for a required column without a default.
func columnValue(table string, col *store.Field) (any, string) {
	t := strings.ToLower(col.Type)
	if len(col.Enum) > 0 {
		return gen("one_of", toAny(col.Enum)), ""
	}
	numeric := isNumeric(t)
	if col.Check != "" {
		if vals := literals(col.Check); len(vals) > 0 && !numeric {
			if len(vals) == 1 {
				return vals[0], ""
			}
			return gen("one_of", toAny(vals)), ""
		}
		if numeric {
			if lo, hi, ok := bounds(col.Check); ok {
				return gen("int", []any{lo, hi}), ""
			}
		}
	}
	v, guess := typeValue(table, col.Name, t)
	if col.Check != "" && guess == "" {
		guess = "check that " + col.Check + " holds with this value"
	}
	return v, guess
}

var sizeRe = regexp.MustCompile(`\((\d+)\)`)

func isNumeric(t string) bool {
	for _, p := range []string{"smallint", "integer", "bigint", "numeric", "decimal", "real", "double precision", "money"} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	return false
}

// typeValue picks a value from the column's type and name.
func typeValue(table, col, t string) (any, string) {
	switch {
	case strings.HasSuffix(t, "[]"):
		return []any{}, ""
	case t == "uuid":
		return gen("uuid", true), ""
	case isNumeric(t):
		return gen("int", []any{int64(1), int64(1000)}), ""
	case t == "boolean":
		return false, ""
	case t == "date":
		return gen("today", true), ""
	case strings.HasPrefix(t, "timestamp"):
		return gen("now", true), ""
	case strings.HasPrefix(t, "time"):
		return "12:00:00", ""
	case t == "interval":
		return "1 hour", ""
	case t == "json" || t == "jsonb":
		return map[string]any{}, ""
	case t == "inet":
		return "127.0.0.1", ""
	case t == "cidr":
		return "10.0.0.0/8", ""
	case t == "bytea":
		return col + " ${seq}", ""
	}
	text := t == "text" || t == "citext" || t == "name" || strings.HasPrefix(t, "character") || strings.HasPrefix(t, "varchar") || strings.HasPrefix(t, "char")
	if !text {
		return col + " ${seq}", "type " + t + " isn't one infer knows; check the value"
	}
	v, long := nameValue(col)
	if m := sizeRe.FindStringSubmatch(t); m != nil {
		n, _ := strconv.Atoi(m[1])
		if long > n {
			w := strings.ToUpper(strings.ReplaceAll(col, "_", ""))
			for len(w) < n {
				w += "X"
			}
			return w[:n], "a fixed value that fits " + t + "; change it if the column must be unique"
		}
	}
	return v, ""
}

// nameValue guesses a text value from a column's name, with the longest
// it can be.
func nameValue(col string) (any, int) {
	c := strings.ToLower(col)
	switch {
	case strings.Contains(c, "email"):
		return "user${seq}@example.com", 26
	case c == "url" || strings.HasSuffix(c, "_url") || c == "website" || c == "link":
		return "https://example.com/${seq}", 30
	case strings.Contains(c, "phone"):
		return gen("fake", "phone"), 15
	case c == "first_name":
		return gen("fake", "first_name"), 12
	case c == "last_name":
		return gen("fake", "last_name"), 12
	case c == "company" || c == "company_name":
		return gen("fake", "company"), 30
	case c == "city":
		return gen("fake", "city"), 12
	case c == "currency" || strings.HasSuffix(c, "_currency"):
		return "USD", 3
	case c == "country" || strings.HasSuffix(c, "_country") || c == "country_code":
		return "US", 2
	case c == "locale" || c == "language" || c == "lang":
		return "en", 2
	case c == "time_zone" || c == "timezone" || c == "tz":
		return "UTC", 3
	}
	return col + " ${seq}", len(col) + 7
}

var literalRe = regexp.MustCompile(`'((?:[^']|'')*)'`)

// literals reads the quoted values a check allows, as in
// CHECK ((status = ANY (ARRAY['a'::text, 'b'::text]))) or (x = 'a').
func literals(check string) []string {
	if strings.Contains(check, " OR ") || strings.Contains(check, "<>") || strings.Contains(check, "NOT ") {
		return nil
	}
	if !strings.Contains(check, "ANY") && !strings.Contains(check, " = '") {
		return nil
	}
	var out []string
	for _, m := range literalRe.FindAllStringSubmatch(check, -1) {
		out = append(out, strings.ReplaceAll(m[1], "''", "'"))
	}
	return out
}

var boundRe = regexp.MustCompile(`([<>]=?)\s*\(?\s*(-?\d+(?:\.\d+)?)`)

// bounds reads a numeric range from a check like ((x >= 1) AND (x <= 600)).
func bounds(check string) (int64, int64, bool) {
	if strings.Contains(check, " OR ") || strings.Contains(check, "(") && strings.Contains(strings.ToLower(check), "length(") {
		return 0, 0, false
	}
	ms := boundRe.FindAllStringSubmatch(check, -1)
	if len(ms) == 0 {
		return 0, 0, false
	}
	lo, hi := int64(math.MinInt64), int64(math.MaxInt64)
	for _, m := range ms {
		x, _ := strconv.ParseFloat(m[2], 64)
		switch m[1] {
		case ">":
			lo = max(lo, int64(math.Floor(x))+1)
		case ">=":
			lo = max(lo, int64(math.Ceil(x)))
		case "<":
			hi = min(hi, int64(math.Ceil(x))-1)
		case "<=":
			hi = min(hi, int64(math.Floor(x)))
		}
	}
	switch {
	case lo == math.MinInt64 && hi == math.MaxInt64:
		return 0, 0, false
	case lo == math.MinInt64:
		lo = min(int64(1), hi)
	}
	if hi == math.MaxInt64 {
		hi = lo + 999
	}
	if hi < lo {
		return 0, 0, false
	}
	return lo, hi, true
}

// Topics drafts a factory for each Pulsar topic with a registered JSON or
// Avro schema, one file per dependency.
func Topics(schemas []*store.Schema, ex *Existing, names map[string]bool) ([]*Draft, []Skip) {
	n := &namer{taken: names}
	var skips []Skip
	drafts := map[string]*Draft{}
	var order []string
	for _, sc := range schemas {
		if f := ex.ByStore[sc.Store]; f != "" {
			skips = append(skips, Skip{Store: sc.Store, Why: "factory " + f + " in " + ex.Files[f] + " already writes it"})
			continue
		}
		if len(sc.Fields) == 1 && sc.Fields[0].Name == "value" {
			skips = append(skips, Skip{Store: sc.Store, Why: "the topic has no registered JSON or Avro schema to draft from"})
			continue
		}
		dep, topic, _ := strings.Cut(sc.Store, ".")
		d := drafts[dep]
		if d == nil {
			d = &Draft{File: FileFor(dep), From: dep}
			drafts[dep] = d
			order = append(order, dep)
		}
		bare := topic[strings.LastIndex(topic, "/")+1:]
		f := &Factory{Name: n.name(singular(snake(bare)), dep), Store: sc.Store,
			Description: "A message on " + topic + ", drafted from its registered schema."}
		value := map[string]any{}
		var guesses []string
		for _, fl := range sc.Fields {
			if fl.Nullable {
				continue
			}
			v, g := avroValue(fl.Name, fl.Type)
			value[fl.Name] = v
			if g != "" {
				guesses = append(guesses, fl.Name+": "+g)
			}
		}
		if k := genWord(value); k != "" {
			skips = append(skips, Skip{Store: sc.Store, Why: "its field " + k + " has a generator's name, so write this factory by hand with fn:"})
			continue
		}
		f.Fields = []*Field{{Name: "key", Value: gen("uuid", true)}, {Name: "value", Value: value, Guess: strings.Join(guesses, "; ")}}
		d.Factories = append(d.Factories, f)
	}
	var out []*Draft
	for _, dep := range order {
		out = append(out, drafts[dep])
	}
	return out, skips
}

func avroValue(name, t string) (any, string) {
	if i := strings.Index(t, "|"); i >= 0 {
		t = t[:i]
	}
	switch t {
	case "string":
		v, _ := nameValue(name)
		return v, ""
	case "int", "long":
		return gen("int", []any{int64(1), int64(1000)}), ""
	case "float", "double":
		return gen("int", []any{int64(1), int64(1000)}), ""
	case "boolean":
		return false, ""
	case "array":
		return []any{}, ""
	case "map", "record":
		return map[string]any{}, ""
	}
	return name + " ${seq}", "type " + t + " isn't one infer knows; check the value"
}

// OpenAPI drafts a via: api factory for each POST operation with a JSON
// body. known maps a table's plural name, like advertisers, to its
// factory, so a path like /v1/advertisers/{id}/campaigns can ref it.
func OpenAPI(service, file string, doc map[string]any, known map[string]string, ex *Existing, names map[string]bool) (*Draft, []Skip) {
	n := &namer{taken: names}
	d := &Draft{File: FileFor(service + "_api"), From: file}
	var skips []Skip
	paths, _ := doc["paths"].(map[string]any)
	for _, p := range sortedKeys(paths) {
		item, _ := paths[p].(map[string]any)
		op, _ := item["post"].(map[string]any)
		if op == nil {
			continue
		}
		where := "POST " + p
		if have := ex.Ops[OpKey(service, "POST", p)]; have != "" {
			skips = append(skips, Skip{Store: service + " " + where, Why: "factory " + have + " already calls it"})
			continue
		}
		body := jsonSchema(doc, op["requestBody"], "content")
		if body == nil {
			skips = append(skips, Skip{Store: service + " " + where, Why: "the operation has no application/json request body"})
			continue
		}
		base := ""
		if id, _ := op["operationId"].(string); id != "" {
			base = snake(id)
		} else {
			segs := staticSegments(p)
			if len(segs) == 0 {
				skips = append(skips, Skip{Store: service + " " + where, Why: "no operationId and no path word to name it by"})
				continue
			}
			base = "create_" + singular(snake(segs[len(segs)-1]))
		}
		f := &Factory{Name: n.name(base, service), Via: "api", Store: service, Method: "POST",
			Description: "Made through " + where + " on " + service + ", drafted from " + file + "."}
		// Path parameters become fields, named after the word before them.
		path := p
		segs := strings.Split(p, "/")
		for i, s := range segs {
			if !strings.HasPrefix(s, "{") || !strings.HasSuffix(s, "}") {
				continue
			}
			param := strings.Trim(s, "{}")
			field := snake(param)
			var v any
			guess := ""
			if i > 0 && !strings.HasPrefix(segs[i-1], "{") {
				owner := singular(snake(segs[i-1]))
				if field == "id" {
					field = owner + "_id"
				}
				if fac := known[snake(segs[i-1])]; fac != "" {
					v = gen("ref", fac)
					guess = "path parameter " + param + " guessed to be the key of a record made by factory " + fac
				}
			}
			if v == nil {
				v = gen("uuid", true)
				guess = "path parameter " + param + "; point it at a record that exists, like {ref: FACTORY}"
			}
			path = strings.Replace(path, s, "${"+field+"}", 1)
			f.Fields = append(f.Fields, &Field{Name: field, Value: v, Guess: guess})
		}
		f.Path = path
		props, _ := body["properties"].(map[string]any)
		for _, name := range required(body) {
			ps := resolve(doc, props[name])
			f.Body = append(f.Body, name)
			if hasField(f.Fields, snake(name)) {
				continue // a path parameter or another spelling already sets it
			}
			v, g := propValue(doc, name, ps)
			f.Fields = append(f.Fields, &Field{Name: snake(name), Value: v, Guess: g})
		}
		if k := fieldsGenWord(f.Fields); k != "" {
			skips = append(skips, Skip{Store: service + " " + where, Why: "a property named " + k + " has a generator's name, so write this factory by hand with fn:"})
			n.taken[f.Name] = false
			continue
		}
		if len(f.Body) == 0 {
			skips = append(skips, Skip{Store: service + " " + where, Why: "the request body has no required properties to draft"})
			n.taken[f.Name] = false
			continue
		}
		f.Capture = capture(doc, op)
		d.Factories = append(d.Factories, f)
	}
	return d, skips
}

// jsonSchema finds the application/json schema under x[key].
func jsonSchema(doc map[string]any, x any, key string) map[string]any {
	m := resolve(doc, x)
	content, _ := m[key].(map[string]any)
	for ct, v := range content {
		if strings.HasPrefix(ct, "application/json") {
			mt, _ := v.(map[string]any)
			s := resolve(doc, mt["schema"])
			if s != nil {
				return s
			}
		}
	}
	return nil
}

// resolve follows a local $ref like #/components/schemas/Campaign.
func resolve(doc map[string]any, x any) map[string]any {
	m, _ := x.(map[string]any)
	for i := 0; m != nil && i < 10; i++ {
		ref, ok := m["$ref"].(string)
		if !ok {
			return m
		}
		var cur any = doc
		for _, part := range strings.Split(strings.TrimPrefix(ref, "#/"), "/") {
			cm, _ := cur.(map[string]any)
			cur = cm[strings.NewReplacer("~1", "/", "~0", "~").Replace(part)]
		}
		m, _ = cur.(map[string]any)
	}
	return m
}

func required(s map[string]any) []string {
	var out []string
	if r, ok := s["required"].([]any); ok {
		for _, x := range r {
			if n, ok := x.(string); ok {
				out = append(out, n)
			}
		}
	}
	return out
}

// propValue picks a value for one property of a JSON Schema.
func propValue(doc map[string]any, name string, s map[string]any) (any, string) {
	if s == nil {
		return name + " ${seq}", "no schema for " + name + "; check the value"
	}
	if ex, ok := s["example"]; ok {
		return ex, ""
	}
	if e, ok := s["enum"].([]any); ok && len(e) > 0 {
		return gen("one_of", e), ""
	}
	typ, _ := s["type"].(string)
	switch typ {
	case "string":
		switch s["format"] {
		case "uuid":
			return gen("uuid", true), ""
		case "date":
			return gen("today", true), ""
		case "date-time":
			return gen("now", true), ""
		case "email":
			return "user${seq}@example.com", ""
		case "uri", "url":
			return "https://example.com/${seq}", ""
		}
		v, long := nameValue(name)
		if ml, ok := num(s["maxLength"]); ok && float64(long) > ml {
			return strings.Repeat("x", int(ml)), "a fixed value that fits maxLength " + strconv.Itoa(int(ml))
		}
		sv, isString := v.(string)
		if ml, ok := num(s["minLength"]); ok && (ml > 8 || isString && len(strings.ReplaceAll(sv, "${seq}", "1")) < int(ml)) {
			return strings.Repeat("x", int(ml)), "a fixed value as long as minLength " + strconv.Itoa(int(ml))
		}
		return v, ""
	case "integer", "number":
		lo, hi := int64(1), int64(1000)
		mn, hasMin := num(s["minimum"])
		mx, hasMax := num(s["maximum"])
		if hasMin {
			lo = int64(math.Ceil(mn))
		}
		if e, ok := num(s["exclusiveMinimum"]); ok {
			lo = int64(math.Floor(e)) + 1
			hasMin = true
		} else if s["exclusiveMinimum"] == true && hasMin { // OpenAPI 3.0
			lo = int64(math.Floor(mn)) + 1
		}
		if hasMax {
			hi = int64(math.Floor(mx))
		}
		if e, ok := num(s["exclusiveMaximum"]); ok {
			hi = int64(math.Ceil(e)) - 1
			hasMax = true
		} else if s["exclusiveMaximum"] == true && hasMax { // OpenAPI 3.0
			hi = int64(math.Ceil(mx)) - 1
		}
		if hasMin && !hasMax {
			hi = lo + 999
		}
		if hasMax && !hasMin {
			lo = min(int64(1), hi)
		}
		if lo > hi {
			if hasMin {
				return mn, "no whole number fits its bounds; set a value it allows"
			}
			return mx, "no whole number fits its bounds; set a value it allows"
		}
		return gen("int", []any{lo, hi}), ""
	case "boolean":
		return false, ""
	case "array":
		if mi, ok := num(s["minItems"]); ok && mi > 0 {
			items := resolve(doc, s["items"])
			var one any = "x"
			if e, ok := items["enum"].([]any); ok && len(e) > 0 {
				one = e[0]
			} else if ex, ok := items["example"]; ok {
				one = ex
			}
			out := make([]any, int(mi))
			for i := range out {
				out[i] = one
			}
			return out, "a list of the least it may hold; check its items"
		}
		return []any{}, ""
	case "object":
		out := map[string]any{}
		props, _ := s["properties"].(map[string]any)
		var guesses []string
		for _, r := range required(s) {
			v, g := propValue(doc, r, resolve(doc, props[r]))
			out[r] = v
			if g != "" {
				guesses = append(guesses, r+": "+g)
			}
		}
		return out, strings.Join(guesses, "; ")
	}
	return name + " ${seq}", "no type for " + name + "; check the value"
}

// capture finds the created record's id in the success response.
func capture(doc map[string]any, op map[string]any) [][2]string {
	resps, _ := op["responses"].(map[string]any)
	for _, code := range []string{"201", "200"} {
		s := jsonSchema(doc, resps[code], "content")
		if s == nil {
			continue
		}
		props, _ := s["properties"].(map[string]any)
		if _, ok := props["id"]; ok {
			return [][2]string{{"id", "$.id"}}
		}
		for _, k := range sortedKeys(props) {
			inner, _ := resolve(doc, props[k])["properties"].(map[string]any)
			if _, ok := inner["id"]; ok {
				return [][2]string{{"id", "$." + k + ".id"}}
			}
		}
	}
	return nil
}

func staticSegments(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" && !strings.HasPrefix(s, "{") {
			out = append(out, s)
		}
	}
	return out
}

func num(x any) (float64, bool) {
	switch v := x.(type) {
	case int:
		return float64(v), true
	case int64:
		return float64(v), true
	case float64:
		return v, true
	case uint64:
		return float64(v), true
	}
	return 0, false
}

func gen(kind string, v any) map[string]any { return map[string]any{kind: v} }

func oneOf(v any) ([]any, bool) {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 1 {
		return nil, false
	}
	l, ok := m["one_of"].([]any)
	return l, ok
}

func toAny(ss []string) []any {
	out := make([]any, len(ss))
	for i, s := range ss {
		out[i] = s
	}
	return out
}

func join(a, b string) string {
	if a == "" {
		return b
	}
	return a + "; " + b
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

var camelRe = regexp.MustCompile(`([a-z0-9])([A-Z])`)

// snake turns createCampaign, order-events or db.console into
// create_campaign, order_events and db_console.
func snake(s string) string {
	s = camelRe.ReplaceAllString(s, "${1}_${2}")
	s = strings.ToLower(s)
	var b strings.Builder
	for _, r := range s {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' {
			b.WriteRune(r)
		} else if b.Len() > 0 && !strings.HasSuffix(b.String(), "_") {
			b.WriteByte('_')
		}
	}
	out := strings.TrimRight(b.String(), "_")
	if out == "" || out[0] < 'a' || out[0] > 'z' {
		out = "t_" + out
	}
	return out
}

// singular makes a table name's last word singular: campaigns → campaign,
// sign_in_failures → sign_in_failure, companies → company.
func singular(s string) string {
	switch {
	case strings.HasSuffix(s, "ies") && len(s) > 4:
		return s[:len(s)-3] + "y"
	case strings.HasSuffix(s, "sses"), strings.HasSuffix(s, "xes"), strings.HasSuffix(s, "ches"), strings.HasSuffix(s, "shes"):
		return s[:len(s)-2]
	case strings.HasSuffix(s, "ss"), strings.HasSuffix(s, "us"), strings.HasSuffix(s, "is"):
		return s
	case strings.HasSuffix(s, "s") && len(s) > 1:
		return s[:len(s)-1]
	}
	return s
}

func hasField(fs []*Field, name string) bool {
	for _, f := range fs {
		if f.Name == name {
			return true
		}
	}
	return false
}

// genWord finds a key in a literal map the draft holds, at any depth, that
// a factory would read as a generator (uuid, ref, …). Values infer made
// with gen() are single-key maps and are generators, not literals.
func genWord(v any) string {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range sortedKeys(x) {
			if isGenName(k) {
				return k
			}
			if !isGen(x[k]) {
				if w := genWord(x[k]); w != "" {
					return w
				}
			}
		}
	case []any:
		for _, e := range x {
			if !isGen(e) {
				if w := genWord(e); w != "" {
					return w
				}
			}
		}
	}
	return ""
}

func fieldsGenWord(fs []*Field) string {
	for _, f := range fs {
		if !isGen(f.Value) {
			if w := genWord(f.Value); w != "" {
				return w
			}
		}
	}
	return ""
}

func isGen(v any) bool {
	m, ok := v.(map[string]any)
	if !ok || len(m) != 1 {
		return false
	}
	for k := range m {
		return isGenName(k)
	}
	return false
}

func isGenName(k string) bool {
	for _, g := range genNames {
		if k == g {
			return true
		}
	}
	return false
}

var genNames = []string{"uuid", "now", "today", "one_of", "fake", "int", "ref", "fn"}
