package factory

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/envstack/store"
)

// Opener finds a store by name, as envstack data stores lists them.
type Opener func(ctx context.Context, name string) (store.Store, error)

// Written is one record a make wrote, in the order it was written.
type Written struct {
	Store   string       `json:"store"`
	Factory string       `json:"factory"`
	Trait   string       `json:"trait,omitempty"`
	Record  store.Record `json:"record"`
	// Sent is the record as it was sent, which writing it again takes.
	Sent store.Record `json:"-"`
}

// State is what outlasts one load in an instance: the records kept by
// name, each factory's sequence and how many loads ran. A restore or
// reset of the stores starts it over.
type State struct {
	Named map[string]store.Record `json:"named"`
	Seq   map[string]int          `json:"seq"`
	Loads uint64                  `json:"loads"`
}

// Maker makes records from a library. One Maker is one load.
type Maker struct {
	Lib  Library
	Open Opener
	Dir  string    // the stack file's folder, where fn: commands run
	Seed uint64    // every random value comes from this
	Now  time.Time // what now: and today: mean
	// State holds the records kept by name, for ${NAME.FIELD}, and the
	// sequences, so ${seq} keeps counting from one load to the next.
	State   *State
	Written []Written

	rng    *rand.Rand
	stores map[string]store.Store
	depth  int
}

// New starts a load from st, or from nothing when st is nil. The random
// source depends on the seed and on how many loads came before, so the
// same seed from the same state makes the same records, and a second load
// with that seed doesn't repeat the first one's ids.
func New(lib Library, open Opener, dir string, seed uint64, now time.Time, st *State) *Maker {
	if st == nil {
		st = &State{}
	}
	if st.Named == nil {
		st.Named = map[string]store.Record{}
	}
	if st.Seq == nil {
		st.Seq = map[string]int{}
	}
	stream := 0x656e76737461636b ^ st.Loads
	st.Loads++
	return &Maker{Lib: lib, Open: open, Dir: dir, Seed: seed, Now: now, State: st,
		rng: rand.New(rand.NewPCG(seed, stream)), stores: map[string]store.Store{}}
}

// MakeError says which factory, trait and field a failed record came
// from. It wraps the store's own error, so the store's words show.
// StoreError is an error a store gave back while opening or writing, as
// opposed to a mistake in the factory or the values passed in.
type StoreError struct{ Err error }

func (e *StoreError) Error() string { return e.Err.Error() }
func (e *StoreError) Unwrap() error { return e.Err }

type MakeError struct {
	Factory string
	Trait   string // the trait that set the field, if one did
	Field   string
	Store   string
	Also    int // 1-based, for an also: record
	Err     error
}

func (e *MakeError) Error() string {
	var at []string
	if e.Also > 0 {
		at = append(at, fmt.Sprintf("also record %d", e.Also))
	}
	if e.Field != "" {
		at = append(at, "field "+e.Field)
	}
	switch e.Trait {
	case "":
	case setByCaller:
		at = append(at, "set by the caller")
	default:
		at = append(at, "trait "+e.Trait)
	}
	s := "factory " + e.Factory
	if len(at) > 0 {
		s += " (" + strings.Join(at, ", ") + ")"
	}
	return s + ": " + e.Err.Error()
}

func (e *MakeError) Unwrap() error { return e.Err }

const setByCaller = "\x00set"

// Make makes one record of factory with the traits applied in order and
// set's values over everything, writes it and its also: records, and
// returns it as its store kept it.
func (m *Maker) Make(ctx context.Context, factory string, traits []string, set map[string]any) (store.Record, error) {
	f, ok := m.Lib[factory]
	if !ok {
		return nil, &MakeError{Factory: factory, Err: fmt.Errorf("there is no factory %s; the factories are: %s", factory, strings.Join(m.Lib.Names(), ", "))}
	}
	for _, t := range traits {
		if _, ok := f.Traits[t]; !ok {
			return nil, &MakeError{Factory: factory, Err: fmt.Errorf("factory %s has no trait %s; %s", factory, t, traitFix(f))}
		}
	}
	if m.depth > 20 {
		return nil, &MakeError{Factory: factory, Err: errors.New("refs go more than 20 deep; two factories probably ref each other")}
	}
	m.depth++
	defer func() { m.depth-- }()
	m.State.Seq[factory]++

	s := &scope{m: m, ctx: ctx, f: f, seq: m.State.Seq[factory], exprs: map[string]any{}, prov: map[string]string{},
		vals: map[string]any{}, busy: map[string]bool{}}
	for k, v := range f.Fields {
		s.exprs[k] = v
	}
	for _, t := range traits {
		for k, v := range f.Traits[t].Fields {
			s.exprs[k], s.prov[k] = v, t
		}
	}
	for k, v := range set {
		s.exprs[k], s.prov[k] = v, setByCaller
	}
	// Fields are made in name order, so the same seed draws the same
	// values whatever order the file lists them in.
	for _, k := range sortedKeys(s.exprs) {
		if _, err := s.field(k); err != nil {
			return nil, err
		}
	}

	// Fields named with a leading _ help make others and aren't written.
	out := map[string]any{}
	for k, v := range s.vals {
		if !strings.HasPrefix(k, "_") {
			out[k] = v
		}
	}
	var rec store.Record
	var err error
	if f.Via == "api" {
		rec, err = m.viaAPI(ctx, s, out)
	} else {
		rec, err = m.write(ctx, f.Store, out, func(field string, err error) error {
			return &MakeError{Factory: factory, Trait: s.prov[field], Field: field, Store: f.Store, Err: err}
		})
		if err == nil {
			m.Written = append(m.Written, Written{Store: f.Store, Factory: factory, Record: rec, Sent: out})
			rec = merge(out, rec)
		}
	}
	if err != nil {
		return nil, err
	}

	alsos := []struct {
		trait string
		a     *Also
	}{}
	for _, a := range f.Also {
		alsos = append(alsos, struct {
			trait string
			a     *Also
		}{"", a})
	}
	for _, t := range traits {
		for _, a := range f.Traits[t].Also {
			alsos = append(alsos, struct {
				trait string
				a     *Also
			}{t, a})
		}
	}
	for i, x := range alsos {
		if err := m.also(ctx, factory, x.trait, i+1, x.a, rec); err != nil {
			return nil, err
		}
	}
	return rec, nil
}

// write inserts one record, naming the field the store blamed.
func (m *Maker) write(ctx context.Context, name string, rec store.Record, blame func(field string, err error) error) (store.Record, error) {
	st, err := m.store(ctx, name)
	if err != nil {
		return nil, blame("", &StoreError{err})
	}
	got, err := st.Insert(ctx, rec)
	if err != nil {
		var re *store.RefusedError
		field := ""
		if errors.As(err, &re) {
			field = re.Field
		}
		return nil, blame(field, &StoreError{err})
	}
	return got, nil
}

func (m *Maker) store(ctx context.Context, name string) (store.Store, error) {
	if st, ok := m.stores[name]; ok {
		return st, nil
	}
	st, err := m.Open(ctx, name)
	if err != nil {
		return nil, err
	}
	m.stores[name] = st
	return st, nil
}

// viaAPI makes the record through the service's own API and captures the
// fields the answer gives back.
func (m *Maker) viaAPI(ctx context.Context, s *scope, out map[string]any) (store.Record, error) {
	f := s.f
	fail := func(err error) error { return &MakeError{Factory: f.Name, Store: f.Store, Err: err} }
	st, err := m.store(ctx, f.Store)
	if err != nil {
		return nil, fail(&StoreError{err})
	}
	if st.Kind() != "http" {
		return nil, fail(fmt.Errorf("via: api needs a service's API, and %s is a %s store", f.Store, st.Kind()))
	}
	rs := &scope{m: m, ctx: ctx, f: f, seq: s.seq, self: s.vals, fields: out}
	req := store.Record{"path": f.Request.Path}
	if f.Request.Method != "" {
		req["method"] = f.Request.Method
	}
	if f.Request.Body != nil {
		req["body"] = f.Request.Body
	}
	if f.Request.Headers != nil {
		req["headers"] = f.Request.Headers
	}
	v, err := rs.eval("request", map[string]any(req))
	if err != nil {
		return nil, err
	}
	ans, err := st.Insert(ctx, v.(map[string]any))
	if err != nil {
		return nil, fail(&StoreError{err})
	}
	rec := merge(out, nil)
	for _, name := range sortedKeys(f.Capture) {
		got, ok := jsonPath(ans["body"], f.Capture[name])
		if !ok {
			return nil, &MakeError{Factory: f.Name, Field: name, Store: f.Store,
				Err: fmt.Errorf("the answer has nothing at %s to capture; it was %s", f.Capture[name], show(ans["body"]))}
		}
		rec[name] = got
	}
	m.Written = append(m.Written, Written{Store: f.Store, Factory: f.Name, Record: rec})
	return rec, nil
}

// also writes one also: record, or one per item of each.
func (m *Maker) also(ctx context.Context, factory, trait string, n int, a *Also, self store.Record) error {
	s := &scope{m: m, ctx: ctx, f: m.Lib[factory], self: self, seq: m.State.Seq[factory]}
	fail := func(field string, err error) error {
		return &MakeError{Factory: factory, Trait: trait, Also: n, Field: field, Store: a.Store, Err: err}
	}
	items := []any{nil}
	each := a.Each != nil
	if each {
		v, err := s.eval("each", a.Each)
		if err != nil {
			return fail("", err)
		}
		list, ok := v.([]any)
		if !ok {
			return fail("", fmt.Errorf("each must be a list, and it was %s", show(v)))
		}
		items = list
	}
	for _, it := range items {
		s.item, s.hasItem = it, each
		v, err := s.eval("record", map[string]any(a.Record))
		if err != nil {
			return fail("", err)
		}
		got, err := m.write(ctx, a.Store, v.(map[string]any), fail)
		if err != nil {
			return err
		}
		m.Written = append(m.Written, Written{Store: a.Store, Factory: factory, Trait: trait, Record: got, Sent: v.(map[string]any)})
	}
	return nil
}

// Expand makes a value outside any factory, as a dataset's outputs are:
// ${NAME.FIELD} names a record kept by name.
func (m *Maker) Expand(ctx context.Context, v any) (any, error) {
	s := &scope{m: m, ctx: ctx, f: &Factory{Name: "the dataset"}, self: map[string]any{}}
	return s.eval("", v)
}

// scope is where a value is made: the factory's fields, made lazily so
// ${self.FIELD} can name a field made later, or a fixed self.
type scope struct {
	m       *Maker
	ctx     context.Context
	f       *Factory
	seq     int
	exprs   map[string]any
	prov    map[string]string
	vals    map[string]any
	busy    map[string]bool
	self    map[string]any // fixed: the record as kept, for also: and request
	fields  map[string]any // ${fields}, in a request
	item    any
	hasItem bool
	cur     string // the field being made
}

func (s *scope) fail(field string, err error) error {
	var me *MakeError
	if errors.As(err, &me) {
		return err
	}
	return &MakeError{Factory: s.f.Name, Trait: s.prov[field], Field: field, Err: err}
}

// field makes one field, once.
func (s *scope) field(k string) (any, error) {
	if v, ok := s.vals[k]; ok {
		return v, nil
	}
	if s.busy[k] {
		return nil, s.fail(k, fmt.Errorf("fields refer to each other in a loop through %s", k))
	}
	s.busy[k] = true
	prev := s.cur
	s.cur = k
	v, err := s.eval(k, s.exprs[k])
	s.cur = prev
	if err != nil {
		return nil, s.fail(k, err)
	}
	s.vals[k] = v
	return v, nil
}

// eval makes a value: a generator, a string with ${...} in it, or a list
// or map of values.
func (s *scope) eval(path string, v any) (any, error) {
	switch x := v.(type) {
	case string:
		return s.interpolate(x)
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			r, err := s.eval(fmt.Sprintf("%s[%d]", path, i), e)
			if err != nil {
				return nil, err
			}
			out[i] = r
		}
		return out, nil
	case map[string]any:
		g, err := parseGen(x)
		if err != nil {
			return nil, err
		}
		if g != nil {
			return s.generate(g)
		}
		out := make(map[string]any, len(x))
		for _, k := range sortedKeys(x) {
			r, err := s.eval(path+"."+k, x[k])
			if err != nil {
				return nil, err
			}
			out[k] = r
		}
		return out, nil
	}
	return v, nil
}

func (s *scope) generate(g *gen) (any, error) {
	r := s.m.rng
	switch g.kind {
	case "uuid":
		return uuid(r), nil
	case "now":
		return s.m.Now.Add(g.offset).UTC().Format(time.RFC3339), nil
	case "today":
		return s.m.Now.AddDate(0, 0, g.days).Format("2006-01-02"), nil
	case "one_of":
		return s.eval("one_of", g.list[r.IntN(len(g.list))])
	case "fake":
		return fakeKinds[g.fake](r), nil
	case "int":
		return g.min + r.Int64N(g.max-g.min+1), nil
	case "ref":
		parent, err := s.m.Make(s.ctx, g.ref, g.traits, nil)
		if err != nil {
			return nil, err
		}
		key := g.field
		if key == "" {
			key = s.m.Lib[g.ref].Key
		}
		if key == "" {
			key = "id"
		}
		v, ok := parent[key]
		if !ok {
			return nil, fmt.Errorf("the %s record has no %s to refer to; set key: on factory %s, or field: on the ref", g.ref, key, g.ref)
		}
		return v, nil
	case "fn":
		return s.fn(g.cmd)
	}
	return nil, fmt.Errorf("unknown generator %s", g.kind)
}

// fn runs a command for a value the generators can't make. It gets the
// record so far as JSON on stdin and ENVSTACK_SEED, so it can repeat
// itself; its stdout is the value, as JSON if it parses.
func (s *scope) fn(command string) (any, error) {
	args := strings.Fields(command)
	bin := args[0]
	if strings.Contains(bin, "/") && !filepath.IsAbs(bin) {
		bin = filepath.Join(s.m.Dir, bin)
	}
	ctx, cancel := context.WithTimeout(s.ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args[1:]...)
	cmd.Dir = s.m.Dir
	in, _ := json.Marshal(map[string]any{"factory": s.f.Name, "field": s.cur, "seq": s.seq,
		"seed": strconv.FormatUint(s.m.Seed, 10), "record": s.vals})
	cmd.Stdin = bytes.NewReader(in)
	cmd.Env = append(os.Environ(), "ENVSTACK_SEED="+strconv.FormatUint(s.m.Seed, 10), "ENVSTACK_SEQ="+strconv.Itoa(s.seq))
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(errb.String())
		if len(msg) > 300 {
			msg = msg[len(msg)-300:]
		}
		if msg != "" {
			err = fmt.Errorf("%w: %s", err, msg)
		}
		return nil, fmt.Errorf("fn %s failed: %w", command, err)
	}
	text := bytes.TrimSpace(out.Bytes())
	var v any
	if decode(text, &v) == nil {
		return v, nil
	}
	return string(text), nil
}

// interpolate fills ${...} in a string. A string that is one ${...} and
// nothing else keeps the value's own type: a number, a list, a map.
// $${ writes a literal ${.
func (s *scope) interpolate(str string) (any, error) {
	if !strings.Contains(str, "${") {
		return str, nil
	}
	var b strings.Builder
	var only any
	parts := 0
	for i := 0; i < len(str); {
		if strings.HasPrefix(str[i:], "$${") {
			b.WriteString("${")
			parts += 2
			i += 3
			continue
		}
		if !strings.HasPrefix(str[i:], "${") {
			b.WriteByte(str[i])
			parts += 2
			i++
			continue
		}
		end := strings.IndexByte(str[i:], '}')
		if end < 0 {
			return nil, fmt.Errorf("%q has ${ with no closing }", str)
		}
		v, err := s.lookup(strings.TrimSpace(str[i+2 : i+end]))
		if err != nil {
			return nil, err
		}
		only = v
		parts++
		b.WriteString(show(v))
		i += end + 1
	}
	if parts == 1 {
		return only, nil
	}
	return b.String(), nil
}

// lookup finds what ${expr} names: seq, item, fields, self.FIELD, a field
// of this record, or a record kept by name.
func (s *scope) lookup(expr string) (any, error) {
	head, rest, _ := strings.Cut(expr, ".")
	switch head {
	case "seq":
		if rest == "" {
			return s.seq, nil
		}
	case "item":
		if !s.hasItem {
			return nil, errors.New("${item} works only in an also record that has each")
		}
		return walk(s.item, rest, expr)
	case "fields":
		if s.fields == nil {
			return nil, errors.New("${fields} only means something in a via: api request")
		}
		if rest == "" {
			return s.fields, nil
		}
	case "self":
		if rest == "" {
			return nil, errors.New("name a field: ${self.FIELD}")
		}
		head, rest, _ = strings.Cut(rest, ".")
		v, ok, err := s.selfField(head)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("${self.%s}: the record has no field %s", head, head)
		}
		return walk(v, rest, expr)
	}
	if v, ok, err := s.selfField(head); err != nil {
		return nil, err
	} else if ok {
		return walk(v, rest, expr)
	}
	if r, ok := s.m.State.Named[head]; ok {
		return walk(map[string]any(r), rest, expr)
	}
	return nil, fmt.Errorf("${%s} names nothing: not a field of %s and not a record kept by name", expr, s.f.Name)
}

func (s *scope) selfField(k string) (any, bool, error) {
	if s.self != nil {
		v, ok := s.self[k]
		return v, ok, nil
	}
	if _, ok := s.exprs[k]; !ok {
		return nil, false, nil
	}
	v, err := s.field(k)
	return v, err == nil, err
}

// walk follows a dotted path into a value: a.b.0.c.
func walk(v any, path, expr string) (any, error) {
	if path == "" {
		return v, nil
	}
	for _, p := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			n, ok := x[p]
			if !ok {
				return nil, fmt.Errorf("${%s}: there is no %s; it has %s", expr, p, keyList(x))
			}
			v = n
		case []any:
			i, err := strconv.Atoi(p)
			if err != nil || i < 0 || i >= len(x) {
				return nil, fmt.Errorf("${%s}: %s isn't an index of a list of %d", expr, p, len(x))
			}
			v = x[i]
		default:
			return nil, fmt.Errorf("${%s}: %s is inside a value that has no fields", expr, p)
		}
	}
	return v, nil
}

// jsonPath reads $, $.a.b, $.a[0].b and $['a b'] from a decoded answer.
func jsonPath(v any, path string) (any, bool) {
	if !strings.HasPrefix(path, "$") {
		return nil, false
	}
	p := path[1:]
	for p != "" {
		switch {
		case strings.HasPrefix(p, "['"):
			end := strings.Index(p, "']")
			if end < 0 {
				return nil, false
			}
			m, ok := v.(map[string]any)
			if !ok {
				return nil, false
			}
			if v, ok = m[p[2:end]]; !ok {
				return nil, false
			}
			p = p[end+2:]
		case p[0] == '[':
			end := strings.IndexByte(p, ']')
			if end < 0 {
				return nil, false
			}
			i, err := strconv.Atoi(p[1:end])
			l, ok := v.([]any)
			if err != nil || !ok || i < 0 || i >= len(l) {
				return nil, false
			}
			v, p = l[i], p[end+1:]
		case p[0] == '.':
			p = p[1:]
			end := strings.IndexAny(p, ".[")
			if end < 0 {
				end = len(p)
			}
			m, ok := v.(map[string]any)
			if !ok {
				return nil, false
			}
			if v, ok = m[p[:end]]; !ok {
				return nil, false
			}
			p = p[end:]
		default:
			return nil, false
		}
	}
	return v, true
}

func merge(a, b map[string]any) store.Record {
	out := store.Record{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}
