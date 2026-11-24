package config

import (
	"fmt"
	"os"

	"gopkg.in/yaml.v3"
)

// File is the root factory.yaml shape (control-plane settings).
type File struct {
	Factory struct {
		Version       int    `yaml:"version"`
		Name          string `yaml:"name"`
		OperatorEmail string `yaml:"operator_email"`
	} `yaml:"factory"`
	API struct {
		Addr string `yaml:"addr"`
	} `yaml:"api"`
	Defaults struct {
		Merge          string `yaml:"merge"`
		Classification string `yaml:"classification"`
	} `yaml:"defaults"`
}

// Load reads factory.yaml from path.
func Load(path string) (*File, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var f File
	if err := yaml.Unmarshal(b, &f); err != nil {
		return nil, err
	}
	if f.Defaults.Merge != "" && f.Defaults.Merge != "never" {
		return nil, fmt.Errorf("factory.yaml defaults.merge must be 'never' (got %q)", f.Defaults.Merge)
	}
	return &f, nil
}
