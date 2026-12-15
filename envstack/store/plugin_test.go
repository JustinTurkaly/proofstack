package store

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestPluginStore(t *testing.T) {
	bin := t.TempDir()
	b, err := exec.Command("go", "build", "-o", filepath.Join(bin, "envstack-store-jsonfile"), "../../examples/store-plugins/envstack-store-jsonfile").CombinedOutput()
	if err != nil {
		t.Fatalf("building the sample plugin: %v\n%s", err, b)
	}
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	ctx := context.Background()
	comps := []Component{{Name: "docs", Dep: true, Mode: "real", URL: "jsonfile://" + t.TempDir()}}
	infos, err := List(ctx, comps)
	if err != nil || len(infos) != 1 || infos[0].Kind != "jsonfile" {
		t.Fatalf("List: %v %+v", err, infos)
	}
	s, err := Open(ctx, comps, "docs.customers")
	if err != nil {
		t.Fatal(err)
	}
	kept, err := s.Insert(ctx, Record{"name": "Acme"})
	if err != nil || kept["id"] != "1" {
		t.Fatalf("Insert: %v %v", err, kept)
	}
	sc, err := s.Schema(ctx)
	if err != nil || sc.Store != "customers" || len(sc.Fields) != 3 {
		t.Fatalf("Schema: %v %+v", err, sc)
	}
	_, err = s.Insert(ctx, Record{"plan": "pro"})
	var no *RefusedError
	if !errors.As(err, &no) || no.Field != "name" {
		t.Fatalf("refused insert: %v", err)
	}
	if err := s.Clear(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := Open(ctx, []Component{{Name: "x", Dep: true, URL: "nosuch://h"}}, "x"); err == nil {
		t.Fatal("a scheme with no plugin opened")
	}
}
