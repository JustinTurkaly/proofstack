package main

import (
	"reflect"
	"testing"

	"github.com/JustinTurkaly/proofstack/envstack/health"
	"github.com/JustinTurkaly/proofstack/envstack/stackfile"
)

func TestShapeKey(t *testing.T) {
	a := &stackfile.Environment{Parts: []*stackfile.Choice{{Name: "api", Mode: "real"}, {Name: "prices", Mode: "mock"}}, Surfaces: []string{"api"}}
	b := &stackfile.Environment{Parts: []*stackfile.Choice{{Name: "api", Mode: "real"}, {Name: "prices", Mode: "real"}}, Surfaces: []string{"api"}}
	c := &stackfile.Environment{Source: "another", Dataset: "five", Parts: a.Parts, Surfaces: a.Surfaces}
	if shapeKey(a) == shapeKey(b) {
		t.Error("a mode change didn't change the shape")
	}
	if shapeKey(a) != shapeKey(c) {
		t.Error("the source or dataset changed the shape; only parts, modes and surfaces should")
	}
}

func TestFailing(t *testing.T) {
	r := &health.Report{
		Dependencies: []*health.Part{{Name: "db", State: health.Healthy}},
		Services:     []*health.Part{{Name: "prices", State: health.Failed}, {Name: "api", State: health.NotStarted}, {Name: "stub", State: health.Stubbed}},
		Surfaces:     []*health.Surface{{Name: "api", State: "not_checked"}},
	}
	if got := failing(r); !reflect.DeepEqual(got, []string{"prices (failed)"}) {
		t.Errorf("failing = %v", got)
	}
	r.Services[0].State = health.Healthy
	if got := failing(r); !reflect.DeepEqual(got, []string{"api (not_started)", "surface api (not_checked)"}) {
		t.Errorf("with nothing failed, failing = %v", got)
	}
	if failing(nil) != nil {
		t.Error("no report, nothing failing")
	}
}
