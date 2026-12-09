package store

import (
	"context"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

// TaskRepository is the persistence surface used by the API and worker.
type TaskRepository interface {
	CreateTask(ctx context.Context, req domain.CreateTaskRequest) (*domain.Task, error)
	GetTask(ctx context.Context, id string) (*domain.Task, error)
	ListTasks(ctx context.Context, limit int) ([]domain.Task, error)
	FindTaskByRepoExternalRef(ctx context.Context, repoID, externalRef string) (*domain.Task, error)
	UpdateTaskStatus(ctx context.Context, id string, status domain.TaskStatus) error
	SetPullRequest(ctx context.Context, id, url string) error
	CancelTask(ctx context.Context, id string, actor string) (*domain.Task, error)
	SetTemporalWorkflowID(ctx context.Context, taskID, workflowID string) error
	AppendEvent(ctx context.Context, taskID, typ, actor string, payload map[string]any) error
	ListEvents(ctx context.Context, taskID string, limit int) ([]domain.TaskEvent, error)
	ListRuns(ctx context.Context, taskID string) ([]domain.Run, error)
	ListUsageByTask(ctx context.Context, taskID string) ([]domain.UsageLedgerEntry, error)
	ListGatesByTask(ctx context.Context, taskID string) ([]domain.Gate, error)
	InsertUsage(ctx context.Context, e domain.UsageLedgerEntry) error
	SetAdminTokenHash(ctx context.Context, hash string) error
	LookupTokenHash(ctx context.Context) (string, error)

	UpsertRepo(ctx context.Context, fullName string, githubID *int64, defaultBranch string) (*domain.Repo, error)
	GetRepo(ctx context.Context, id string) (*domain.Repo, error)
	GetRepoByFullName(ctx context.Context, fullName string) (*domain.Repo, error)

	CreateGate(ctx context.Context, taskID, gateType string) (*domain.Gate, error)
	GetGate(ctx context.Context, id string) (*domain.Gate, error)
	AnswerGate(ctx context.Context, id string, req domain.AnswerGateRequest) (*domain.Gate, error)
	ListInbox(ctx context.Context) ([]domain.InboxItem, error)

	SeenWebhookDelivery(ctx context.Context, deliveryID string) (bool, error)
	RecordWebhookDelivery(ctx context.Context, deliveryID, event, outcome string) error
}

// Ensure implementations satisfy the interface.
var _ TaskRepository = (*Store)(nil)
var _ TaskRepository = (*Memory)(nil)
