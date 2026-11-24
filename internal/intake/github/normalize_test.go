package github_test

import (
	"os"
	"path/filepath"
	"testing"

	githubintake "github.com/chris-pasquali/engineer-factory/internal/intake/github"
)

func TestNormalizeIssue(t *testing.T) {
	body, err := os.ReadFile(filepath.Join("..", "..", "..", "tests", "fixtures", "github", "issues_labeled_factory.json"))
	if err != nil {
		t.Fatal(err)
	}
	ev, err := githubintake.ParseIssueEvent(body)
	if err != nil {
		t.Fatal(err)
	}
	if !ev.ShouldCreateTask() {
		t.Fatal("expected create")
	}
	n := githubintake.NormalizeIssue(ev)
	if n.ExternalRef != "github:issue:acme/pilot#42" {
		t.Fatalf("ref %q", n.ExternalRef)
	}
	if n.RepoFullName != "acme/pilot" || n.Requester != "chris" {
		t.Fatalf("%+v", n)
	}
	req := n.ToCreateRequest()
	if req.Source != "github" || req.Title == "" {
		t.Fatalf("%+v", req)
	}
}
