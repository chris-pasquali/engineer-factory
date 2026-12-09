package domain

import (
	"time"
)

// TaskStatus is the orchestrator-owned lifecycle status.
type TaskStatus string

const (
	TaskReceived       TaskStatus = "received"
	TaskTriaged        TaskStatus = "triaged"
	TaskQueued         TaskStatus = "queued"
	TaskRunning        TaskStatus = "running"
	TaskSucceeded      TaskStatus = "succeeded"
	TaskAwaitingReview TaskStatus = "awaiting_review"
	TaskNeedsHuman     TaskStatus = "needs_human"
	TaskFailed         TaskStatus = "failed"
	TaskCancelled      TaskStatus = "cancelled"
)

// Task is a unit of requested work.
type Task struct {
	ID           string     `json:"id"`
	RepoID       *string    `json:"repo_id,omitempty"`
	RepoFullName *string    `json:"repo_full_name,omitempty"`
	Type         string     `json:"type"`
	Status       TaskStatus `json:"status"`
	ExternalRef  *string    `json:"external_ref,omitempty"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
	Requester    *string    `json:"requester,omitempty"`
	BaseBranch   *string    `json:"base_branch,omitempty"`
	Source       string     `json:"source,omitempty"`
	BudgetCapUSD *float64   `json:"budget_cap_usd,omitempty"`
	PRURL        *string    `json:"pr_url,omitempty"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
}

// Run is one attempt at a task by one agent profile.
type Run struct {
	ID            string    `json:"id"`
	TaskID        string    `json:"task_id"`
	Role          string    `json:"role"`
	ProfileRev    string    `json:"profile_rev,omitempty"`
	Tier          string    `json:"tier,omitempty"`
	Status        string    `json:"status"`
	Adapter       string    `json:"adapter"`
	CostEstimated float64   `json:"cost_estimated"`
	Branch        *string   `json:"branch,omitempty"`
	CreatedAt     time.Time `json:"created_at"`
	UpdatedAt     time.Time `json:"updated_at"`
}

// TaskEvent is an append-only lifecycle event.
type TaskEvent struct {
	ID      string         `json:"id"`
	TaskID  string         `json:"task_id"`
	Type    string         `json:"type"`
	Actor   string         `json:"actor"`
	Payload map[string]any `json:"payload,omitempty"`
	At      time.Time      `json:"at"`
}

// UsageLedgerEntry is one model call attribution row.
type UsageLedgerEntry struct {
	ID           string    `json:"id"`
	TaskID       string    `json:"task_id"`
	RunID        string    `json:"run_id"`
	Model        string    `json:"model"`
	InputTokens  int64     `json:"input_tokens"`
	OutputTokens int64     `json:"output_tokens"`
	CostUSD      float64   `json:"cost_usd"`
	CostSource   string    `json:"cost_source"` // gateway | self_reported | estimated
	PriceBookRev string    `json:"price_book_rev"`
	CreatedAt    time.Time `json:"created_at"`
}

// Gate is a human checkpoint.
type Gate struct {
	ID        string    `json:"id"`
	TaskID    string    `json:"task_id"`
	Type      string    `json:"type"`
	Status    string    `json:"status"`
	Decision  *string   `json:"decision,omitempty"`
	Comment   *string   `json:"comment,omitempty"`
	DecidedBy *string   `json:"decided_by,omitempty"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

// InboxItem is something waiting on Chris.
type InboxItem struct {
	Kind   string `json:"kind"` // gate | task
	TaskID string `json:"task_id"`
	GateID string `json:"gate_id,omitempty"`
	Title  string `json:"title"`
	Status string `json:"status"`
	Type   string `json:"type,omitempty"`
}

// CreateTaskRequest is the API/CLI/MCP input for creating a task.
type CreateTaskRequest struct {
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	Type         string   `json:"type,omitempty"`
	ExternalRef  *string  `json:"external_ref,omitempty"`
	BudgetCapUSD *float64 `json:"budget_cap_usd,omitempty"`
	RepoFullName string   `json:"repo_full_name,omitempty"`
	BaseBranch   string   `json:"base_branch,omitempty"`
	Requester    string   `json:"requester,omitempty"`
	Source       string   `json:"source,omitempty"` // api | github | mcp | cli
}

// AnswerGateRequest answers an open gate.
type AnswerGateRequest struct {
	Decision string `json:"decision"`
	Comment  string `json:"comment,omitempty"`
	Actor    string `json:"actor,omitempty"`
}

// Repo is a registered GitHub repository.
type Repo struct {
	ID             string `json:"id"`
	GitHubID       *int64 `json:"github_id,omitempty"`
	FullName       string `json:"full_name"`
	Classification string `json:"classification"`
	DefaultBranch  string `json:"default_branch"`
}
