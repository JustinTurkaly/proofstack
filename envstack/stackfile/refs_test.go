package stackfile

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnvNeededSkipsComments(t *testing.T) {
	p := filepath.Join(t.TempDir(), "envstack.yaml")
	body := "version: 1\nname: x\n# ${env.IN_COMMENT}\nservices:\n  api:\n    command: [sleep, \"1\"]\n    env:\n      A: ${env.NEED_A}  # was ${env.OLD}\n      B: ${env.HAS_DEFAULT:-x}\n"
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := (&File{Path: p}).EnvNeeded()
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[0] != "NEED_A" {
		t.Fatalf("EnvNeeded = %v, want [NEED_A]", got)
	}
}
