package run

import (
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"
)

// Masker hides secrets in anything a run saves: the values of secret
// variables, auth headers, bearer tokens and JSON fields named like secrets.
type Masker struct {
	values  []string // longest first, so one secret inside another is fully hidden
	numbers []string // secrets that are numbers, hidden only as a whole number
	once    sync.Mutex
}

var (
	reSecretName = regexp.MustCompile(`(?i)(token|secret|passw(or)?d|api[_-]?key|auth|credential|session|cookie|private[_-]?key)`)
	reBearer     = regexp.MustCompile(`(?i)\b(bearer|basic|token)\s+[A-Za-z0-9._~+/=-]{6,}`)
	// A password in a URL's userinfo, as in postgres://app:pw@db/app.
	reURLPass    = regexp.MustCompile(`([A-Za-z][A-Za-z0-9+.-]*://[^\s/?#@:"'\\]*:)(?:[^\s/?#"'\\]|\\.)+@`)
	reSecretJSON = regexp.MustCompile(`(?i)("[^"]*(?:token|secret|passw(?:or)?d|api[_-]?key|authorization|credential|private[_-]?key)[^"]*"\s*:\s*)"(?:[^"\\]|\\.)*"`)
)

// SecretName reports whether a variable, header or field name looks like it holds a secret.
func SecretName(name string) bool {
	return reSecretName.MatchString(reAuthor.ReplaceAllString(name, "$1"))
}

// reAuthor finds "author", as in author_id, which holds "auth" but names
// who wrote something. "authorization" is left alone.
var reAuthor = regexp.MustCompile(`(?i)author([^i]|$)`)

// NewMasker hides the given values, and anything that looks like a secret.
func NewMasker(values []string) *Masker {
	m := &Masker{}
	m.Add(values...)
	return m
}

// Add hides more values, such as a token a test captured at run time.
func (m *Masker) Add(values ...string) {
	for _, v := range values {
		if len(v) < 4 {
			continue
		}
		m.values = append(m.values, v)
		// A secret with quotes, backslashes or control characters shows up
		// escaped inside JSON bodies and values, so hide that form too.
		if b, _ := json.Marshal(v); string(b[1:len(b)-1]) != v {
			m.values = append(m.values, string(b[1:len(b)-1]))
		}
	}
	sort.Slice(m.values, func(i, j int) bool { return len(m.values[i]) > len(m.values[j]) })
}

// AddOnce is Add for a value that may come round again, such as a header
// sent with every sample: it is kept once. Several goroutines may call it
// at a time, while nothing else uses the masker.
func (m *Masker) AddOnce(v string) {
	m.once.Lock()
	defer m.once.Unlock()
	if !slices.Contains(m.values, v) {
		m.Add(v)
	}
}

// AddNumber hides values read from a database cell, such as a captured
// author_id. One that is a number is hidden only where no digit stands
// next to it, so a captured 2026 can't cut into a longer number; any
// other value is hidden as Add hides it. Use Add for a secret someone
// set, such as a var or a password, which is hidden wherever it shows.
func (m *Masker) AddNumber(values ...string) {
	for _, v := range values {
		if len(v) >= 4 && reNumber.MatchString(v) {
			m.numbers = append(m.numbers, v)
			continue
		}
		m.Add(v)
	}
}

var reNumber = regexp.MustCompile(`^-?[0-9]+(\.[0-9]+)?$`)

// numbersIn masks each number from AddNumber where no digit stands next to
// it in s.
func (m *Masker) numbersIn(s string) string {
	for _, n := range m.numbers {
		var b strings.Builder
		last := 0
		for from := 0; ; {
			i := strings.Index(s[from:], n)
			if i < 0 {
				break
			}
			i += from
			end := i + len(n)
			if (i == 0 || !isWordByte(s[i-1])) && (end == len(s) || !isWordByte(s[end])) {
				b.WriteString(s[last:i])
				b.WriteString(Masked)
				last = end
			}
			from = i + 1
		}
		b.WriteString(s[last:])
		s = b.String()
	}
	return s
}

func isWordByte(c byte) bool { return c >= '0' && c <= '9' }

// Values returns the secret values the masker hides, including any added
// at run time, so other records of the run can be masked the same way.
func (m *Masker) Values() []string {
	if m == nil {
		return nil
	}
	return append([]string(nil), m.values...)
}

// Text masks secrets anywhere in s.
func (m *Masker) Text(s string) string {
	for _, v := range m.values {
		s = strings.ReplaceAll(s, v, Masked)
	}
	s = m.numbersIn(s)
	s = reBearer.ReplaceAllString(s, "$1 "+Masked)
	s = reURLPass.ReplaceAllString(s, "${1}"+Masked+"@")
	return reSecretJSON.ReplaceAllString(s, `$1"`+Masked+`"`)
}

// Exact masks only the secret values themselves, not the patterns Text
// also hides. It is for source code, where "token string" is not a secret.
func (m *Masker) Exact(s string) string {
	for _, v := range m.values {
		s = strings.ReplaceAll(s, v, Masked)
	}
	return s
}

// Cut masks text that was cut short for size. Besides what Text hides, it
// hides the start of a secret left at the very end, where the cut split it.
func (m *Masker) Cut(s string) string {
	s = m.Text(s)
	for _, v := range m.values {
		for k := len(v) - 1; k > 0; k-- {
			if strings.HasSuffix(s, v[:k]) {
				return s[:len(s)-k] + Masked
			}
		}
	}
	for _, v := range m.numbers {
		for k := len(v) - 1; k > 0; k-- {
			if strings.HasSuffix(s, v[:k]) && (len(s) == k || !isWordByte(s[len(s)-k-1])) {
				return s[:len(s)-k] + Masked
			}
		}
	}
	return s
}

// Header masks a header's value when its name says it carries a secret.
func (m *Masker) Header(name, value string) string {
	if SecretName(name) {
		return Masked
	}
	return m.Text(value)
}

// Value masks a captured value: all of it when its name looks secret.
func (m *Masker) Value(name, value string) (string, bool) {
	if SecretName(name) {
		return Masked, true
	}
	out := m.Text(value)
	return out, out != value
}

// Errors masks every step's error text in a report read from another tool,
// which Proofstack did not see while it ran.
func (m *Masker) Errors(r *Report) {
	for i := range r.Scenarios {
		for j := range r.Scenarios[i].Steps {
			st := &r.Scenarios[i].Steps[j]
			st.Error = m.Text(st.Error)
		}
	}
}

// Report masks secrets anywhere in a report another program wrote, such as
// a plugin, which may not know which values are secret. Only the report's
// text is searched for secret values, so a secret that happens to be a
// number can't mask a duration or a count, or break the report's JSON.
// Inside an expected or actual value, a number equal to a secret is masked.
func (m *Masker) Report(r *Report) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	v, err := decodeNumbers(b)
	if err != nil {
		return err
	}
	b, err = json.Marshal(m.walk(v, false))
	if err != nil {
		return err
	}
	var out Report
	if err := json.Unmarshal(b, &out); err != nil {
		return err
	}
	*r = out
	return nil
}

// JSON masks a JSON value, such as an expect's expected or actual value:
// secrets in its strings, the values of keys named like secrets, and
// numbers equal to a secret. Text that isn't JSON is masked as text.
func (m *Masker) JSON(raw string) json.RawMessage {
	v, err := decodeNumbers([]byte(raw))
	if err != nil {
		return JSONValue(m.Text(raw))
	}
	b, err := json.Marshal(m.walk(v, true))
	if err != nil {
		return JSONValue(m.Text(raw))
	}
	return b
}

var reSecretKey = regexp.MustCompile(`(?i)(token|secret|passw(or)?d|api[_-]?key|authorization|credential|private[_-]?key)`)

func decodeNumbers(b []byte) (any, error) {
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return nil, err
	}
	return v, nil
}

// walk masks a decoded JSON value. inValue is true inside a value a test
// compared (expected or actual), where a number can be a secret.
func (m *Masker) walk(v any, inValue bool) any {
	switch x := v.(type) {
	case string:
		return m.Text(x)
	case json.Number:
		if inValue && m.has(string(x)) {
			return Masked
		}
		return x
	case []any:
		for i := range x {
			x[i] = m.walk(x[i], inValue)
		}
		return x
	case map[string]any:
		out := make(map[string]any, len(x))
		for k, val := range x {
			if !inValue && machineKeys[k] {
				out[k] = val // times, hashes, commits and plan ids never hold a secret
				continue
			}
			child := inValue || k == "expected" || k == "actual"
			switch val.(type) {
			case string, json.Number:
				if reSecretKey.MatchString(k) {
					out[m.Text(k)] = Masked
					continue
				}
			}
			out[m.Text(k)] = m.walk(val, child)
		}
		return out
	}
	return v
}

// machineKeys are report fields a tool or the plan writes, never a test's data.
var machineKeys = map[string]bool{"started_at": true, "hash": true, "commit": true, "schema": true, "id": true}

func (m *Masker) has(s string) bool {
	for _, v := range m.numbers {
		if v == s {
			return true
		}
	}
	for _, v := range m.values {
		if v == s {
			return true
		}
	}
	return false
}
