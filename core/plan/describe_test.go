package plan

import (
	"encoding/json"
	"testing"
)

func TestDescribeUI(t *testing.T) {
	for _, c := range []struct {
		ui   UI
		want string
	}{
		{UI{Action: "goto", URL: "{{base_url}}/form"}, "Open {{base_url}}/form"},
		{UI{Action: "click", Target: &UITarget{Role: "button", Name: "Save"}}, "Click the Save button"},
		{UI{Action: "fill", Target: &UITarget{Role: "textbox", Name: "Name"}, Value: "Ada"}, `Type "Ada" into the Name field`},
		{UI{Action: "select", Target: &UITarget{TestID: "size"}, Value: "Large"}, `Pick "Large" in the element with test id "size"`},
		{UI{Action: "press", Target: &UITarget{Text: "Reset"}, Value: "Enter"}, `Press Enter in the text "Reset"`},
		{UI{Action: "press", Value: "Tab"}, "Press Tab"},
		{UI{Action: "click", Target: &UITarget{Role: "heading"}}, "Click the heading"},
	} {
		if got := c.ui.Describe(); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.ui, got, c.want)
		}
	}
}

func TestDescribeElementCheck(t *testing.T) {
	for _, c := range []struct {
		e    Expect
		want string
	}{
		{Expect{Path: "h1", Op: "equals", Value: json.RawMessage(`"Order form"`)}, `h1 has the text "Order form"`},
		{Expect{Path: "h1", Op: "contains", Value: json.RawMessage(`"form"`), Not: true}, `h1 does not contain "form"`},
		{Expect{Path: "li", Op: "count", Value: json.RawMessage(`2`)}, "li appears 2 times"},
		{Expect{Path: "button", Op: "count", Value: json.RawMessage(`1`)}, "button appears once"},
		{Expect{Path: ".error", Op: "exists", Not: true}, ".error is not on the page"},
	} {
		if got := DescribeElementCheck(c.e); got != c.want {
			t.Errorf("%+v: got %q, want %q", c.e, got, c.want)
		}
	}
}
