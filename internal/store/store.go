package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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

func (s *Store) Close() {
	s.pool.Close()
}

func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// SetAdminTokenHash stores the hashed API token on the operator user.
func (s *Store) SetAdminTokenHash(ctx context.Context, hash string) error {
	_, err := s.pool.Exec(ctx, `UPDATE "user" SET api_token_hash=$1 WHERE id=$2`, hash, DefaultUserID)
	return err
}

// LookupTokenHash returns the stored admin token hash (empty if unset).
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

func (s *Store) CreateTask(ctx context.Context, req domain.CreateTaskRequest) (*domain.Task, error) {
	id := uuid.NewString()
	now := time.Now().UTC()
	typ := req.Type
	if typ == "" {
		typ = "chore"
	}
	status := domain.TaskReceived

	_, err := s.pool.Exec(ctx, `
		INSERT INTO task (id, tenant_id, type, status, external_ref, title, body, budget_cap_usd, created_at, updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$9)`,
		id, DefaultTenantID, typ, status, req.ExternalRef, req.Title, req.Body, req.BudgetCapUSD, now,
	)
	if err != nil {
		return nil, err
	}

	if err := s.AppendEvent(ctx, id, "created", "api", map[string]any{"title": req.Title}); err != nil {
		return nil, err
	}

	return s.GetTask(ctx, id)
}

func (s *Store) GetTask(ctx context.Context, id string) (*domain.Task, error) {
	row := s.pool.QueryRow(ctx, `
		SELECT id, repo_id, type, status, external_ref, title, body, budget_cap_usd, pr_url, created_at, updated_at
		FROM task WHERE id=$1`, id)
	return scanTask(row)
}

func (s *Store) ListTasks(ctx context.Context, limit int) ([]domain.Task, error) {
	if limit <= 0 {
		limit = 50
	}
	rows, err := s.pool.Query(ctx, `
		SELECT id, repo_id, type, status, external_ref, title, body, budget_cap_usd, pr_url, created_at, updated_at
		FROM task ORDER BY created_at DESC LIMIT $1`, limit)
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

func (s *Store) UpdateTaskStatus(ctx context.Context, id string, status domain.TaskStatus) error {
	_, err := s.pool.Exec(ctx, `UPDATE task SET status=$2, updated_at=now() WHERE id=$1`, id, status)
	if err != nil {
		return err
	}
	return s.AppendEvent(ctx, id, "status", "orchestrator", map[string]any{"status": status})
}

func (s *Store) SetTemporalWorkflowID(ctx context.Context, taskID, workflowID string) error {
	_, err := s.pool.Exec(ctx, `UPDATE task SET temporal_workflow_id=$2, updated_at=now() WHERE id=$1`, taskID, workflowID)
	return err
}

func (s *Store) AppendEvent(ctx context.Context, taskID, typ, actor string, payload map[string]any) error {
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

func (s *Store) ListUsageByRun(ctx context.Context, runID string) ([]domain.UsageLedgerEntry, error) {
	rows, err := s.pool.Query(ctx, `
		SELECT id, task_id, run_id, model, input_tokens, output_tokens, cost_usd, cost_source, price_book_rev, created_at
		FROM usage_ledger WHERE run_id=$1 ORDER BY created_at`, runID)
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

type scannable interface {
	Scan(dest ...any) error
}

func scanTask(row scannable) (*domain.Task, error) {
	var t domain.Task
	var repoID, ext, pr *string
	var budget *float64
	err := row.Scan(&t.ID, &repoID, &t.Type, &t.Status, &ext, &t.Title, &t.Body, &budget, &pr, &t.CreatedAt, &t.UpdatedAt)
	if err != nil {
		if err == pgx.ErrNoRows {
			return nil, ErrNotFound
		}
		return nil, err
	}
	t.RepoID = repoID
	t.ExternalRef = ext
	t.BudgetCapUSD = budget
	t.PRURL = pr
	return &t, nil
}

var ErrNotFound = fmt.Errorf("not found")
