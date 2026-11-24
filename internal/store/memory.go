package store

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

// Memory is an in-memory Store substitute for unit tests (no Postgres).
type Memory struct {
	mu     sync.Mutex
	tasks  map[string]*domain.Task
	events []domain.TaskEvent
	usage  []domain.UsageLedgerEntry
	token  string
}

func NewMemory() *Memory {
	return &Memory{tasks: map[string]*domain.Task{}}
}

func (m *Memory) SetAdminTokenHash(_ context.Context, hash string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.token = hash
	return nil
}

func (m *Memory) LookupTokenHash(_ context.Context) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.token, nil
}

func (m *Memory) CreateTask(_ context.Context, req domain.CreateTaskRequest) (*domain.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	typ := req.Type
	if typ == "" {
		typ = "chore"
	}
	t := &domain.Task{
		ID:           uuid.NewString(),
		Type:         typ,
		Status:       domain.TaskReceived,
		ExternalRef:  req.ExternalRef,
		Title:        req.Title,
		Body:         req.Body,
		BudgetCapUSD: req.BudgetCapUSD,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	m.tasks[t.ID] = t
	return cloneTask(t), nil
}

func (m *Memory) GetTask(_ context.Context, id string) (*domain.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneTask(t), nil
}

func (m *Memory) ListTasks(_ context.Context, limit int) ([]domain.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 50
	}
	out := make([]domain.Task, 0, len(m.tasks))
	for _, t := range m.tasks {
		out = append(out, *cloneTask(t))
		if len(out) >= limit {
			break
		}
	}
	return out, nil
}

func (m *Memory) UpdateTaskStatus(_ context.Context, id string, status domain.TaskStatus) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return ErrNotFound
	}
	t.Status = status
	t.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *Memory) SetTemporalWorkflowID(_ context.Context, taskID, workflowID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[taskID]
	if !ok {
		return ErrNotFound
	}
	_ = workflowID
	t.UpdatedAt = time.Now().UTC()
	return nil
}

func (m *Memory) AppendEvent(_ context.Context, taskID, typ, actor string, payload map[string]any) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.events = append(m.events, domain.TaskEvent{
		ID: uuid.NewString(), TaskID: taskID, Type: typ, Actor: actor, Payload: payload, At: time.Now().UTC(),
	})
	return nil
}

func (m *Memory) InsertUsage(_ context.Context, e domain.UsageLedgerEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.usage = append(m.usage, e)
	return nil
}

func cloneTask(t *domain.Task) *domain.Task {
	c := *t
	return &c
}
