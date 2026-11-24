package exitbar

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExitBarOffline(t *testing.T) {
	root := filepath.Join("..", "..")
	results := Run(root)
	if len(results) == 0 {
		t.Fatal("no results")
	}
	for _, r := range results {
		if !r.OK {
			t.Fatalf("%s %s: %s", r.ID, r.Name, r.Detail)
		}
	}
}

func TestFindModuleRoot(t *testing.T) {
	if _, err := os.Stat(filepath.Join("..", "..", "go.mod")); err != nil {
		t.Fatal(err)
	}
}
