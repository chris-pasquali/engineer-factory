package orchestrator

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// PullRequest is a branch opened for human review. The factory never merges it.
type PullRequest struct {
	URL    string
	Number int
}

// PullRequestRequest is the open-PR call.
type PullRequestRequest struct {
	Owner string
	Repo  string
	Title string
	Head  string
	Base  string
	Body  string
}

// CodeHost opens pull requests. It has no merge method.
type CodeHost interface {
	OpenPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error)
}

// FakeCodeHost records open-PR calls for tests.
type FakeCodeHost struct {
	Opened []PullRequestRequest
	URL    string
	Err    error
}

func (f *FakeCodeHost) OpenPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	_ = ctx
	if f.Err != nil {
		return PullRequest{}, f.Err
	}
	f.Opened = append(f.Opened, req)
	url := f.URL
	if url == "" {
		url = fmt.Sprintf("https://github.com/%s/%s/pull/1", req.Owner, req.Repo)
	}
	return PullRequest{URL: url, Number: len(f.Opened)}, nil
}

// UnconfiguredCodeHost refuses to invent a pull request.
type UnconfiguredCodeHost struct{}

func (UnconfiguredCodeHost) OpenPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	_ = ctx
	_ = req
	return PullRequest{}, fmt.Errorf("github credentials not configured; not opening a pull request")
}

// GitHubCodeHost calls POST /repos/{owner}/{repo}/pulls only.
type GitHubCodeHost struct {
	Token   string
	BaseURL string
	Do      func(req *http.Request) (*http.Response, error)
}

func (g GitHubCodeHost) OpenPullRequest(ctx context.Context, req PullRequestRequest) (PullRequest, error) {
	if g.Token == "" {
		return PullRequest{}, fmt.Errorf("github token empty")
	}
	base := strings.TrimRight(g.BaseURL, "/")
	if base == "" {
		base = "https://api.github.com"
	}
	body, _ := json.Marshal(map[string]string{
		"title": req.Title,
		"head":  req.Head,
		"base":  req.Base,
		"body":  req.Body,
	})
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/repos/"+req.Owner+"/"+req.Repo+"/pulls", bytes.NewReader(body))
	if err != nil {
		return PullRequest{}, err
	}
	httpReq.Header.Set("Authorization", "Bearer "+g.Token)
	httpReq.Header.Set("Accept", "application/vnd.github+json")
	do := g.Do
	if do == nil {
		do = http.DefaultClient.Do
	}
	res, err := do(httpReq)
	if err != nil {
		return PullRequest{}, err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode >= 300 {
		return PullRequest{}, fmt.Errorf("github pulls: %s", res.Status)
	}
	var out struct {
		HTMLURL string `json:"html_url"`
		Number  int    `json:"number"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return PullRequest{}, err
	}
	return PullRequest{URL: out.HTMLURL, Number: out.Number}, nil
}
