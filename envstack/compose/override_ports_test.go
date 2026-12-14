package compose

import (
	"strings"
	"testing"
)

func TestOverridePorts(t *testing.T) {
	b, err := Override(OverrideSpec{Ports: map[string][]string{"cache": {"127.0.0.1::6379"}}})
	if err != nil {
		t.Fatal(err)
	}
	got := string(b)
	for _, want := range []string{"ports: !override", "- 127.0.0.1::6379", "cache:"} {
		if !strings.Contains(got, want) {
			t.Errorf("override lacks %q:\n%s", want, got)
		}
	}
}
