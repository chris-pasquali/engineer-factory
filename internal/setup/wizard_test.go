package setup

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAllowsMerge(t *testing.T) {
	if !AllowsMerge("repo, gist", "") {
		t.Fatal("classic repo scope can merge")
	}
	if !AllowsMerge("public_repo", "") {
		t.Fatal("public_repo can merge")
	}
	if !AllowsMerge("", "contents=write, administration=read") {
		t.Fatal("administration permission")
	}
	if AllowsMerge("", "contents=write, pull_requests=write, metadata=read") {
		t.Fatal("contents and pull requests are not a merge permission by themselves")
	}
	if AllowsMerge("", "") {
		t.Fatal("empty headers are not treated as merge")
	}
}

func TestWizardWritesEnvWithoutEchoingSecrets(t *testing.T) {
	dir := t.TempDir()
	example := filepath.Join(dir, ".env.example")
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(example, []byte("ANTHROPIC_API_KEY=\nOPENAI_API_KEY=\nFACTORY_ADMIN_TOKEN=change-me\nFACTORY_TOKEN=change-me\nGITHUB_WEBHOOK_SECRET=change-me\nGITHUB_PAT=\nFACTORY_SMTP_HOST=\nFACTORY_SMTP_FROM=\nFACTORY_SMTP_TO=\nFACTORY_TELEGRAM_BOT_TOKEN=\nFACTORY_TELEGRAM_CHAT_ID=\n# GITHUB_TOKEN=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const (
		providerKey = "sk-ant-test-secret"
		gitToken    = "github_pat_test_secret"
		admin       = "admin-test-secret"
		webhook     = "hook-test-secret"
	)
	input := strings.Join([]string{
		"anthropic",
		providerKey,
		gitToken,
		"yes",
		admin,
		webhook,
		"n",
		"n",
		"",
	}, "\n")
	var out bytes.Buffer
	err := Run(Config{
		In:          strings.NewReader(input),
		Out:         &out,
		EnvPath:     envPath,
		ExamplePath: example,
		Check:       func(string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	text := out.String()
	for _, secret := range []string{providerKey, gitToken, admin, webhook} {
		if strings.Contains(text, secret) {
			t.Fatalf("stdout contained a secret: %s", text)
		}
	}
	if !strings.Contains(text, "Skipped: SMTP, Telegram") {
		t.Fatalf("skip line missing: %s", text)
	}
	body, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(body)
	for _, line := range []string{
		"ANTHROPIC_API_KEY=" + providerKey,
		"GITHUB_PAT=" + gitToken,
		"GITHUB_TOKEN=" + gitToken,
		"FACTORY_ADMIN_TOKEN=" + admin,
		"FACTORY_TOKEN=" + admin,
		"GITHUB_WEBHOOK_SECRET=" + webhook,
	} {
		if !strings.Contains(got, line) {
			t.Fatalf("missing %s in %s", line, got)
		}
	}
	info, err := os.Stat(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("env mode %v", info.Mode().Perm())
	}
}

func TestWizardRejectsMergeToken(t *testing.T) {
	dir := t.TempDir()
	example := filepath.Join(dir, ".env.example")
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(example, []byte("ANTHROPIC_API_KEY=\nGITHUB_PAT=\nFACTORY_ADMIN_TOKEN=\nFACTORY_TOKEN=\nGITHUB_WEBHOOK_SECRET=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		"openai",
		"sk-openai-secret",
		"ghp_merge_secret",
		"github_pat_ok_secret",
		"yes",
		"admin-secret",
		"hook-secret",
		"",
		"",
		"",
	}, "\n")
	var out bytes.Buffer
	err := Run(Config{
		In:          strings.NewReader(input),
		Out:         &out,
		EnvPath:     envPath,
		ExamplePath: example,
		Check: func(token string) error {
			if token == "ghp_merge_secret" {
				return ErrMergeToken
			}
			return nil
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "ghp_merge_secret") {
		t.Fatal("merge token was written")
	}
	if !strings.Contains(string(body), "GITHUB_PAT=github_pat_ok_secret") {
		t.Fatalf("replacement token missing: %s", body)
	}
	if strings.Contains(out.String(), "ghp_merge_secret") || strings.Contains(out.String(), "github_pat_ok_secret") {
		t.Fatalf("stdout echoed a token: %s", out.String())
	}
}

func TestWizardLeavesExistingEnv(t *testing.T) {
	dir := t.TempDir()
	example := filepath.Join(dir, ".env.example")
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(example, []byte("ANTHROPIC_API_KEY=\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(envPath, []byte("KEEP=1\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	err := Run(Config{
		In:          strings.NewReader("n\n"),
		Out:         &out,
		EnvPath:     envPath,
		ExamplePath: example,
	})
	if err != nil {
		t.Fatal(err)
	}
	body, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "KEEP=1\n" {
		t.Fatalf("env changed: %s", body)
	}
}
