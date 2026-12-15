package replay

import (
	"net/url"
	"regexp"
	"sort"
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

// Recorded is one service's replay with the file it is saved to, relative
// to the test folder.
type Recorded struct {
	File   string
	Replay *Replay
}

// Label says what a request or message was, for a chain's hop.
func (q *Request) Label() string {
	if q.Kind == KindMessage {
		if q.Topic != "" {
			return "message on " + q.Topic
		}
		return "message to " + shortFunc(q.Entry)
	}
	return q.Method + " " + q.Path
}

func (q *Request) kind() string {
	if q.Kind == "" {
		return KindHTTP
	}
	return q.Kind
}

// Chains links each step that has a replay to every hop of the same request
// across the run's recordings: the requests and messages that carry the
// same trace ID, in the order they started. Only this run's recordings are
// looked at, so a trace ID never links two runs. A step whose request has
// no trace ID, or whose trace reached no other hop, gets no chain.
func Chains(rep *run.Report, recs []Recorded) {
	if rep == nil {
		return
	}
	type hop struct {
		svc  string
		file string
		req  *Request
	}
	byTrace := map[string][]hop{}
	for _, rc := range recs {
		for i := range rc.Replay.Requests {
			q := &rc.Replay.Requests[i]
			if q.TraceID != "" {
				byTrace[q.TraceID] = append(byTrace[q.TraceID], hop{rc.Replay.Service, rc.File, q})
			}
		}
	}
	for _, hops := range byTrace {
		sort.SliceStable(hops, func(i, j int) bool { return hops[i].req.StartedAt.Before(hops[j].req.StartedAt) })
	}
	for i := range rep.Scenarios {
		for j := range rep.Scenarios[i].Steps {
			ref := rep.Scenarios[i].Steps[j].Replay
			if ref == nil {
				continue
			}
			var trace string
			for _, rc := range recs {
				if rc.File == ref.File {
					if q := rc.Replay.Find(ref.Seq); q != nil {
						trace = q.TraceID
					}
				}
			}
			hops := byTrace[trace]
			if trace == "" || len(hops) < 2 {
				continue
			}
			ref.TraceID, ref.Chain = trace, nil
			for _, h := range hops {
				ref.Chain = append(ref.Chain, run.ChainHop{Service: h.svc, File: h.file, Seq: h.req.Seq,
					Kind: h.req.kind(), Label: h.req.Label(), Stops: len(h.req.Stops)})
			}
		}
	}
}
