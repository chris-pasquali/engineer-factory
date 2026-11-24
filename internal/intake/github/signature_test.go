package github_test

import (
	"testing"

	githubintake "github.com/chris-pasquali/engineer-factory/internal/intake/github"
)

func TestVerifySignature(t *testing.T) {
	secret := "test-webhook-secret"
	body := []byte(`{"ok":true}`)
	sig := githubintake.SignBody(secret, body)
	if err := githubintake.VerifySignature(secret, body, sig); err != nil {
		t.Fatal(err)
	}
	if err := githubintake.VerifySignature(secret, body, "sha256=deadbeef"); err == nil {
		t.Fatal("expected mismatch")
	}
	if err := githubintake.VerifySignature("", body, sig); err == nil {
		t.Fatal("expected missing secret error")
	}
}
