// Package expect checks a value against an expect's operator, in Go, the
// same way the curl runtime and Hurl do. Steps that Proofstack runs itself,
// such as sql steps, use it; later data checks can share it.
package expect

import (
	"encoding/json"
	"fmt"
	"math"
	"math/big"
	"reflect"
	"regexp"
	"strconv"
	"strings"
)

// Result is one check's outcome. Actual is what the page shows as Got: the
// value itself, or its size for count and is_empty, as Hurl reports it.
type Result struct {
	Passed  bool
	Actual  json.RawMessage
	Message string
}

// Check holds actual (any JSON value, or nil for none) to op and want.
// not flips the outcome.
func Check(op string, want json.RawMessage, not bool, actual any) Result {
	var e any
	if len(want) > 0 {
		// Keep numbers exact: a bigint id must not round to a neighbour.
		dec := json.NewDecoder(strings.NewReader(string(want)))
		dec.UseNumber()
		if err := dec.Decode(&e); err != nil {
			return Result{Message: "the expected value is not JSON: " + err.Error()}
		}
	}
	ok, msg := holds(op, e, actual)
	shown := actual
	if (op == "count" || op == "is_empty") && sized(actual) {
		shown = size(actual)
	}
	raw, err := json.Marshal(shown)
	if err != nil {
		raw = nil
	}
	return Result{Passed: msg == "" && ok != not, Actual: raw, Message: msg}
}

// Ops is every operator Check knows.
var Ops = []string{"equals", "contains", "matches", "exists", "count", "less_than", "greater_than",
	"at_least", "at_most", "starts_with", "ends_with", "is_type", "is_empty"}

// Types is every is_type value Check knows.
var Types = []string{"string", "integer", "float", "number", "boolean", "collection", "array", "object", "null"}

func holds(op string, e, a any) (bool, string) {
	switch op {
	case "equals":
		return Equal(a, e), ""
	case "contains":
		switch av := a.(type) {
		case string:
			es, ok := e.(string)
			return ok && strings.Contains(av, es), ""
		case []any:
			for _, x := range av {
				if Equal(x, e) {
					return true, ""
				}
			}
		}
		return false, ""
	case "matches":
		pat, ok := e.(string)
		if !ok {
			return false, "matches needs a regular expression as its value"
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			return false, "the regular expression does not compile: " + err.Error()
		}
		s, ok := a.(string)
		return ok && re.MatchString(s), ""
	case "exists":
		return a != nil, ""
	case "count":
		n, ok := exact(e)
		arr, isArr := a.([]any)
		return ok && isArr && n.Cmp(new(big.Rat).SetInt64(int64(len(arr)))) == 0, ""
	case "less_than", "greater_than", "at_least", "at_most":
		x, ok1 := exact(a)
		y, ok2 := exact(e)
		if !ok1 || !ok2 {
			return false, ""
		}
		c := x.Cmp(y)
		switch op {
		case "less_than":
			return c < 0, ""
		case "greater_than":
			return c > 0, ""
		case "at_least":
			return c >= 0, ""
		}
		return c <= 0, ""
	case "starts_with", "ends_with":
		s, ok1 := a.(string)
		p, ok2 := e.(string)
		if !ok1 || !ok2 {
			return false, ""
		}
		if op == "starts_with" {
			return strings.HasPrefix(s, p), ""
		}
		return strings.HasSuffix(s, p), ""
	case "is_empty":
		return sized(a) && size(a) == 0, ""
	case "is_type":
		t, _ := e.(string)
		return isType(a, t), ""
	}
	return false, fmt.Sprintf("%q is not an operator Proofstack can check itself", op)
}

// Equal compares two JSON values the way jq does: numbers by value,
// objects and arrays by their contents. Numbers compare exactly, so two
// bigints that differ only past float64's precision are not equal.
func Equal(a, b any) bool {
	return equal(Normal(a), Normal(b))
}

func equal(a, b any) bool {
	x, ok1 := exact(a)
	y, ok2 := exact(b)
	if ok1 && ok2 {
		return x.Cmp(y) == 0
	}
	switch av := a.(type) {
	case []any:
		bv, ok := b.([]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for i := range av {
			if !equal(av[i], bv[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		bv, ok := b.(map[string]any)
		if !ok || len(av) != len(bv) {
			return false
		}
		for k, v := range av {
			w, ok := bv[k]
			if !ok || !equal(v, w) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

// Normal turns a value into plain JSON types (json.Number, string, bool,
// nil, []any, map[string]any) by a round trip through JSON.
func Normal(v any) any {
	b, err := json.Marshal(v)
	if err != nil {
		return v
	}
	dec := json.NewDecoder(strings.NewReader(string(b)))
	dec.UseNumber()
	var out any
	if dec.Decode(&out) != nil {
		return v
	}
	return out
}

// exact reads a number without losing precision.
func exact(v any) (*big.Rat, bool) {
	switch n := v.(type) {
	case json.Number:
		r, ok := new(big.Rat).SetString(n.String())
		return r, ok
	case float64:
		return decimal(n, 64)
	case float32:
		return decimal(float64(n), 32)
	}
	if f, ok := number(v); ok {
		switch n := v.(type) {
		case int64:
			return new(big.Rat).SetInt64(n), true
		case uint64:
			return new(big.Rat).SetInt(new(big.Int).SetUint64(n)), true
		}
		return exact(f)
	}
	return nil, false
}

// decimal reads a float as the shortest decimal that names it, so a column
// holding 0.1 compares equal to 0.1 and not to its binary neighbour.
func decimal(f float64, bits int) (*big.Rat, bool) {
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return nil, false
	}
	return new(big.Rat).SetString(strconv.FormatFloat(f, 'g', -1, bits))
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	case json.Number:
		f, err := n.Float64()
		return f, err == nil
	}
	return 0, false
}

func sized(v any) bool {
	switch v.(type) {
	case string, []any, map[string]any:
		return true
	}
	return false
}

func size(v any) int {
	switch x := v.(type) {
	case string:
		return len([]rune(x))
	case []any:
		return len(x)
	case map[string]any:
		return len(x)
	}
	return 0
}

func isType(a any, t string) bool {
	n, isNum := number(a)
	switch t {
	case "string":
		_, ok := a.(string)
		return ok
	case "number":
		return isNum
	case "integer":
		return isNum && n == math.Floor(n)
	case "float":
		return isNum && n != math.Floor(n)
	case "boolean":
		_, ok := a.(bool)
		return ok
	case "array":
		_, ok := a.([]any)
		return ok
	case "object":
		_, ok := a.(map[string]any)
		return ok
	case "collection":
		switch a.(type) {
		case []any, map[string]any:
			return true
		}
	case "null":
		return a == nil
	}
	return false
}
