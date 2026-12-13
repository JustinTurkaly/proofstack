package hurl

import (
	"regexp"
	"sort"
	"strings"
)

// Masked is what a secret value is replaced with.
const Masked = "••••"

// masker hides secrets in anything a run saves: the values of secret
// variables, auth headers, bearer tokens and JSON fields named like secrets.
type masker struct {
	values []string // longest first, so one secret inside another is fully hidden
}

var (
	reSecretName = regexp.MustCompile(`(?i)(token|secret|passw(or)?d|api[_-]?key|auth|credential|session|cookie|private[_-]?key)`)
	reBearer     = regexp.MustCompile(`(?i)\b(bearer|basic|token)\s+[A-Za-z0-9._~+/=-]{6,}`)
	reSecretJSON = regexp.MustCompile(`(?i)("[^"]*(?:token|secret|passw(?:or)?d|api[_-]?key|authorization|credential|private[_-]?key)[^"]*"\s*:\s*)"(?:[^"\\]|\\.)*"`)
)

// secretName reports whether a variable, header or field name looks like it holds a secret.
func secretName(name string) bool { return reSecretName.MatchString(name) }

func newMasker(values []string) *masker {
	m := &masker{}
	m.add(values...)
	return m
}

// add hides more values, such as a token a test captured at run time.
func (m *masker) add(values ...string) {
	for _, v := range values {
		if len(v) >= 4 {
			m.values = append(m.values, v)
		}
	}
	sort.Slice(m.values, func(i, j int) bool { return len(m.values[i]) > len(m.values[j]) })
}

// text masks secrets anywhere in s.
func (m *masker) text(s string) string {
	for _, v := range m.values {
		s = strings.ReplaceAll(s, v, Masked)
	}
	s = reBearer.ReplaceAllString(s, "$1 "+Masked)
	return reSecretJSON.ReplaceAllString(s, `$1"`+Masked+`"`)
}

// header masks a header's value when its name says it carries a secret.
func (m *masker) header(name, value string) string {
	if secretName(name) {
		return Masked
	}
	return m.text(value)
}

// value masks a captured value: all of it when its name looks secret.
func (m *masker) value(name, value string) (string, bool) {
	if secretName(name) {
		return Masked, true
	}
	out := m.text(value)
	return out, out != value
}
