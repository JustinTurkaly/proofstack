package run

import (
	"regexp"
	"sort"
	"strings"
)

// Masker hides secrets in anything a run saves: the values of secret
// variables, auth headers, bearer tokens and JSON fields named like secrets.
type Masker struct {
	values []string // longest first, so one secret inside another is fully hidden
}

var (
	reSecretName = regexp.MustCompile(`(?i)(token|secret|passw(or)?d|api[_-]?key|auth|credential|session|cookie|private[_-]?key)`)
	reBearer     = regexp.MustCompile(`(?i)\b(bearer|basic|token)\s+[A-Za-z0-9._~+/=-]{6,}`)
	reSecretJSON = regexp.MustCompile(`(?i)("[^"]*(?:token|secret|passw(?:or)?d|api[_-]?key|authorization|credential|private[_-]?key)[^"]*"\s*:\s*)"(?:[^"\\]|\\.)*"`)
)

// SecretName reports whether a variable, header or field name looks like it holds a secret.
func SecretName(name string) bool { return reSecretName.MatchString(name) }

// NewMasker hides the given values, and anything that looks like a secret.
func NewMasker(values []string) *Masker {
	m := &Masker{}
	m.Add(values...)
	return m
}

// Add hides more values, such as a token a test captured at run time.
func (m *Masker) Add(values ...string) {
	for _, v := range values {
		if len(v) >= 4 {
			m.values = append(m.values, v)
		}
	}
	sort.Slice(m.values, func(i, j int) bool { return len(m.values[i]) > len(m.values[j]) })
}

// Text masks secrets anywhere in s.
func (m *Masker) Text(s string) string {
	for _, v := range m.values {
		s = strings.ReplaceAll(s, v, Masked)
	}
	s = reBearer.ReplaceAllString(s, "$1 "+Masked)
	return reSecretJSON.ReplaceAllString(s, `$1"`+Masked+`"`)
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
