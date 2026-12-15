// Package storeplugin runs a data store that Envstack and Proofstack don't
// ship: an executable on PATH named envstack-store-NAME that speaks JSON on
// stdin and stdout, like Proofstack's test format plugins. Envstack inserts,
// clears and describes through it, and a Proofstack data step reads through
// it. docs/store-plugins.md is the protocol.
package storeplugin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"
)

// Protocol is the version of the protocol this build speaks.
const Protocol = 1

// Prefix starts every store plugin's file name.
const Prefix = "envstack-store-"

// Actions are what a plugin may offer besides describe, which every
// plugin answers.
var Actions = []string{"insert", "read", "clear", "schema"}

// callTimeout bounds one call, so a stuck plugin can't hang a run.
const callTimeout = 30 * time.Second

var reName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// ErrNotFound means no plugin by that name is on PATH.
var ErrNotFound = errors.New("no store plugin by that name on PATH")

// Reserved are names a plugin can't take: stores Envstack and Proofstack
// reach another way.
var Reserved = []string{"postgres", "postgresql", "sql", "http", "https"}

// Valid says whether name can name a store plugin.
func Valid(name string) bool { return reName.MatchString(name) && !slices.Contains(Reserved, name) }

// Description is the answer to describe.
type Description struct {
	Protocol int      `json:"protocol"`
	Kind     string   `json:"kind"`
	Actions  []string `json:"actions"`
	// Sample is a record the store accepts, which conformance inserts.
	Sample map[string]any `json:"sample,omitempty"`
}

// Request is what every action but describe gets on stdin.
type Request struct {
	Protocol int            `json:"protocol"`
	URL      string         `json:"url"`
	Path     string         `json:"path,omitempty"`
	Key      string         `json:"key,omitempty"`
	Record   map[string]any `json:"record,omitempty"`
}

// Plugin is one store plugin found on PATH.
type Plugin struct {
	Name string
	Path string
	Desc Description
}

// Find looks a plugin up on PATH and asks it to describe itself.
func Find(ctx context.Context, name string) (*Plugin, error) {
	if !Valid(name) {
		return nil, fmt.Errorf("%q: %w", name, ErrNotFound)
	}
	path, err := exec.LookPath(Prefix + name)
	if err != nil {
		return nil, fmt.Errorf("%s%s: %w", Prefix, name, ErrNotFound)
	}
	return Load(ctx, name, path)
}

// Load asks the plugin at path to describe itself and checks the answer.
func Load(ctx context.Context, name, path string) (*Plugin, error) {
	p := &Plugin{Name: name, Path: path}
	var d struct {
		Protocol *int           `json:"protocol"`
		Kind     *string        `json:"kind"`
		Actions  []string       `json:"actions"`
		Sample   map[string]any `json:"sample,omitempty"`
	}
	if err := p.call(ctx, "describe", nil, &d); err != nil {
		return nil, err
	}
	switch {
	case d.Protocol == nil:
		return nil, p.mismatch("describe", `"protocol" is missing`)
	case *d.Protocol != Protocol:
		return nil, p.mismatch("describe", fmt.Sprintf("speaks protocol %d; this build speaks %d", *d.Protocol, Protocol))
	case d.Kind == nil:
		return nil, p.mismatch("describe", `"kind" is missing`)
	case *d.Kind != name:
		return nil, p.mismatch("describe", fmt.Sprintf("says its kind is %q, not %q", *d.Kind, name))
	}
	for _, a := range d.Actions {
		if !slices.Contains(Actions, a) {
			return nil, p.mismatch("describe", fmt.Sprintf("offers %q, which is not an action (use %s)", a, strings.Join(Actions, ", ")))
		}
	}
	if slices.Contains(d.Actions, "insert") && len(d.Sample) == 0 {
		return nil, p.mismatch("describe", `offers insert but gives no "sample" record`)
	}
	p.Desc = Description{Protocol: *d.Protocol, Kind: *d.Kind, Actions: d.Actions, Sample: d.Sample}
	return p, nil
}

// Offers says whether the plugin offers action.
func (p *Plugin) Offers(action string) bool { return slices.Contains(p.Desc.Actions, action) }

// Insert writes req.Record and returns it as the store kept it.
func (p *Plugin) Insert(ctx context.Context, req Request) (map[string]any, error) {
	var out struct {
		Record map[string]any `json:"record"`
	}
	if err := p.act(ctx, "insert", req, &out); err != nil {
		return nil, err
	}
	if out.Record == nil {
		return nil, p.mismatch("insert", `"record" is missing`)
	}
	return out.Record, nil
}

// Read returns the records at req.Path, or the one with req.Key.
func (p *Plugin) Read(ctx context.Context, req Request) ([]map[string]any, error) {
	var out struct {
		Records *[]map[string]any `json:"records"`
	}
	if err := p.act(ctx, "read", req, &out); err != nil {
		return nil, err
	}
	if out.Records == nil {
		return nil, p.mismatch("read", `"records" is missing`)
	}
	return *out.Records, nil
}

// Clear removes what the store manages at req.Path.
func (p *Plugin) Clear(ctx context.Context, req Request) error {
	return p.act(ctx, "clear", req, &struct{}{})
}

// Schema returns the store's schema, as Envstack's data schema prints it.
func (p *Plugin) Schema(ctx context.Context, req Request) (*Schema, error) {
	var out struct {
		Schema *Schema `json:"schema"`
	}
	if err := p.act(ctx, "schema", req, &out); err != nil {
		return nil, err
	}
	if out.Schema == nil {
		return nil, p.mismatch("schema", `"schema" is missing`)
	}
	if out.Schema.Fields == nil {
		return nil, p.mismatch("schema", `"schema.fields" is missing`)
	}
	return out.Schema, nil
}

// Schema is a store's shape. It matches Envstack's store.Schema field for
// field, so either reads the other's JSON.
type Schema struct {
	Store  string   `json:"store"`
	Kind   string   `json:"kind"`
	Key    []string `json:"key"`
	Fields []struct {
		Name     string   `json:"name"`
		Type     string   `json:"type"`
		Nullable bool     `json:"nullable"`
		Default  string   `json:"default,omitempty"`
		Enum     []string `json:"enum,omitempty"`
		Check    string   `json:"check,omitempty"`
	} `json:"fields"`
	References []struct {
		Fields []string `json:"fields"`
		Store  string   `json:"store"`
		To     []string `json:"to"`
	} `json:"references"`
	Checks []struct {
		Fields []string `json:"fields"`
		Check  string   `json:"check"`
	} `json:"checks,omitempty"`
	Note string `json:"note,omitempty"`
}

func (p *Plugin) act(ctx context.Context, action string, req Request, out any) error {
	if !p.Offers(action) {
		return &UnsupportedError{Plugin: p.Name, Action: action}
	}
	req.Protocol = Protocol
	return redact(p.call(ctx, action, req, out), req.URL)
}

// redact takes the address's password, and the whole address, out of a
// plugin's error, since a plugin may echo what it was sent.
func redact(err error, addr string) error {
	if err == nil || addr == "" {
		return err
	}
	var secrets []string
	if u, perr := url.Parse(addr); perr == nil && u.User != nil {
		if pw, ok := u.User.Password(); ok && pw != "" {
			secrets = append(secrets, addr, pw)
		}
	}
	if len(secrets) == 0 {
		return err
	}
	hide := func(s string) string {
		for _, x := range secrets {
			s = strings.ReplaceAll(s, x, "***")
		}
		return s
	}
	var e *Error
	var no *RefusedError
	switch {
	case errors.As(err, &e):
		c := *e
		c.Message, c.Stderr = hide(c.Message), hide(c.Stderr)
		return &c
	case errors.As(err, &no):
		c := *no
		c.Message = hide(c.Message)
		return &c
	}
	return errors.New(hide(err.Error()))
}

// Error is a plugin that failed or answered with JSON that doesn't match
// the protocol.
type Error struct {
	Plugin  string
	Action  string
	Message string
	Stderr  string
}

func (e *Error) Error() string {
	msg := fmt.Sprintf("store plugin %s%s %s: %s", Prefix, e.Plugin, e.Action, e.Message)
	if e.Stderr != "" {
		msg += ": " + e.Stderr
	}
	return msg
}

// RefusedError is the store's own no, such as a record it won't take.
type RefusedError struct {
	Plugin, Action, Message, Field string
}

func (e *RefusedError) Error() string {
	return fmt.Sprintf("store plugin %s%s %s: %s", Prefix, e.Plugin, e.Action, e.Message)
}

// UnsupportedError is an action the plugin doesn't offer.
type UnsupportedError struct{ Plugin, Action string }

func (e *UnsupportedError) Error() string {
	return fmt.Sprintf("store plugin %s%s doesn't offer %s", Prefix, e.Plugin, e.Action)
}

func (p *Plugin) mismatch(action, msg string) error {
	return &Error{Plugin: p.Name, Action: action, Message: "answered with JSON that doesn't match the protocol: " + msg}
}

// call runs one action. A plugin that says no exits 1 with
// {"error": {"message", "field"}} on stdout; any other failure is an Error.
func (p *Plugin) call(ctx context.Context, action string, in, out any) error {
	ctx, cancel := context.WithTimeout(ctx, callTimeout)
	defer cancel()
	c := exec.CommandContext(ctx, p.Path, action)
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		c.Stdin = bytes.NewReader(b)
	}
	// A plugin's own children may hold its pipes open past the kill; stop
	// waiting for them soon after.
	c.WaitDelay = time.Second
	var stdout, stderr bytes.Buffer
	c.Stdout, c.Stderr = &stdout, &stderr
	runErr := c.Run()
	tail := lastLines(stderr.String(), 5)
	if runErr != nil && ctx.Err() == context.DeadlineExceeded {
		return &Error{Plugin: p.Name, Action: action, Message: fmt.Sprintf("didn't answer within %s", callTimeout), Stderr: tail}
	}
	if runErr != nil {
		var exit *exec.ExitError
		if errors.As(runErr, &exit) && exit.ExitCode() == 1 {
			var no struct {
				Error *struct {
					Message string `json:"message"`
					Field   string `json:"field,omitempty"`
				} `json:"error"`
			}
			if json.Unmarshal(stdout.Bytes(), &no) == nil && no.Error != nil && no.Error.Message != "" {
				return &RefusedError{Plugin: p.Name, Action: action, Message: no.Error.Message, Field: no.Error.Field}
			}
		}
		return &Error{Plugin: p.Name, Action: action, Message: runErr.Error(), Stderr: tail}
	}
	dec := json.NewDecoder(&stdout)
	dec.DisallowUnknownFields()
	if err := dec.Decode(out); err != nil {
		return &Error{Plugin: p.Name, Action: action, Message: "answered with JSON that doesn't match the protocol: " + err.Error(), Stderr: tail}
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return &Error{Plugin: p.Name, Action: action, Message: "answered with more than one JSON document", Stderr: tail}
	}
	return nil
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.Join(lines, "\n")
}
