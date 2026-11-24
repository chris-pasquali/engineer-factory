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
	UpdateTaskStatus(ctx context.Context, id string, status domain.TaskStatus) error
	SetTemporalWorkflowID(ctx context.Context, taskID, workflowID string) error
	AppendEvent(ctx context.Context, taskID, typ, actor string, payload map[string]any) error
	InsertUsage(ctx context.Context, e domain.UsageLedgerEntry) error
	SetAdminTokenHash(ctx context.Context, hash string) error
	LookupTokenHash(ctx context.Context) (string, error)
}

// Ensure implementations satisfy the interface.
var _ TaskRepository = (*Store)(nil)
var _ TaskRepository = (*Memory)(nil)
