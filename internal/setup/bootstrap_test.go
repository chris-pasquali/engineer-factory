package setup

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func TestBootstrapNamesThreeSecretsAndChecksDocker(t *testing.T) {
	root := repoRoot(t)
	script, err := os.ReadFile(filepath.Join(root, "scripts/bootstrap.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(script)
	for _, needle := range []string{
		"cp .env.example .env",
		".env already exists",
		"ANTHROPIC_API_KEY or OPENAI_API_KEY",
		"GITHUB_PAT or GITHUB_TOKEN",
		"FACTORY_ADMIN_TOKEN",
		"docker info",
		"docker compose version",
		"does not create values",
	} {
		if !strings.Contains(text, needle) {
			t.Fatalf("bootstrap.sh missing %q", needle)
		}
	}
	makeText, err := os.ReadFile(filepath.Join(root, "Makefile"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(makeText), "bash scripts/bootstrap.sh") {
		t.Fatal("make bootstrap does not run scripts/bootstrap.sh")
	}
	if !strings.Contains(string(makeText), "deploy/sandbox/Dockerfile") {
		t.Fatal("make sandbox does not build the sandbox image")
	}
}

func TestSandboxImageInstallsScannerBinaries(t *testing.T) {
	root := repoRoot(t)
	install, err := os.ReadFile(filepath.Join(root, "deploy/sandbox/install-scanners.sh"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(install)
	for _, needle := range []string{"gitleaks", "osv-scanner", "trivy", "semgrep"} {
		if !strings.Contains(text, needle) {
			t.Fatalf("install-scanners.sh missing %q", needle)
		}
	}
	docker, err := os.ReadFile(filepath.Join(root, "deploy/sandbox/Dockerfile"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(docker), "install-scanners.sh") {
		t.Fatal("sandbox Dockerfile does not run install-scanners.sh")
	}
}
