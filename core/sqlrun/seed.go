package sqlrun

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

// SeedTimeout caps one seed step: a dataset can take a while to load.
var SeedTimeout = 5 * time.Minute

// HasSeed reports whether a plan has any seed step.
func HasSeed(p *plan.Plan) bool {
	for _, sc := range p.Scenarios {
		for _, st := range sc.Steps {
			if st.Kind == plan.KindSeed {
				return true
			}
		}
	}
	return false
}

// ErrNoEnvstack stops a run whose plan has seed steps before its first
// step, when envstack isn't on PATH.
var ErrNoEnvstack = errors.New("this plan has seed steps, which make data through Envstack, but envstack isn't on PATH")

// SeedArgs is the envstack command line a seed step runs, with {{vars}}
// filled into its field values.
func SeedArgs(sd *plan.Seed, vars map[string]string) ([]string, error) {
	if sd.Dataset != "" {
		return []string{"data", "load", sd.Dataset}, nil
	}
	args := []string{"data", "make", sd.Factory}
	if sd.Count > 1 {
		args = append(args, "--count", strconv.Itoa(sd.Count))
	}
	for _, kv := range sd.Set {
		var missing []string
		v := reVar.ReplaceAllStringFunc(kv.Value, func(m string) string {
			name := reVar.FindStringSubmatch(m)[1]
			val, ok := vars[name]
			if !ok {
				missing = append(missing, name)
			}
			return val
		})
		if len(missing) > 0 {
			return nil, fmt.Errorf("set %s uses {{%s}}, which no var or earlier step set", kv.Name, missing[0])
		}
		args = append(args, "--set", kv.Name+"="+v)
	}
	// Envstack's --as keeps one record under a name, so it goes along
	// only for a single record; for more, as only names the vars.
	if sd.As != "" && sd.Count <= 1 {
		args = append(args, "--as", sd.As)
	}
	return args, nil
}

// SeedPrefix is the start of the var names a seed step hands on.
func SeedPrefix(sd *plan.Seed) string {
	if sd.As != "" {
		return sd.As
	}
	name, _, _ := strings.Cut(sd.Factory, ":")
	return varSafe(name)
}

var notVar = regexp.MustCompile(`[^A-Za-z0-9_]`)

func varSafe(s string) string { return notVar.ReplaceAllString(s, "_") }

// Seed runs a seed step with envstack (bin), and returns its result and
// the vars it hands on: each made record's fields.
func Seed(ctx context.Context, bin string, st plan.Step, vars map[string]string, mask *run.Masker) (out run.Step, captured map[string]string) {
	out = run.Step{ID: st.ID, Name: st.Name}
	start := time.Now()
	defer func() { out.DurationMs = time.Since(start).Milliseconds() }()
	if st.Seed == nil {
		out.Status, out.Error = run.Errored, "a seed step needs a seed field"
		return out, nil
	}
	args, err := SeedArgs(st.Seed, vars)
	if err != nil {
		out.Status, out.Error = run.Errored, mask.Text(err.Error())
		return out, nil
	}
	shown := "envstack " + strings.Join(args, " ")
	cctx, cancel := context.WithTimeout(ctx, SeedTimeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, bin, append([]string{"--json"}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err = cmd.Run()
	if err != nil && cctx.Err() != nil {
		why := "took longer than " + SeedTimeout.String()
		if ctx.Err() != nil {
			why = "was stopped: " + ctx.Err().Error()
		}
		out.Status, out.Error = run.Errored, mask.Text(shown+" "+why)
		return out, nil
	}
	code := 0
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		code = exit.ExitCode()
	} else if err != nil {
		out.Status, out.Error = run.Errored, mask.Text(shown+": "+err.Error())
		return out, nil
	}
	out.Response = &run.Response{ExitCode: &code, Stdout: clip(mask.Text(stdout.String())), Stderr: clip(mask.Text(stderr.String()))}
	if code != 0 {
		// Envstack's own words: the factory or dataset, what was asked
		// for, and how to fix it.
		var e struct {
			Error struct {
				Message string `json:"message"`
				Fix     string `json:"fix"`
			} `json:"error"`
		}
		msg := fmt.Sprintf("%s exited %d", shown, code)
		if json.Unmarshal(stdout.Bytes(), &e) == nil && e.Error.Message != "" {
			msg = shown + ": " + e.Error.Message
			if e.Error.Fix != "" {
				msg += "\nfix: " + e.Error.Fix
			}
		}
		out.Status, out.Error = run.Failed, mask.Text(msg)
		return out, nil
	}
	captured = map[string]string{}
	if st.Seed.Factory != "" {
		var doc struct {
			Record  map[string]json.RawMessage   `json:"record"`
			Records []map[string]json.RawMessage `json:"records"`
		}
		if err := json.Unmarshal(stdout.Bytes(), &doc); err != nil {
			out.Status, out.Error = run.Errored, mask.Text(shown+" printed something that isn't its JSON answer: "+err.Error())
			return out, nil
		}
		pre := SeedPrefix(st.Seed)
		if doc.Record != nil {
			fields(captured, pre, doc.Record)
			captured[pre+"_count"] = "1"
		} else {
			for i, r := range doc.Records {
				fields(captured, fmt.Sprintf("%s_%d", pre, i+1), r)
			}
			// The first record is also there without a number, so a step
			// can use {{AS_id}} however many were made.
			if len(doc.Records) > 0 {
				fields(captured, pre, doc.Records[0])
			}
			captured[pre+"_count"] = strconv.Itoa(len(doc.Records))
		}
	}
	names := make([]string, 0, len(captured))
	for k := range captured {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		v := captured[k]
		c := run.Captured{Name: k, Value: mask.Text(v)}
		if run.SecretName(k) {
			mask.Add(v)
			c.Value, c.Masked = mask.Text(v), true
		}
		out.Captures = append(out.Captures, c)
	}
	out.Status = run.Passed
	return out, captured
}

// fields puts a record's fields in vars as PREFIX_FIELD: strings as they
// are, other values as JSON.
func fields(vars map[string]string, prefix string, rec map[string]json.RawMessage) {
	for k, raw := range rec {
		var s string
		if json.Unmarshal(raw, &s) != nil {
			s = string(raw)
			if s == "null" {
				s = ""
			}
		}
		vars[prefix+"_"+varSafe(k)] = s
	}
}

func clip(s string) string {
	const max = 16 << 10
	if len(s) > max {
		return s[:max] + "…"
	}
	return s
}
