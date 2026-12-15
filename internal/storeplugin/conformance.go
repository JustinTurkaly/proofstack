package storeplugin

import (
	"context"
	"errors"
	"fmt"
	"os/exec"
	"reflect"
	"strings"
	"time"
)

// Case is one conformance check and how it went.
type Case struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"` // passed, failed or skipped
	Message string `json:"message,omitempty"`
}

// Conformance runs the suite every store passes against the plugin called
// name, pointed at url and path. It clears what the store holds at path.
// A plugin that can't describe itself fails the first case and the rest
// are skipped.
func Conformance(ctx context.Context, name, url, path string) []Case {
	var out []Case
	add := func(id, nm string, err error, skip string) {
		c := Case{ID: id, Name: nm, Status: "passed"}
		switch {
		case skip != "":
			c.Status, c.Message = "skipped", skip
		case err != nil:
			c.Status, c.Message = "failed", err.Error()
		}
		out = append(out, c)
	}
	p, err := Find(ctx, name)
	add("SP-1", "describe answers with protocol 1, its kind and the actions it offers", err, "")
	if err != nil {
		for _, c := range suite {
			add(c.id, c.name, nil, "describe failed")
		}
		return out
	}
	req := Request{URL: url, Path: path}
	for _, c := range suite {
		if missing := missingActions(p, c.needs); missing != "" {
			add(c.id, c.name, nil, "the plugin doesn't offer "+missing)
			continue
		}
		add(c.id, c.name, c.run(ctx, p, req), "")
	}
	return out
}

type check struct {
	id, name string
	needs    []string
	run      func(ctx context.Context, p *Plugin, req Request) error
}

var suite = []check{
	{"SP-2", "schema answers with the store's fields", []string{"schema"}, func(ctx context.Context, p *Plugin, req Request) error {
		_, err := p.Schema(ctx, req)
		return err
	}},
	{"SP-3", "clear leaves nothing to read", []string{"clear", "read"}, func(ctx context.Context, p *Plugin, req Request) error {
		return clearedEmpty(ctx, p, req)
	}},
	{"SP-4", "insert returns the sample record as the store kept it", []string{"insert"}, func(ctx context.Context, p *Plugin, req Request) error {
		req.Record = p.Desc.Sample
		kept, err := p.Insert(ctx, req)
		if err != nil {
			return err
		}
		return holds(kept, p.Desc.Sample, "the record insert returned")
	}},
	{"SP-5", "read finds the record insert wrote", []string{"insert", "read"}, func(ctx context.Context, p *Plugin, req Request) error {
		recs, err := p.Read(ctx, req)
		if err != nil {
			return err
		}
		for _, r := range recs {
			if holds(r, p.Desc.Sample, "") == nil {
				return nil
			}
		}
		return fmt.Errorf("read returned %d records and none holds the sample", len(recs))
	}},
	{"SP-6", "an action the plugin doesn't know fails", nil, func(ctx context.Context, p *Plugin, req Request) error {
		ctx, cancel := context.WithTimeout(ctx, callTimeout)
		defer cancel()
		c := exec.CommandContext(ctx, p.Path, "no-such-action")
		c.Stdin = strings.NewReader("{}")
		c.WaitDelay = time.Second
		var exit *exec.ExitError
		if err := c.Run(); ctx.Err() != nil {
			return fmt.Errorf("didn't answer within %s", callTimeout)
		} else if errors.As(err, &exit) {
			return nil
		} else if err != nil {
			return err
		}
		return errors.New("exited 0 for an action it doesn't know; exit non-zero")
	}},
	{"SP-7", "clear removes what insert wrote", []string{"insert", "clear", "read"}, func(ctx context.Context, p *Plugin, req Request) error {
		return clearedEmpty(ctx, p, req)
	}},
}

func clearedEmpty(ctx context.Context, p *Plugin, req Request) error {
	if err := p.Clear(ctx, req); err != nil {
		return err
	}
	recs, err := p.Read(ctx, req)
	if err != nil {
		return err
	}
	if len(recs) != 0 {
		return fmt.Errorf("read returned %d records after clear", len(recs))
	}
	return nil
}

// holds says whether got has every field of want, with equal values.
func holds(got, want map[string]any, what string) error {
	for k, v := range want {
		g, ok := got[k]
		if !ok {
			return fmt.Errorf("%s has no field %q", what, k)
		}
		if !reflect.DeepEqual(g, v) {
			return fmt.Errorf("%s has %s = %v, not %v", what, k, g, v)
		}
	}
	return nil
}

func missingActions(p *Plugin, needs []string) string {
	var miss []string
	for _, a := range needs {
		if !p.Offers(a) {
			miss = append(miss, a)
		}
	}
	return strings.Join(miss, " or ")
}
