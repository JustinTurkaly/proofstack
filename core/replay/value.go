package replay

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/JustinTurkaly/proofstack/core/replay/dlv"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// Limits on how much of a value is kept.
const (
	MaxValueLen = 120
	maxItems    = 12
)

// loadConfig is what Delve loads of each value: one level, no pointers.
var loadConfig = dlv.LoadConfig{
	FollowPointers:     false,
	MaxVariableRecurse: 1,
	MaxStringLen:       256,
	MaxArrayValues:     maxItems,
	MaxStructFields:    maxItems,
}

// Names the replay masks beyond run.SecretName.
// Signing and encryption keys are masked too (signingKey, hmac_key, jwtKeyPEM);
// a cache or primary key stays readable.
var reReplaySecret = regexp.MustCompile(`(?i)(^|[^a-z])(dsn|hash|signature|salt)([^a-z]|$)|passwd|pwd$|(signing|hmac|jwt|encrypt\w*|master|aes|rsa|private)[_-]?key`)

// reURLPassword finds a password in a URL (scheme://user:pass@host).
var reURLPassword = regexp.MustCompile(`([a-zA-Z][a-zA-Z0-9+.-]*://[^/\s:@"]*:)[^@/\s"]+@`)

// MaskText hides URL passwords and, when m is set, everything m hides.
func MaskText(m *run.Masker, s string) string {
	s = reURLPassword.ReplaceAllString(s, "${1}"+run.Masked+"@")
	if m != nil {
		s = m.Text(s)
	}
	return s
}

// maskSource hides URL passwords and secret values in a line of code, but
// not the patterns Text hides, since "token string" in code is no secret.
func maskSource(m *run.Masker, s string) string {
	s = reURLPassword.ReplaceAllString(s, "${1}"+run.Masked+"@")
	if m != nil {
		s = m.Exact(s)
	}
	return s
}

// SecretName reports whether a variable, field or map key holds a secret.
func SecretName(name string) bool {
	return run.SecretName(name) || reReplaySecret.MatchString(name)
}

// Renderer turns Delve's values into short, masked strings.
type Renderer struct {
	Mask *run.Masker
}

// Var renders one argument or local.
func (r Renderer) Var(v dlv.Variable, arg bool) Var {
	out := Var{Name: v.Name, Type: shortType(v.Type), Arg: arg}
	if SecretName(v.Name) {
		out.Value, out.Masked = run.Masked, true
		return out
	}
	out.Value = r.finish(r.value(v, 0))
	out.Masked = strings.Contains(out.Value, run.Masked)
	return out
}

// finish masks a rendered value and cuts it to MaxValueLen, hiding a
// secret the cut split.
func (r Renderer) finish(s string) string {
	s = MaskText(r.Mask, s)
	if len(s) <= MaxValueLen {
		return s
	}
	cut := s[:MaxValueLen]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	if r.Mask != nil {
		cut = r.Mask.Cut(cut)
	}
	return cut + "…"
}

func (r Renderer) value(v dlv.Variable, depth int) string {
	if v.Unreadable != "" {
		return "<unreadable>"
	}
	switch v.Kind {
	case dlv.KindString:
		s := strconv.Quote(v.Value)
		if v.Len > int64(len(v.Value)) {
			s = s[:len(s)-1] + `…"`
		}
		return s
	case dlv.KindPointer, dlv.KindUnsafePointer:
		if v.Base == 0 && len(v.Children) == 0 && (v.Value == "" || v.Value == "0") {
			return "nil"
		}
		if len(v.Children) == 1 && v.Children[0].Kind != 0 && depth < 1 {
			return "&" + r.value(v.Children[0], depth+1)
		}
		return shortType(v.Type)
	case dlv.KindStruct:
		return r.composite(v, depth, structFields)
	case dlv.KindMap:
		if v.Base == 0 && v.Len == 0 {
			return "map[]"
		}
		return r.composite(v, depth, mapEntries)
	case dlv.KindSlice, dlv.KindArray:
		if isBytes(v) {
			return fmt.Sprintf("%s (len %d)", byteLabel(v), v.Len)
		}
		if v.Kind == dlv.KindSlice && v.Base == 0 && v.Len == 0 {
			return "nil"
		}
		// At a function's first line a captured slice can point at memory
		// the frame hasn't set up yet: show that as unreadable, not junk.
		for _, c := range v.Children {
			if c.Unreadable != "" {
				return "<unreadable>"
			}
		}
		return r.composite(v, depth, items)
	case dlv.KindInterface:
		if len(v.Children) == 0 || v.Children[0].Kind == 0 {
			return "nil"
		}
		c := v.Children[0]
		if c.Kind == dlv.KindPointer && c.Base == 0 && len(c.Children) == 0 {
			if c.Type == "" {
				return "nil"
			}
		}
		return shortType(c.Type) + " " + r.value(c, depth)
	case dlv.KindFunc:
		if v.Value == "" {
			return "nil"
		}
		return "func " + shortFunc(v.Value)
	case dlv.KindChan:
		return shortType(v.Type)
	default:
		if v.Value == "" {
			return shortType(v.Type)
		}
		return v.Value
	}
}

type shape int

const (
	structFields shape = iota
	mapEntries
	items
)

func (r Renderer) composite(v dlv.Variable, depth int, sh shape) string {
	open, close := "{", "}"
	prefix := shortType(v.Type)
	if sh == items {
		open, close = "[", "]"
		prefix = ""
	}
	if depth >= 1 || len(v.Children) == 0 && v.Len > 0 {
		if sh == structFields {
			return prefix + "{…}"
		}
		return fmt.Sprintf("%s%s… (len %d)%s", prefix, open, v.Len, close)
	}
	var parts []string
	switch sh {
	case structFields:
		for _, f := range v.Children {
			if SecretName(f.Name) {
				parts = append(parts, f.Name+": "+run.Masked)
				continue
			}
			parts = append(parts, f.Name+": "+r.value(f, depth+1))
		}
	case mapEntries:
		for i := 0; i+1 < len(v.Children); i += 2 {
			k := r.value(v.Children[i], depth+1)
			if SecretName(strings.Trim(k, `"`)) {
				parts = append(parts, k+": "+run.Masked)
				continue
			}
			parts = append(parts, k+": "+r.value(v.Children[i+1], depth+1))
		}
	case items:
		for _, c := range v.Children {
			parts = append(parts, r.value(c, depth+1))
		}
	}
	shown := len(parts)
	if sh == mapEntries {
		shown = len(v.Children) / 2
	}
	more := ""
	if sh != structFields && int64(shown) < v.Len {
		more = fmt.Sprintf(", … %d more", v.Len-int64(shown))
	}
	return prefix + open + strings.Join(parts, ", ") + more + close
}

// shortType drops package paths: *github.com/a/b/api.API becomes *api.API.
func shortType(t string) string {
	return reQualified.ReplaceAllString(t, "")
}

var reBytes = regexp.MustCompile(`^\[\d*\](uint8|byte)$`)

// isBytes reports whether a slice or array holds bytes, by its type or, for
// a named type such as json.RawMessage, by its items: raw bytes are shown
// by length only, since the masker can't find a secret in decimal numbers.
func isBytes(v dlv.Variable) bool {
	if reBytes.MatchString(shortType(v.Type)) {
		return true
	}
	for _, c := range v.Children {
		// Items of a named byte type (type Weekday uint8) keep their values.
		if c.Kind == dlv.KindUint8 && (c.Type == "uint8" || c.Type == "byte") {
			return true
		}
	}
	return false
}

func byteLabel(v dlv.Variable) string {
	if t := shortType(v.Type); !reBytes.MatchString(t) && t != "" {
		return t
	}
	return "[]byte"
}

var reQualified = regexp.MustCompile(`[A-Za-z0-9_.~-]+(\.[A-Za-z0-9_-]+)*/`)

func shortFunc(f string) string { return shortType(f) }

// URLPath is a helper for tests and matching: the path of a raw URL.
func URLPath(raw string) string {
	if u, err := url.Parse(raw); err == nil && u.Path != "" {
		return u.Path
	}
	return raw
}
