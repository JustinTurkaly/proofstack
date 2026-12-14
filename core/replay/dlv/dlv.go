// Package dlv is a small client for Delve's headless JSON-RPC API (v2): only
// the calls execution replay needs. It mirrors the few Delve types it uses,
// so Proofstack takes no dependency on Delve's Go packages.
package dlv

import (
	"errors"
	"fmt"
	"net"
	"net/rpc"
	"net/rpc/jsonrpc"
	"time"
)

// Client is one connection to a headless Delve server.
type Client struct {
	rpc *rpc.Client
}

// Dial connects to a headless Delve server started with --api-version=2.
func Dial(addr string, timeout time.Duration) (*Client, error) {
	conn, err := net.DialTimeout("tcp", addr, timeout)
	if err != nil {
		return nil, err
	}
	return &Client{rpc: jsonrpc.NewClient(conn)}, nil
}

// Close closes the connection without detaching, so the headless server and
// the program it runs keep going for the next client.
func (c *Client) Close() error { return c.rpc.Close() }

func (c *Client) call(method string, in, out any) error {
	return c.rpc.Call("RPCServer."+method, in, out)
}

// Function is a function's name as Delve reports it.
type Function struct {
	Name string `json:"name"`
}

// Breakpoint is the part of Delve's breakpoint the recorder sets and reads.
type Breakpoint struct {
	ID           int    `json:"id"`
	Name         string `json:"name"`
	File         string `json:"file,omitempty"`
	Line         int    `json:"line,omitempty"`
	FunctionName string `json:"functionName,omitempty"`
	Cond         string
	Disabled     bool `json:"disabled"`
}

// Thread is where a thread stopped.
type Thread struct {
	ID          int         `json:"id"`
	File        string      `json:"file"`
	Line        int         `json:"line"`
	Function    *Function   `json:"function,omitempty"`
	GoroutineID int64       `json:"goroutineID"`
	Breakpoint  *Breakpoint `json:"breakPoint,omitempty"`
}

// Goroutine is a goroutine's id.
type Goroutine struct {
	ID int64 `json:"id"`
}

// State is the debugger's state after a command.
type State struct {
	Running bool
	// NextInProgress is set when a step was interrupted and is still pending.
	NextInProgress    bool
	CurrentThread     *Thread    `json:"currentThread,omitempty"`
	SelectedGoroutine *Goroutine `json:"currentGoroutine,omitempty"`
	Exited            bool       `json:"exited"`
	ExitStatus        int        `json:"exitStatus"`
	Err               error      `json:"-"`
}

// Location is a frame's place in the code.
type Location struct {
	File     string    `json:"file"`
	Line     int       `json:"line"`
	Function *Function `json:"function,omitempty"`
}

// Frame is one stack frame.
type Frame struct {
	Location
	Err string
}

// LoadConfig says how much of a value Delve loads.
type LoadConfig struct {
	FollowPointers     bool
	MaxVariableRecurse int
	MaxStringLen       int
	MaxArrayValues     int
	MaxStructFields    int
}

// Kinds of Variable, as reflect.Kind numbers them.
const (
	KindBool          = 1
	KindInt           = 2
	KindUint8         = 8
	KindUint64        = 11
	KindUintptr       = 12
	KindFloat32       = 13
	KindComplex128    = 16
	KindArray         = 17
	KindChan          = 18
	KindFunc          = 19
	KindInterface     = 20
	KindMap           = 21
	KindPointer       = 22
	KindSlice         = 23
	KindString        = 24
	KindStruct        = 25
	KindUnsafePointer = 26
)

// Variable is a value as Delve loaded it.
type Variable struct {
	Name       string     `json:"name"`
	Type       string     `json:"type"`
	Kind       int        `json:"kind"`
	Value      string     `json:"value"`
	Len        int64      `json:"len"`
	Children   []Variable `json:"children"`
	Base       uint64     `json:"base"`
	Unreadable string     `json:"unreadable"`
	Flags      uint16     `json:"flags"`
}

// Scope is the goroutine and frame an expression is read in.
type Scope struct {
	GoroutineID int64
	Frame       int
}

// State asks for the current state without waiting for the program to stop.
func (c *Client) State() (*State, error) {
	var out struct{ State *State }
	err := c.call("State", struct{ NonBlocking bool }{true}, &out)
	return out.State, err
}

func (c *Client) command(name string, goroutine int64) (*State, error) {
	in := struct {
		Name        string `json:"name"`
		GoroutineID int64  `json:"goroutineID,omitempty"`
	}{name, goroutine}
	var out struct{ State State }
	if err := c.call("Command", in, &out); err != nil {
		return nil, err
	}
	return &out.State, nil
}

// Continue runs until a breakpoint, the end of a pending step, or exit.
func (c *Client) Continue() (*State, error) { return c.command("continue", 0) }

// Step goes to the next line, into calls.
func (c *Client) Step() (*State, error) { return c.command("step", 0) }

// StepOut runs until the current function returns.
func (c *Client) StepOut() (*State, error) { return c.command("stepOut", 0) }

// Halt stops a running program. It can be sent while another call waits.
func (c *Client) Halt() (*State, error) { return c.command("halt", 0) }

// SwitchGoroutine selects a goroutine for the next step.
func (c *Client) SwitchGoroutine(id int64) (*State, error) {
	return c.command("switchGoroutine", id)
}

// CancelNext drops a step that another goroutine's stop interrupted.
func (c *Client) CancelNext() error {
	return c.call("CancelNext", struct{}{}, &struct{}{})
}

// ListFunctions lists functions whose names match a regular expression.
func (c *Client) ListFunctions(filter string) ([]string, error) {
	var out struct{ Funcs []string }
	err := c.call("ListFunctions", struct {
		Filter      string
		FollowCalls int
	}{filter, 0}, &out)
	return out.Funcs, err
}

// CreateBreakpoint sets a breakpoint.
func (c *Client) CreateBreakpoint(bp Breakpoint) (*Breakpoint, error) {
	var out struct{ Breakpoint Breakpoint }
	err := c.call("CreateBreakpoint", struct{ Breakpoint Breakpoint }{bp}, &out)
	return &out.Breakpoint, err
}

// AmendBreakpoint changes a breakpoint's condition or whether it is disabled.
func (c *Client) AmendBreakpoint(bp Breakpoint) error {
	return c.call("AmendBreakpoint", struct{ Breakpoint Breakpoint }{bp}, &struct{}{})
}

// ListBreakpoints lists the user's breakpoints.
func (c *Client) ListBreakpoints() ([]Breakpoint, error) {
	var out struct{ Breakpoints []Breakpoint }
	err := c.call("ListBreakpoints", struct{ All bool }{false}, &out)
	return out.Breakpoints, err
}

// ClearBreakpoint removes a breakpoint by id.
func (c *Client) ClearBreakpoint(id int) error {
	return c.call("ClearBreakpoint", struct {
		Id   int
		Name string
	}{id, ""}, &struct{ Breakpoint *Breakpoint }{})
}

// Stacktrace reads up to depth frames of a goroutine's stack.
func (c *Client) Stacktrace(goroutine int64, depth int) ([]Frame, error) {
	var out struct{ Locations []Frame }
	err := c.call("Stacktrace", struct {
		Id    int64
		Depth int
	}{goroutine, depth}, &out)
	return out.Locations, err
}

// Locals lists the local variables in scope.
func (c *Client) Locals(s Scope, cfg LoadConfig) ([]Variable, error) {
	var out struct{ Variables []Variable }
	err := c.call("ListLocalVars", struct {
		Scope Scope
		Cfg   LoadConfig
	}{s, cfg}, &out)
	return out.Variables, err
}

// Args lists the function's arguments.
func (c *Client) Args(s Scope, cfg LoadConfig) ([]Variable, error) {
	var out struct{ Args []Variable }
	err := c.call("ListFunctionArgs", struct {
		Scope Scope
		Cfg   LoadConfig
	}{s, cfg}, &out)
	return out.Args, err
}

// Eval reads an expression in a scope.
func (c *Client) Eval(s Scope, expr string, cfg LoadConfig) (*Variable, error) {
	var out struct{ Variable *Variable }
	err := c.call("Eval", struct {
		Scope Scope
		Expr  string
		Cfg   *LoadConfig
	}{s, expr, &cfg}, &out)
	if err == nil && out.Variable == nil {
		err = errors.New("no value")
	}
	return out.Variable, err
}

// FuncName is a thread's function name, or "" when Delve doesn't know it.
func (t *Thread) FuncName() string {
	if t == nil || t.Function == nil {
		return ""
	}
	return t.Function.Name
}

// String is for error messages.
func (s *State) String() string {
	if s == nil || s.CurrentThread == nil {
		return "no thread"
	}
	return fmt.Sprintf("%s:%d (goroutine %d)", s.CurrentThread.File, s.CurrentThread.Line, s.CurrentThread.GoroutineID)
}
