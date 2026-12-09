package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/chris-pasquali/engineer-factory/internal/domain"
)

const DefaultTenantID = "00000000-0000-0000-0000-000000000001"
const DefaultUserID = "00000000-0000-0000-0000-000000000002"

// Store is the Postgres-backed repository.
type Store struct {
	pool *pgxpool.Pool
}

func New(ctx context.Context, databaseURL string) (*Store, error) {
	pool, err := pgxpool.New(ctx, databaseURL)
	if err != nil {
		return nil, fmt.Errorf("pgxpool: %w", err)
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	return &Store{pool: pool}, nil
}

func (s *Store) Close() { s.pool.Close() }

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

func (s *Store) SetAdminTokenHash(ctx context.Context, hash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE "user" SET api_token_hash=$1 WHERE id=$2`, hash, DefaultUserID)
	return err
}

func (s *Store) LookupTokenHash(ctx context.Context) (string, error) {
	var hash *string
	err := s.pool.QueryRow(ctx, `SELECT api_token_hash FROM "user" WHERE id=$1`, DefaultUserID).Scan(&hash)
	if err != nil {
		return "", err
	}
	if hash == nil {
		return "", nil
	}
	return *hash, nil
}

func (s *Store) UpsertRepo(ctx context.Context, fullName string, githubID *int64, defaultBranch string) (*domain.Repo, error) {
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	if existing, err := s.GetRepoByFullName(ctx, fullName); err == nil {
		_, _ = s.pool.Exec(ctx, `
			UPDATE repo SET github_id=COALESCE($2, github_id),
				default_branch=COALESCE(NULLIF($3,''), default_branch)
			WHERE id=$1`, existing.ID, githubID, defaultBranch)
		return s.GetRepo(ctx, existing.ID)
	} else if !errors.Is(err, ErrNotFound) {
		return nil, err
	}
	id := uuid.NewString()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO repo (id, tenant_id, github_id, full_name, classification, default_branch)
		VALUES ($1,$2,$3,$4,'confidential',$5)`,
		id, DefaultTenantID, githubID, fullName, defaultBranch)
	if err != nil {
		if isUniqueViolation(err) {
			return s.GetRepoByFullName(ctx, fullName)
		}
		return nil, err
	}
	return s.GetRepo(ctx, id)
}

func (s *Store) GetRepo(ctx context.Context, id string) (*domain.Repo, error) {
	var r domain.Repo
	var ghID *int64
	err := s.pool.QueryRow(ctx, `
		SELECT id, github_id, full_name, classification, COALESCE(default_branch,'main')
		FROM repo WHERE id=$1`, id).Scan(&r.ID, &ghID, &r.FullName, &r.Classification, &r.DefaultBranch)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	r.GitHubID = ghID
	return &r, nil
}

func (s *Store) GetRepoByFullName(ctx context.Context, fullName string) (*domain.Repo, error) {
	var r domain.Repo
	var ghID *int64
	err := s.pool.QueryRow(ctx, `
		SELECT id, github_id, full_name, classification, COALESCE(default_branch,'main')
		FROM repo WHERE full_name=$1`, fullName).Scan(&r.ID, &ghID, &r.FullName, &r.Classification, &r.DefaultBranch)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	r.GitHubID = ghID
	return &r, nil
}

func (s *Store) CreateTask(ctx context.Context, req domain.CreateTaskRequest) (*domain.Task, error) {
	var repoID *string
	if req.RepoFullName != "" {
		repo, err := s.UpsertRepo(ctx, req.RepoFullName, nil, req.BaseBranch)
		if err != nil {
			return nil, err
		}
		repoID = &repo.ID
		if req.ExternalRef != nil && *req.ExternalRef != "" {
			if existing, err := s.FindTaskByRepoExternalRef(ctx, repo.ID, *req.ExternalRef); err == nil {
				return existing, nil
			} else if !errors.Is(err, ErrNotFound) {
				return nil, err
			}
		}
	}

	id := uuid.NewString()
	now := time.Now().UTC()
	typ := req.Type
	if typ == "" {
		typ = "chore"
	}
	source := req.Source
	if source == "" {
		source = "api"
	}
	var requester, baseBranch *string
	if req.Requester != "" {
		requester = &req.Requester
	}
	if req.BaseBranch != "" {
		baseBranch = &req.BaseBranch
	}

	_, err := s.pool.Exec(ctx, `
		INSERT INTO task (id, tenant_id, repo_id, type, status, external_ref, title, body, budget_cap_usd,
			requester, base_branch, source, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$13)`,
		id, DefaultTenantID, repoID, typ, domain.TaskReceived, req.ExternalRef, req.Title, req.Body, req.BudgetCapUSD,
		requester, baseBranch, source, now,
	)
	if err != nil {
		if isUniqueViolation(err) && repoID != nil && req.ExternalRef != nil {
			return s.FindTaskByRepoExternalRef(ctx, *repoID, *req.ExternalRef)
		}
		return nil, err
	}

	if err := s.AppendEvent(ctx, id, "created", source, map[string]any{"title": req.Title}); err != nil {
		return nil, err
	}
	return s.GetTask(ctx, id)
}

func (s *Store) GetTask(ctx context.Context, id string) (*domain.Task, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT t.id, t.repo_id, r.full_name, t.type, t.status, t.external_ref, t.title, t.body,
			t.requester, t.base_branch, COALESCE(t.source,'api'), t.budget_cap_usd, t.pr_url, t.created_at, t.updated_at
		FROM task t
		LEFT JOIN repo r ON r.id = t.repo_id
		WHERE t.id=$1`, id)
	return scanTask(row)
}

func (s *Store) ListTasks(ctx context.Context, limit int) ([]domain.Task, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT t.id, t.repo_id, r.full_name, t.type, t.status, t.external_ref, t.title, t.body,
			t.requester, t.base_branch, COALESCE(t.source,'api'), t.budget_cap_usd, t.pr_url, t.created_at, t.updated_at
		FROM task t
		LEFT JOIN repo r ON r.id = t.repo_id
		ORDER BY t.created_at DESC LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Task
	for rows.Next() {
		t, err := scanTask(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *t)
	}
	return out, rows.Err()
}

func (s *Store) FindTaskByRepoExternalRef(ctx context.Context, repoID, externalRef string) (*domain.Task, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT t.id, t.repo_id, r.full_name, t.type, t.status, t.external_ref, t.title, t.body,
			t.requester, t.base_branch, COALESCE(t.source,'api'), t.budget_cap_usd, t.pr_url, t.created_at, t.updated_at
		FROM task t
		LEFT JOIN repo r ON r.id = t.repo_id
		WHERE t.repo_id=$1 AND t.external_ref=$2`, repoID, externalRef)
	return scanTask(row)
}

func (s *Store) SetPullRequest(ctx context.Context, id, url string) error {
	tag, err := s.pool.Exec(ctx, `UPDATE task SET pr_url=$2, updated_at=$3 WHERE id=$1`, id, url, time.Now().UTC())
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Store) UpdateTaskStatus(ctx context.Context, id string, status domain.TaskStatus) error {
	_, err := s.pool.Exec(ctx, `UPDATE task SET status=$2, updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		return err
	}
	return s.AppendEvent(ctx, id, "status", "orchestrator", map[string]any{"status": status})
}

func (s *Store) CancelTask(ctx context.Context, id string, actor string) (*domain.Task, error) {
	t, err := s.GetTask(ctx, id)
	if err != nil {
		return nil, err
	}
	if t.Status == domain.TaskCancelled {
		return t, nil
	}
	if err := s.UpdateTaskStatus(ctx, id, domain.TaskCancelled); err != nil {
		return nil, err
	}
	_ = s.AppendEvent(ctx, id, "cancelled", actor, map[string]any{})
	return s.GetTask(ctx, id)
}

func (s *Store) SetTemporalWorkflowID(ctx context.Context, taskID, workflowID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE task SET temporal_workflow_id=$2, updated_at=now() WHERE id=$1`, taskID, workflowID)
	return err
}

func (s *Store) AppendEvent(ctx context.Context, taskID, typ, actor string, payload map[string]any) error {
	if payload == nil {
		payload = map[string]any{}
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = s.pool.Exec(ctx, `
		INSERT INTO task_event (id, task_id, type, actor, payload, at)
		VALUES ($1,$2,$3,$4,$5,now())`,
		uuid.NewString(), taskID, typ, actor, b,
	)
	return err
}

func (s *Store) ListEvents(ctx context.Context, taskID string, limit int) ([]domain.TaskEvent, error) {
	if limit <= 0 {
		limit = 100
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, type, actor, payload, at FROM task_event
		WHERE task_id=$1 ORDER BY at DESC LIMIT $2`, taskID, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.TaskEvent
	for rows.Next() {
		var e domain.TaskEvent
		var payload []byte
		if err := rows.Scan(&e.ID, &e.TaskID, &e.Type, &e.Actor, &payload, &e.At); err != nil {
			return nil, err
		}
		_ = json.Unmarshal(payload, &e.Payload)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ListRuns(ctx context.Context, taskID string) ([]domain.Run, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, role, COALESCE(profile_rev,''), COALESCE(tier,''), status,
			cost_estimated, branch, COALESCE(adapter,''), created_at, updated_at
		FROM run WHERE task_id=$1 ORDER BY created_at`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Run
	for rows.Next() {
		var run domain.Run
		if err := rows.Scan(&run.ID, &run.TaskID, &run.Role, &run.ProfileRev, &run.Tier, &run.Status,
			&run.CostEstimated, &run.Branch, &run.Adapter, &run.CreatedAt, &run.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, run)
	}
	return out, rows.Err()
}

func (s *Store) ListUsageByTask(ctx context.Context, taskID string) ([]domain.UsageLedgerEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, run_id, model, input_tokens, output_tokens, cost_usd, cost_source, price_book_rev, created_at
		FROM usage_ledger WHERE task_id=$1 ORDER BY created_at`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.UsageLedgerEntry
	for rows.Next() {
		var e domain.UsageLedgerEntry
		if err := rows.Scan(&e.ID, &e.TaskID, &e.RunID, &e.Model, &e.InputTokens, &e.OutputTokens, &e.CostUSD, &e.CostSource, &e.PriceBookRev, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) ListGatesByTask(ctx context.Context, taskID string) ([]domain.Gate, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, type, status, decision, comment, decided_by, created_at, updated_at
		FROM gate WHERE task_id=$1 ORDER BY created_at`, taskID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Gate
	for rows.Next() {
		var g domain.Gate
		if err := rows.Scan(&g.ID, &g.TaskID, &g.Type, &g.Status, &g.Decision, &g.Comment, &g.DecidedBy, &g.CreatedAt, &g.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (s *Store) InsertUsage(ctx context.Context, e domain.UsageLedgerEntry) error {
	if e.ID == "" {
		e.ID = uuid.NewString()
	}
	if e.CreatedAt.IsZero() {
		e.CreatedAt = time.Now().UTC()
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO usage_ledger (id, task_id, run_id, model, input_tokens, output_tokens, cost_usd, cost_source, price_book_rev, created_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10)`,
		e.ID, e.TaskID, e.RunID, e.Model, e.InputTokens, e.OutputTokens, e.CostUSD, e.CostSource, e.PriceBookRev, e.CreatedAt,
	)
	return err
}

func (s *Store) CreateGate(ctx context.Context, taskID, gateType string) (*domain.Gate, error) {
	id := uuid.NewString()
	now := time.Now().UTC()
	_, err := s.pool.Exec(ctx, `
		INSERT INTO gate (id, task_id, type, status, created_at, updated_at)
		VALUES ($1,$2,$3,'open',$4,$4)`, id, taskID, gateType, now)
	if err != nil {
		return nil, err
	}
	_ = s.AppendEvent(ctx, taskID, "gate_opened", "system", map[string]any{"gate_id": id, "type": gateType})
	return s.GetGate(ctx, id)
}

func (s *Store) GetGate(ctx context.Context, id string) (*domain.Gate, error) {
	var g domain.Gate
	err := s.pool.QueryRow(ctx, `
		SELECT id, task_id, type, status, decision, comment, decided_by, created_at, updated_at
		FROM gate WHERE id=$1`, id).Scan(
		&g.ID, &g.TaskID, &g.Type, &g.Status, &g.Decision, &g.Comment, &g.DecidedBy, &g.CreatedAt, &g.UpdatedAt,
	)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &g, nil
}

func (s *Store) AnswerGate(ctx context.Context, id string, req domain.AnswerGateRequest) (*domain.Gate, error) {
	actor := req.Actor
	if actor == "" {
		actor = "operator"
	}
	_, err := s.pool.Exec(ctx, `
		UPDATE gate SET status='answered', decision=$2, comment=$3, decided_by=$4, updated_at=now()
		WHERE id=$1 AND status='open'`, id, req.Decision, nullIfEmpty(req.Comment), actor)
	if err != nil {
		return nil, err
	}
	g, err := s.GetGate(ctx, id)
	if err != nil {
		return nil, err
	}
	_ = s.AppendEvent(ctx, g.TaskID, "gate_answered", actor, map[string]any{
		"gate_id": id, "decision": req.Decision, "comment": req.Comment,
	})
	return g, nil
}

func (s *Store) ListInbox(ctx context.Context) ([]domain.InboxItem, error) {
	var out []domain.InboxItem
	rows, err := s.pool.Query(ctx, `
		SELECT g.id, g.task_id, g.type, g.status, t.title
		FROM gate g JOIN task t ON t.id = g.task_id
		WHERE g.status='open' ORDER BY g.created_at`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item domain.InboxItem
		if err := rows.Scan(&item.GateID, &item.TaskID, &item.Type, &item.Status, &item.Title); err != nil {
			return nil, err
		}
		item.Kind = "gate"
		out = append(out, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	trows, err := s.pool.Query(ctx, `
		SELECT id, title, status FROM task WHERE status=$1 ORDER BY updated_at DESC`, domain.TaskNeedsHuman)
	if err != nil {
		return nil, err
	}
	defer trows.Close()
	for trows.Next() {
		var item domain.InboxItem
		if err := trows.Scan(&item.TaskID, &item.Title, &item.Status); err != nil {
			return nil, err
		}
		item.Kind = "task"
		item.Type = "needs_human"
		out = append(out, item)
	}
	return out, trows.Err()
}

func (s *Store) SeenWebhookDelivery(ctx context.Context, deliveryID string) (bool, error) {
	var exists bool
	err := s.pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM webhook_delivery WHERE delivery_id=$1)`, deliveryID).Scan(&exists)
	return exists, err
}

func (s *Store) RecordWebhookDelivery(ctx context.Context, deliveryID, event, outcome string) error {
	_, err := s.pool.Exec(ctx, `
		INSERT INTO webhook_delivery (delivery_id, event, outcome) VALUES ($1,$2,$3)
		ON CONFLICT (delivery_id) DO NOTHING`, deliveryID, event, outcome)
	return err
}

type scannable interface {
	Scan(dest ...any) error
}

func scanTask(row scannable) (*domain.Task, error) {
	var t domain.Task
	var repoID, repoName, ext, pr, requester, baseBranch *string
	var budget *float64
	var source string
	err := row.Scan(&t.ID, &repoID, &repoName, &t.Type, &t.Status, &ext, &t.Title, &t.Body,
		&requester, &baseBranch, &source, &budget, &pr, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	t.RepoID = repoID
	t.RepoFullName = repoName
	t.ExternalRef = ext
	t.Requester = requester
	t.BaseBranch = baseBranch
	t.Source = source
	t.BudgetCapUSD = budget
	t.PRURL = pr
	return &t, nil
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}

func nullIfEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

var ErrNotFound = fmt.Errorf("not found")
