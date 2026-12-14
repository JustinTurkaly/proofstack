package compose

import (
	"reflect"
	"testing"
)

func TestImageIDs(t *testing.T) {
	got := imageIDs([]string{"db", "pulsar", "cache"}, []byte("sha256:aaa\nsha256:bbb\n\n"))
	want := map[string]string{"db": "sha256:aaa", "pulsar": "sha256:bbb"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("imageIDs = %v, want %v", got, want)
	}
}

func TestParsePsKeepsImage(t *testing.T) {
	m, err := parsePs([]byte(`{"Service":"db","State":"running","ID":"c1","Image":"postgres:16"}`))
	if err != nil {
		t.Fatal(err)
	}
	if c := m["db"]; c == nil || c.ID != "c1" || c.Image != "postgres:16" {
		t.Errorf("container = %+v", c)
	}
}
