package config_test

import (
	"path/filepath"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/config"
)

func TestLoadFactoryYAML(t *testing.T) {
	path := filepath.Join("..", "..", "factory.yaml")
	f, err := config.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if f.Factory.Name != "engineer-factory" {
		t.Fatalf("name %q", f.Factory.Name)
	}
	if f.Defaults.Merge != "never" {
		t.Fatalf("merge %q", f.Defaults.Merge)
	}
}
