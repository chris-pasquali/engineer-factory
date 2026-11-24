package cursorcli_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/chris-pasquali/engineer-factory/adapters/cursor-cli"
)

func TestEstimatedCostAndEdit(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "hello.go"), []byte("package hello\nfunc Hello() string { return \"hello\" }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := cursorcli.Run(context.Background(), cursorcli.Spec{TaskID: "t", RunID: "r", Workdir: dir, Instructions: "fix", Simulate: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Usage) != 1 || res.Usage[0].CostSource != "estimated" {
		t.Fatalf("%+v", res.Usage)
	}
	b, _ := os.ReadFile(filepath.Join(dir, "hello.go"))
	if string(b) == "" || !contains(string(b), "hello, factory") {
		t.Fatalf("edit missing: %s", b)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (s == sub || len(sub) == 0 || (func() bool { return stringIndex(s, sub) >= 0 })())
}

func stringIndex(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
