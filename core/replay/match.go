package replay

import (
	"net/url"
	"regexp"
	"strings"

	"github.com/JustinTurkaly/proofstack/core/plan"
	"github.com/JustinTurkaly/proofstack/core/run"
)

var reVar = regexp.MustCompile(`\\\{\\\{[^}]*\\\}\\\}`)

type httpStep struct {
	id     string
	method string
	path   *regexp.Regexp
}

// pathPattern turns a plan step's URL into a pattern for request paths:
// a leading {{base}} is dropped and every other {{var}} is one segment.
func pathPattern(raw string) *regexp.Regexp {
	raw = strings.TrimSpace(raw)
	if strings.HasPrefix(raw, "{{") {
		if i := strings.Index(raw, "}}"); i > 0 {
			raw = raw[i+2:]
		}
	} else if u, err := url.Parse(raw); err == nil && u.Host != "" {
		raw = u.Path // EscapedPath would turn {{var}} into %7B%7Bvar%7D%7D
	}
	if i := strings.IndexAny(raw, "?#"); i >= 0 {
		raw = raw[:i]
	}
	if !strings.HasPrefix(raw, "/") {
		raw = "/" + raw
	}
	re := reVar.ReplaceAllString(regexp.QuoteMeta(raw), `[^/]+`)
	return regexp.MustCompile("^" + re + "/?$")
}

// Match ties each recorded request to the plan step that sent it: by its
// Proofstack-Step header, else by method and path in plan order. It fills
// Request.Step and MatchedBy and returns a link for each matched step,
// pointing at file (relative to the test folder).
func Match(r *Replay, p *plan.Plan, file string) map[string]run.ReplayRef {
	var steps []httpStep
	ids := map[string]bool{}
	if p != nil {
		for _, sc := range p.Scenarios {
			for _, st := range sc.Steps {
				ids[st.ID] = true
				if st.Request != nil {
					steps = append(steps, httpStep{st.ID, strings.ToUpper(st.Request.Method), pathPattern(st.Request.URL)})
				}
			}
		}
	}
	taken := map[string]bool{}
	refs := map[string]run.ReplayRef{}
	link := func(req *Request, id, by string) {
		req.Step, req.MatchedBy, taken[id] = id, by, true
		refs[id] = run.ReplayRef{Service: r.Service, File: file, Seq: req.Seq, Stops: len(req.Stops)}
	}
	for i := range r.Requests {
		req := &r.Requests[i]
		if h := strings.TrimSpace(req.StepHeader); h != "" && ids[h] && !taken[h] {
			link(req, h, ByHeader)
		}
	}
	next := 0
	for i := range r.Requests {
		req := &r.Requests[i]
		if req.Step != "" {
			continue
		}
		for j := next; j < len(steps); j++ {
			s := steps[j]
			if taken[s.id] || s.method != strings.ToUpper(req.Method) || !s.path.MatchString(req.Path) {
				continue
			}
			link(req, s.id, ByPath)
			next = j + 1
			break
		}
	}
	return refs
}

// Link puts the replay links on the run's steps.
func Link(rep *run.Report, refs map[string]run.ReplayRef) {
	for i := range rep.Scenarios {
		for j := range rep.Scenarios[i].Steps {
			st := &rep.Scenarios[i].Steps[j]
			if ref, ok := refs[st.ID]; ok {
				ref := ref
				st.Replay = &ref
			}
		}
	}
}
