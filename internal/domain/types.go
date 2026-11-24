package domain

import (
	"time"
)

// TaskStatus is the orchestrator-owned lifecycle status.
type TaskStatus string

const (
	TaskReceived   TaskStatus = "received"
	TaskTriaged    TaskStatus = "triaged"
	TaskQueued     TaskStatus = "queued"
	TaskRunning    TaskStatus = "running"
	TaskSucceeded  TaskStatus = "succeeded"
	TaskNeedsHuman TaskStatus = "needs_human"
	TaskFailed     TaskStatus = "failed"
	TaskCancelled  TaskStatus = "cancelled"
)

// Task is a unit of requested work.
type Task struct {
	ID           string     `json:"id"`
	RepoID       *string    `json:"repo_id,omitempty"`
	Type         string     `json:"type"`
	Status       TaskStatus `json:"status"`
	ExternalRef  *string    `json:"external_ref,omitempty"`
	Title        string     `json:"title"`
	Body         string     `json:"body"`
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

// CreateTaskRequest is the API/CLI input for creating a task.
type CreateTaskRequest struct {
	Title        string   `json:"title"`
	Body         string   `json:"body"`
	Type         string   `json:"type,omitempty"`
	ExternalRef  *string  `json:"external_ref,omitempty"`
	BudgetCapUSD *float64 `json:"budget_cap_usd,omitempty"`
}
