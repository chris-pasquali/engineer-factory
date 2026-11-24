package main

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/chris-pasquali/engineer-factory/internal/exitbar"
)

func main() {
	root, err := findRoot()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	results := exitbar.Run(root)
	failed := 0
	for _, r := range results {
		state := "pass"
		if !r.OK {
			state = "fail"
			failed++
		} else if r.Unverified {
			state = "unverified"
		}
		fmt.Printf("%s\t%s\t%s", state, r.ID, r.Name)
		if r.Detail != "" {
			fmt.Printf("\t%s", r.Detail)
		}
		fmt.Println()
	}
	if failed > 0 {
		os.Exit(1)
	}
}

func findRoot() (string, error) {
	dir, err := os.Getwd()
	if err != nil {
		return "", err
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir, nil
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", fmt.Errorf("go.mod not found")
		}
		dir = parent
	}
}
