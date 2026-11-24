package orchestrator_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/chris-pasquali/engineer-factory/internal/orchestrator"
)

func TestGitHubHostOpensPRAndHasNoMergePath(t *testing.T) {
	var paths []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths = append(paths, r.Method+" "+r.URL.Path)
		if strings.Contains(r.URL.Path, "merge") {
			http.Error(w, "merge refused", http.StatusForbidden)
			return
		}
		_, _ = io.Copy(io.Discard, r.Body)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"html_url":"https://github.com/acme/pilot/pull/9","number":9}`))
	}))
	defer srv.Close()
	host := orchestrator.GitHubCodeHost{Token: "ghs_test", BaseURL: srv.URL, Do: srv.Client().Do}
	pr, err := host.OpenPullRequest(context.Background(), orchestrator.PullRequestRequest{
		Owner: "acme", Repo: "pilot", Title: "task", Head: "factory/task-r1", Base: "main",
	})
	if err != nil {
		t.Fatal(err)
	}
	if pr.Number != 9 || pr.URL == "" {
		t.Fatalf("%+v", pr)
	}
	if len(paths) != 1 || !strings.HasSuffix(paths[0], "/repos/acme/pilot/pulls") {
		t.Fatalf("paths %v", paths)
	}
	for _, p := range paths {
		if strings.Contains(p, "merge") {
			t.Fatal(p)
		}
	}
}

func TestUnconfiguredHostDoesNotInventAPR(t *testing.T) {
	_, err := orchestrator.UnconfiguredCodeHost{}.OpenPullRequest(context.Background(), orchestrator.PullRequestRequest{Owner: "acme", Repo: "pilot"})
	if err == nil {
		t.Fatal("expected error")
	}
}
