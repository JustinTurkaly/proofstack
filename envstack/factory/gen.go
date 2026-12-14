package factory

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"sort"
	"strings"
	"time"
)

// gen is one generator a field can hold, like {uuid: true}.
type gen struct {
	kind   string
	ref    string   // ref: the factory
	traits []string // ref: the traits, from ref: campaign:synced,paused
	field  string   // ref: the parent's field to use
	list   []any    // one_of
	fake   string
	min    int64 // int
	max    int64
	offset time.Duration // now
	days   int           // today
	cmd    string        // fn
}

var genKeys = []string{"uuid", "now", "today", "one_of", "fake", "int", "ref", "fn"}

const genFix = "use one generator: {uuid: true}, {now: true}, {today: true}, {one_of: [a, b]}, {fake: name}, {int: [1, 100]}, {ref: FACTORY}, {fn: COMMAND}"

// fakeKinds are the fake values envstack can make, each from a word list.
var fakeKinds = map[string]func(r *rand.Rand) string{
	"first_name": func(r *rand.Rand) string { return pick(r, firstNames) },
	"last_name":  func(r *rand.Rand) string { return pick(r, lastNames) },
	"name":       func(r *rand.Rand) string { return pick(r, firstNames) + " " + pick(r, lastNames) },
	"company": func(r *rand.Rand) string {
		return pick(r, lastNames) + " " + pick(r, companySuffixes)
	},
	"catchphrase": func(r *rand.Rand) string {
		return pick(r, adjectives) + " " + pick(r, nouns)
	},
	"word": func(r *rand.Rand) string { return pick(r, nouns) },
	"city": func(r *rand.Rand) string { return pick(r, cities) },
	"email": func(r *rand.Rand) string {
		return strings.ToLower(pick(r, firstNames)+"."+pick(r, lastNames)) + fmt.Sprintf("%d@example.com", r.IntN(1000))
	},
	"phone": func(r *rand.Rand) string { return fmt.Sprintf("+1-555-%03d-%04d", r.IntN(1000), r.IntN(10000)) },
}

var (
	firstNames      = []string{"Ava", "Ben", "Cara", "Dev", "Ella", "Finn", "Gia", "Hugo", "Iris", "Jon", "Kai", "Lena", "Max", "Nora", "Omar", "Pia", "Quinn", "Rosa", "Sam", "Tess", "Uma", "Vic", "Wren", "Yara", "Zane"}
	lastNames       = []string{"Abbott", "Banks", "Chen", "Diaz", "Ellis", "Ford", "Garcia", "Hayes", "Ito", "James", "Khan", "Lopez", "Moore", "Nash", "Ortiz", "Patel", "Reyes", "Silva", "Turner", "Vance", "Walsh", "Young"}
	companySuffixes = []string{"Labs", "Goods", "Outfitters", "Co", "Studio", "Supply", "Works", "Group"}
	adjectives      = []string{"Bright", "Bold", "Fresh", "Quiet", "Rapid", "Simple", "Smart", "Steady", "Sunny", "Swift", "Warm", "Wild"}
	nouns           = []string{"Launch", "Harvest", "Weekend", "Journey", "Spark", "Sale", "Season", "Promise", "Moment", "Wave", "Trail", "Story"}
	cities          = []string{"Austin", "Boston", "Chicago", "Denver", "Miami", "Portland", "Raleigh", "Seattle", "Tucson", "Omaha"}
)

func pick(r *rand.Rand, list []string) string { return list[r.IntN(len(list))] }

// FakeKinds lists the kinds {fake: KIND} takes.
func FakeKinds() []string { return sortedKeys(fakeKinds) }

// parseGen reads a map as a generator. It returns nil, nil for a plain map,
// which is a literal value (a JSON column, say).
func parseGen(m map[string]any) (*gen, error) {
	var found []string
	for _, k := range genKeys {
		if _, ok := m[k]; ok {
			found = append(found, k)
		}
	}
	if len(found) == 0 {
		return nil, nil
	}
	if len(found) > 1 {
		return nil, fmt.Errorf("a value holds one generator, not %s", strings.Join(found, " and "))
	}
	k := found[0]
	for extra := range m {
		if extra != k && !(k == "ref" && extra == "field") {
			return nil, fmt.Errorf("%s doesn't take %q", k, extra)
		}
	}
	g := &gen{kind: k}
	v := m[k]
	switch k {
	case "uuid":
		if v != true {
			return nil, errors.New("write uuid: true")
		}
	case "now":
		switch x := v.(type) {
		case bool:
			if !x {
				return nil, errors.New("write now: true, or now: -24h for a time before now")
			}
		case string:
			d, err := time.ParseDuration(x)
			if err != nil {
				return nil, fmt.Errorf("now: %q isn't a duration like -24h or 90m", x)
			}
			g.offset = d
		default:
			return nil, errors.New("write now: true, or now: -24h for a time before now")
		}
	case "today":
		switch x := v.(type) {
		case bool:
			if !x {
				return nil, errors.New("write today: true, or today: 7 for a week from today")
			}
		default:
			n, ok := whole(x)
			if !ok {
				return nil, errors.New("write today: true, or today: 7 for a week from today")
			}
			g.days = int(n)
		}
	case "one_of":
		l, ok := v.([]any)
		if !ok || len(l) == 0 {
			return nil, errors.New("one_of takes a list of values to pick from")
		}
		g.list = l
	case "fake":
		s, _ := v.(string)
		if _, ok := fakeKinds[s]; !ok {
			return nil, fmt.Errorf("fake: %v isn't a kind envstack makes; use one of: %s", v, strings.Join(FakeKinds(), ", "))
		}
		g.fake = s
	case "int":
		l, ok := v.([]any)
		var lo, hi int64
		var ok1, ok2 bool
		if ok && len(l) == 2 {
			lo, ok1 = whole(l[0])
			hi, ok2 = whole(l[1])
		}
		if !ok1 || !ok2 || lo > hi {
			return nil, errors.New("int takes [MIN, MAX], two whole numbers")
		}
		if hi-lo+1 <= 0 {
			return nil, errors.New("int: the range is too wide; keep MAX - MIN under 9223372036854775807")
		}
		g.min, g.max = lo, hi
	case "ref":
		s, _ := v.(string)
		name, traits, _ := strings.Cut(s, ":")
		if name == "" {
			return nil, errors.New("ref names a factory, like ref: advertiser or ref: campaign:synced")
		}
		g.ref = name
		if traits != "" {
			g.traits = strings.Split(traits, ",")
		}
		if f, ok := m["field"]; ok {
			g.field, _ = f.(string)
			if g.field == "" {
				return nil, errors.New("field names the parent's field to use, like field: code")
			}
		}
	case "fn":
		s, _ := v.(string)
		if strings.TrimSpace(s) == "" {
			return nil, errors.New("fn names a command, like fn: scripts/make-token.sh")
		}
		g.cmd = s
	}
	return g, nil
}

// whole reads a whole number from YAML or JSON.
func whole(v any) (int64, bool) {
	switch x := v.(type) {
	case int:
		return int64(x), true
	case int64:
		return x, true
	case float64:
		if x == float64(int64(x)) {
			return int64(x), true
		}
	case json.Number:
		n, err := x.Int64()
		return n, err == nil
	}
	return 0, false
}

// uuid makes a version 4 UUID from the random source, so a seed repeats it.
func uuid(r *rand.Rand) string {
	var b [16]byte
	for i := 0; i < 16; i += 8 {
		u := r.Uint64()
		for j := 0; j < 8; j++ {
			b[i+j] = byte(u >> (8 * j))
		}
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// show writes a value inside a longer string.
func show(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case nil:
		return ""
	case json.Number:
		return x.String()
	case map[string]any, []any:
		b, _ := json.Marshal(x)
		return string(b)
	}
	return fmt.Sprint(v)
}

// keys of a map, sorted, for messages.
func keyList(m map[string]any) string {
	k := make([]string, 0, len(m))
	for x := range m {
		k = append(k, x)
	}
	sort.Strings(k)
	return strings.Join(k, ", ")
}
