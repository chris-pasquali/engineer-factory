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
	mu          sync.Mutex
	tasks       map[string]*domain.Task
	repos       map[string]*domain.Repo // by id
	reposByName map[string]string       // full_name -> id
	events      []domain.TaskEvent
	runs        []domain.Run
	usage       []domain.UsageLedgerEntry
	gates       map[string]*domain.Gate
	deliveries  map[string]string
	token       string
}

func NewMemory() *Memory {
	return &Memory{
		tasks:       map[string]*domain.Task{},
		repos:       map[string]*domain.Repo{},
		reposByName: map[string]string{},
		gates:       map[string]*domain.Gate{},
		deliveries:  map[string]string{},
	}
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

func (m *Memory) UpsertRepo(_ context.Context, fullName string, githubID *int64, defaultBranch string) (*domain.Repo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	if id, ok := m.reposByName[fullName]; ok {
		r := m.repos[id]
		if githubID != nil {
			r.GitHubID = githubID
		}
		if defaultBranch != "" {
			r.DefaultBranch = defaultBranch
		}
		return cloneRepo(r), nil
	}
	r := &domain.Repo{
		ID:             uuid.NewString(),
		GitHubID:       githubID,
		FullName:       fullName,
		Classification: "confidential",
		DefaultBranch:  defaultBranch,
	}
	m.repos[r.ID] = r
	m.reposByName[fullName] = r.ID
	return cloneRepo(r), nil
}

func (m *Memory) GetRepo(_ context.Context, id string) (*domain.Repo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.repos[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneRepo(r), nil
}

func (m *Memory) GetRepoByFullName(_ context.Context, fullName string) (*domain.Repo, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	id, ok := m.reposByName[fullName]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneRepo(m.repos[id]), nil
}

func (m *Memory) CreateTask(ctx context.Context, req domain.CreateTaskRequest) (*domain.Task, error) {
	var repoID *string
	var repoName *string
	if req.RepoFullName != "" {
		repo, err := m.UpsertRepo(ctx, req.RepoFullName, nil, req.BaseBranch)
		if err != nil {
			return nil, err
		}
		repoID = &repo.ID
		n := repo.FullName
		repoName = &n
		if req.ExternalRef != nil && *req.ExternalRef != "" {
			if existing, err := m.FindTaskByRepoExternalRef(ctx, repo.ID, *req.ExternalRef); err == nil {
				return existing, nil
			}
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	typ := req.Type
	if typ == "" {
		typ = "chore"
	}
	source := req.Source
	if source == "" {
		source = "api"
	}
	var requester, base *string
	if req.Requester != "" {
		requester = &req.Requester
	}
	if req.BaseBranch != "" {
		base = &req.BaseBranch
	}
	t := &domain.Task{
		ID:           uuid.NewString(),
		RepoID:       repoID,
		RepoFullName: repoName,
		Type:         typ,
		Status:       domain.TaskReceived,
		ExternalRef:  req.ExternalRef,
		Title:        req.Title,
		Body:         req.Body,
		Requester:    requester,
		BaseBranch:   base,
		Source:       source,
		BudgetCapUSD: req.BudgetCapUSD,
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	m.tasks[t.ID] = t
	m.events = append(m.events, domain.TaskEvent{
		ID: uuid.NewString(), TaskID: t.ID, Type: "created", Actor: source, At: now,
		Payload: map[string]any{"title": req.Title},
	})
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

func (m *Memory) FindTaskByRepoExternalRef(_ context.Context, repoID, externalRef string) (*domain.Task, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, t := range m.tasks {
		if t.RepoID != nil && *t.RepoID == repoID && t.ExternalRef != nil && *t.ExternalRef == externalRef {
			return cloneTask(t), nil
		}
	}
	return nil, ErrNotFound
}

func (m *Memory) SetPullRequest(_ context.Context, id, url string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tasks[id]
	if !ok {
		return ErrNotFound
	}
	t.PRURL = &url
	t.UpdatedAt = time.Now().UTC()
	return nil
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

func (m *Memory) CancelTask(ctx context.Context, id string, actor string) (*domain.Task, error) {
	if err := m.UpdateTaskStatus(ctx, id, domain.TaskCancelled); err != nil {
		return nil, err
	}
	_ = m.AppendEvent(ctx, id, "cancelled", actor, map[string]any{})
	return m.GetTask(ctx, id)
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

func (m *Memory) ListEvents(_ context.Context, taskID string, limit int) ([]domain.TaskEvent, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if limit <= 0 {
		limit = 100
	}
	var out []domain.TaskEvent
	for i := len(m.events) - 1; i >= 0 && len(out) < limit; i-- {
		if m.events[i].TaskID == taskID {
			out = append(out, m.events[i])
		}
	}
	return out, nil
}

func (m *Memory) ListRuns(_ context.Context, taskID string) ([]domain.Run, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Run
	for _, run := range m.runs {
		if run.TaskID == taskID {
			out = append(out, run)
		}
	}
	return out, nil
}

func (m *Memory) AddRun(run domain.Run) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs = append(m.runs, run)
}

func (m *Memory) ListUsageByTask(_ context.Context, taskID string) ([]domain.UsageLedgerEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.UsageLedgerEntry
	for _, row := range m.usage {
		if row.TaskID == taskID {
			out = append(out, row)
		}
	}
	return out, nil
}

func (m *Memory) ListGatesByTask(_ context.Context, taskID string) ([]domain.Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Gate
	for _, g := range m.gates {
		if g.TaskID == taskID {
			out = append(out, *cloneGate(g))
		}
	}
	return out, nil
}

func (m *Memory) InsertUsage(_ context.Context, e domain.UsageLedgerEntry) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.usage = append(m.usage, e)
	return nil
}

func (m *Memory) CreateGate(_ context.Context, taskID, gateType string) (*domain.Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	g := &domain.Gate{ID: uuid.NewString(), TaskID: taskID, Type: gateType, Status: "open", CreatedAt: now, UpdatedAt: now}
	m.gates[g.ID] = g
	return cloneGate(g), nil
}

func (m *Memory) GetGate(_ context.Context, id string) (*domain.Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.gates[id]
	if !ok {
		return nil, ErrNotFound
	}
	return cloneGate(g), nil
}

func (m *Memory) AnswerGate(_ context.Context, id string, req domain.AnswerGateRequest) (*domain.Gate, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	g, ok := m.gates[id]
	if !ok {
		return nil, ErrNotFound
	}
	actor := req.Actor
	if actor == "" {
		actor = "operator"
	}
	g.Status = "answered"
	g.Decision = &req.Decision
	if req.Comment != "" {
		g.Comment = &req.Comment
	}
	g.DecidedBy = &actor
	g.UpdatedAt = time.Now().UTC()
	return cloneGate(g), nil
}

func (m *Memory) ListInbox(_ context.Context) ([]domain.InboxItem, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.InboxItem
	for _, g := range m.gates {
		if g.Status != "open" {
			continue
		}
		title := ""
		if t, ok := m.tasks[g.TaskID]; ok {
			title = t.Title
		}
		out = append(out, domain.InboxItem{Kind: "gate", TaskID: g.TaskID, GateID: g.ID, Title: title, Status: g.Status, Type: g.Type})
	}
	for _, t := range m.tasks {
		if t.Status == domain.TaskNeedsHuman {
			out = append(out, domain.InboxItem{Kind: "task", TaskID: t.ID, Title: t.Title, Status: string(t.Status), Type: "needs_human"})
		}
	}
	return out, nil
}

func (m *Memory) SeenWebhookDelivery(_ context.Context, deliveryID string) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.deliveries[deliveryID]
	return ok, nil
}

func (m *Memory) RecordWebhookDelivery(_ context.Context, deliveryID, event, outcome string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.deliveries[deliveryID] = event + ":" + outcome
	return nil
}

func cloneTask(t *domain.Task) *domain.Task { c := *t; return &c }
func cloneRepo(r *domain.Repo) *domain.Repo { c := *r; return &c }
func cloneGate(g *domain.Gate) *domain.Gate { c := *g; return &c }
