package ops

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// SQLBook stores the kill switch and audit log in Postgres.
// CI does not start Postgres; FileBook covers the persistence tests.
type SQLBook struct {
	Pool *pgxpool.Pool
}

func (s *SQLBook) Put(ctx context.Context, k Kill) error {
	if k.Scope == "" {
		k.Scope = "global"
	}
	if k.UpdatedAt.IsZero() {
		k.UpdatedAt = time.Now().UTC()
	}
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO kill_switch (scope, reason, actor, updated_at)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (scope) DO UPDATE
		SET reason = EXCLUDED.reason, actor = EXCLUDED.actor, updated_at = EXCLUDED.updated_at`,
		k.Scope, k.Reason, k.Actor, k.UpdatedAt)
	if err != nil {
		return err
	}
	return s.append(ctx, AuditEntry{At: k.UpdatedAt, Actor: k.Actor, Action: "kill", Target: k.Scope, Detail: k.Reason})
}

func (s *SQLBook) Clear(ctx context.Context, scope, actor string) error {
	if scope == "" {
		scope = "global"
	}
	if _, err := s.Pool.Exec(ctx, `DELETE FROM kill_switch WHERE scope = $1`, scope); err != nil {
		return err
	}
	return s.append(ctx, AuditEntry{At: time.Now().UTC(), Actor: actor, Action: "kill_clear", Target: scope})
}

func (s *SQLBook) List(ctx context.Context) ([]Kill, error) {
	rows, err := s.Pool.Query(ctx, `SELECT scope, reason, actor, updated_at FROM kill_switch ORDER BY scope`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Kill
	for rows.Next() {
		var k Kill
		if err := rows.Scan(&k.Scope, &k.Reason, &k.Actor, &k.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, k)
	}
	return out, rows.Err()
}

func (s *SQLBook) Audit(ctx context.Context) ([]AuditEntry, error) {
	rows, err := s.Pool.Query(ctx, `SELECT at, actor, action, target, detail FROM audit_log ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []AuditEntry
	for rows.Next() {
		var e AuditEntry
		if err := rows.Scan(&e.At, &e.Actor, &e.Action, &e.Target, &e.Detail); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *SQLBook) append(ctx context.Context, e AuditEntry) error {
	_, err := s.Pool.Exec(ctx, `
		INSERT INTO audit_log (at, actor, action, target, detail)
		VALUES ($1, $2, $3, $4, $5)`, e.At, e.Actor, e.Action, e.Target, e.Detail)
	return err
}
