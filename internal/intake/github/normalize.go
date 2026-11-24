package github

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

const FactoryLabel = "factory"

// NormalizedIntake is the canonical task draft from a GitHub issue.
type NormalizedIntake struct {
	Title         string
	Body          string
	RepoFullName  string
	GitHubRepoID  int64
	DefaultBranch string
	BaseBranch    string
	Requester     string
	ExternalRef   string // e.g. github:issue:123
	Source        string
}

// IssueEvent is the subset of GitHub issues webhook we need.
type IssueEvent struct {
	Action string `json:"action"`
	Issue  struct {
		Number  int    `json:"number"`
		Title   string `json:"title"`
		Body    string `json:"body"`
		HTMLURL string `json:"html_url"`
		User    struct {
			Login string `json:"login"`
		} `json:"user"`
		Labels []struct {
			Name string `json:"name"`
		} `json:"labels"`
	} `json:"issue"`
	Label *struct {
		Name string `json:"name"`
	} `json:"label"`
	Repository struct {
		ID            int64  `json:"id"`
		FullName      string `json:"full_name"`
		DefaultBranch string `json:"default_branch"`
	} `json:"repository"`
	Sender struct {
		Login string `json:"login"`
	} `json:"sender"`
}

// ShouldCreateTask reports whether this issues event should open a factory task.
func (e *IssueEvent) ShouldCreateTask() bool {
	if e.Action == "labeled" && e.Label != nil && strings.EqualFold(e.Label.Name, FactoryLabel) {
		return true
	}
	if e.Action == "opened" || e.Action == "reopened" {
		for _, l := range e.Issue.Labels {
			if strings.EqualFold(l.Name, FactoryLabel) {
				return true
			}
		}
	}
	return false
}

// NormalizeIssue maps a GitHub issue event to intake fields.
func NormalizeIssue(e *IssueEvent) NormalizedIntake {
	body := e.Issue.Body
	if body == "" {
		body = e.Issue.HTMLURL
	}
	requester := e.Issue.User.Login
	if requester == "" {
		requester = e.Sender.Login
	}
	branch := e.Repository.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	return NormalizedIntake{
		Title:         e.Issue.Title,
		Body:          body,
		RepoFullName:  e.Repository.FullName,
		GitHubRepoID:  e.Repository.ID,
		DefaultBranch: branch,
		BaseBranch:    branch,
		Requester:     requester,
		ExternalRef:   ExternalRefIssue(e.Repository.FullName, e.Issue.Number),
		Source:        "github",
	}
}

func ExternalRefIssue(repoFullName string, number int) string {
	return fmt.Sprintf("github:issue:%s#%d", repoFullName, number)
}

func (n NormalizedIntake) ToCreateRequest() domain.CreateTaskRequest {
	ext := n.ExternalRef
	return domain.CreateTaskRequest{
		Title:        n.Title,
		Body:         n.Body,
		Type:         "bugfix",
		ExternalRef:  &ext,
		RepoFullName: n.RepoFullName,
		BaseBranch:   n.BaseBranch,
		Requester:    n.Requester,
		Source:       n.Source,
	}
}

// ParseIssueEvent unmarshals an issues webhook payload.
func ParseIssueEvent(body []byte) (*IssueEvent, error) {
	var e IssueEvent
	if err := json.Unmarshal(body, &e); err != nil {
		return nil, err
	}
	return &e, nil
}

// EventMeta extracts common linking fields from various webhook payloads.
type EventMeta struct {
	Kind         string
	Action       string
	RepoFullName string
	IssueNumber  int
	PRNumber     int
	Summary      string
}

func ParseGenericMeta(event string, body []byte) (EventMeta, error) {
	var raw map[string]any
	if err := json.Unmarshal(body, &raw); err != nil {
		return EventMeta{}, err
	}
	meta := EventMeta{Kind: event}
	if a, ok := raw["action"].(string); ok {
		meta.Action = a
	}
	if repo, ok := raw["repository"].(map[string]any); ok {
		if fn, ok := repo["full_name"].(string); ok {
			meta.RepoFullName = fn
		}
	}
	if issue, ok := raw["issue"].(map[string]any); ok {
		meta.IssueNumber = intFrom(issue["number"])
	}
	if pr, ok := raw["pull_request"].(map[string]any); ok {
		meta.PRNumber = intFrom(pr["number"])
	}
	if cr, ok := raw["check_run"].(map[string]any); ok {
		meta.Summary = strFrom(cr["name"]) + ":" + strFrom(cr["conclusion"])
		if prs, ok := cr["pull_requests"].([]any); ok && len(prs) > 0 {
			if p0, ok := prs[0].(map[string]any); ok {
				meta.PRNumber = intFrom(p0["number"])
			}
		}
	}
	if review, ok := raw["review"].(map[string]any); ok {
		meta.Summary = "review:" + strFrom(review["state"])
	}
	if comment, ok := raw["comment"].(map[string]any); ok {
		meta.Summary = truncate(strFrom(comment["body"]), 200)
	}
	return meta, nil
}

func intFrom(v any) int {
	switch t := v.(type) {
	case float64:
		return int(t)
	case json.Number:
		i, _ := t.Int64()
		return int(i)
	case string:
		i, _ := strconv.Atoi(t)
		return i
	default:
		return 0
	}
}

func strFrom(v any) string {
	s, _ := v.(string)
	return s
}

func truncate(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "…"
}
