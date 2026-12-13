package plan

import (
	"encoding/json"
	"fmt"
	"strings"
)

// roleNouns are the words a person uses for an element's ARIA role.
var roleNouns = map[string]string{
	"textbox":      "field",
	"searchbox":    "search field",
	"combobox":     "drop-down",
	"listbox":      "list",
	"spinbutton":   "number field",
	"radio":        "option",
	"menuitem":     "menu item",
	"gridcell":     "cell",
	"columnheader": "column header",
}

// Describe says which element a target finds, the way a person would point
// at it: "the Save button", "the text "Reset"", "the element with test id
// "size"".
func (t *UITarget) Describe() string {
	switch {
	case t == nil:
		return "the page"
	case t.Role != "":
		noun := t.Role
		if n, ok := roleNouns[t.Role]; ok {
			noun = n
		}
		if t.Name == "" {
			return "the " + noun
		}
		return fmt.Sprintf("the %s %s", t.Name, noun)
	case t.Text != "":
		return fmt.Sprintf("the text %q", t.Text)
	case t.TestID != "":
		return fmt.Sprintf("the element with test id %q", t.TestID)
	}
	return "the page"
}

// Describe says what a browser action does, such as "Click the Save button".
func (u *UI) Describe() string {
	switch u.Action {
	case "goto":
		return "Open " + u.URL
	case "click":
		return "Click " + u.Target.Describe()
	case "fill":
		return fmt.Sprintf("Type %q into %s", u.Value, u.Target.Describe())
	case "select":
		return fmt.Sprintf("Pick %q in %s", u.Value, u.Target.Describe())
	case "press":
		if u.Target == nil {
			return "Press " + u.Value
		}
		return fmt.Sprintf("Press %s in %s", u.Value, u.Target.Describe())
	}
	return strings.TrimSpace(u.Action + " " + u.Target.Describe())
}

// DescribeElementCheck says what an element check looks for, such as
// `h1 has the text "Order form"` or "li.item appears 2 times".
func DescribeElementCheck(e Expect) string {
	var v string
	if len(e.Value) > 0 {
		var s string
		if json.Unmarshal(e.Value, &s) == nil {
			v = fmt.Sprintf("%q", s)
		} else {
			v = string(e.Value)
		}
	}
	times := v + " times"
	if v == "1" {
		times = "once"
	}
	say := func(yes, no string) string {
		if e.Not {
			return e.Path + " " + no
		}
		return e.Path + " " + yes
	}
	switch e.Op {
	case "exists":
		return say("is on the page", "is not on the page")
	case "equals":
		return say("has the text "+v, "does not have the text "+v)
	case "contains":
		return say("contains "+v, "does not contain "+v)
	case "count":
		return say("appears "+times, "does not appear "+times)
	}
	return say(e.Op+" "+v, "not "+e.Op+" "+v)
}
