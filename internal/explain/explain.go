// Package explain is the shared shape of proofstack explain and envstack
// explain: every capability a CLI has, grouped by area, each with the
// command that uses it. Each CLI keeps its own list beside its dispatch,
// and its tests check that every command and MCP tool is on it, so the
// listing can't drift from what the CLI does.
package explain

import (
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Capability is one thing the CLI can do.
type Capability struct {
	// Command is the command that does it, without the tool's name, such
	// as "run" or "spec read". Several capabilities can share a command.
	Command string `json:"command"`
	// Usage is how to call it, starting with the tool's name.
	Usage string `json:"usage"`
	// About is what it does, in one line.
	About string `json:"about"`
	// MCPTool is the tool that serves the command over MCP, if any.
	MCPTool string `json:"mcp_tool,omitempty"`
}

// Area is a group of capabilities for one job.
type Area struct {
	Area         string       `json:"area"`
	About        string       `json:"about"`
	Capabilities []Capability `json:"capabilities"`
}

// Doc is what explain prints.
type Doc struct {
	Tool  string `json:"tool"`
	About string `json:"about"`
	Topic string `json:"topic,omitempty"`
	Count int    `json:"count"`
	Areas []Area `json:"areas"`
	// More says where the detail is: help, guide, a command's --help.
	More []string `json:"more"`
}

// WithTools fills each capability's MCPTool from tools, which maps a
// command (words joined by spaces) to the MCP tool that serves it.
func WithTools(areas []Area, tools map[string]string) []Area {
	out := make([]Area, len(areas))
	for i, ar := range areas {
		ar.Capabilities = append([]Capability(nil), ar.Capabilities...)
		for j := range ar.Capabilities {
			ar.Capabilities[j].MCPTool = tools[ar.Capabilities[j].Command]
		}
		out[i] = ar
	}
	return out
}

// Filter keeps what matches topic, case ignored, where a match starts at
// a word ("lock" finds lock check, not a requires block): a whole area
// when its name or about matches, otherwise the capabilities whose
// command, usage or about match. An empty topic keeps everything.
func Filter(areas []Area, topic string) []Area {
	t := strings.TrimSpace(topic)
	if t == "" {
		return areas
	}
	re := regexp.MustCompile(`(?i)(^|[^\pL\pN])` + regexp.QuoteMeta(t))
	match := func(s string) bool { return re.MatchString(s) }
	var out []Area
	for _, ar := range areas {
		if match(ar.Area + " " + ar.About) {
			out = append(out, ar)
			continue
		}
		var keep []Capability
		for _, c := range ar.Capabilities {
			if match(c.Command + " " + c.Usage + " " + c.About) {
				keep = append(keep, c)
			}
		}
		if len(keep) > 0 {
			ar.Capabilities = keep
			out = append(out, ar)
		}
	}
	return out
}

// Count is the number of capabilities in areas.
func Count(areas []Area) int {
	n := 0
	for _, ar := range areas {
		n += len(ar.Capabilities)
	}
	return n
}

// Write prints d for a person: each area, then each capability's usage
// with what it does under it.
func Write(w io.Writer, d Doc) {
	fmt.Fprintf(w, "%s: %s\n", d.Tool, d.About)
	if d.Topic != "" {
		fmt.Fprintf(w, "Matching %q: %d of them.\n", d.Topic, d.Count)
	} else {
		fmt.Fprintf(w, "%d things it can do, by area.\n", d.Count)
	}
	for _, ar := range d.Areas {
		fmt.Fprintf(w, "\n%s: %s\n", ar.Area, ar.About)
		for _, c := range ar.Capabilities {
			fmt.Fprintf(w, "  %s\n      %s\n", c.Usage, c.About)
		}
	}
	if len(d.More) > 0 {
		fmt.Fprintln(w)
		for _, m := range d.More {
			fmt.Fprintln(w, m)
		}
	}
}
