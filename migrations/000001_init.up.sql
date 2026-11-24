-- Schema v1 — Phase 1 subset (M1)
-- Single-tenant: Chris solo.

CREATE EXTENSION IF NOT EXISTS pgcrypto;

CREATE TABLE IF NOT EXISTS tenant (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS "user" (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenant(id),
    email           TEXT NOT NULL UNIQUE,
    role            TEXT NOT NULL CHECK (role IN ('operator', 'developer', 'viewer')),
    api_token_hash  TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS repo (
    id                  UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id           UUID NOT NULL REFERENCES tenant(id),
    github_id           BIGINT,
    full_name           TEXT NOT NULL,
    classification      TEXT NOT NULL DEFAULT 'confidential'
                        CHECK (classification IN ('public', 'internal', 'confidential', 'restricted')),
    allow_cursor_cloud  BOOLEAN NOT NULL DEFAULT false,
    factory_yaml_rev    TEXT,
    readiness           JSONB,
    created_at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS provider (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id       UUID NOT NULL REFERENCES tenant(id),
    kind            TEXT NOT NULL,
    base_url        TEXT,
    data_policy     JSONB NOT NULL DEFAULT '[]'::jsonb,
    price_book_rev  TEXT,
    enabled         BOOLEAN NOT NULL DEFAULT true,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE TABLE IF NOT EXISTS task (
    id                      UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    tenant_id               UUID NOT NULL REFERENCES tenant(id),
    repo_id                 UUID REFERENCES repo(id),
    type                    TEXT NOT NULL DEFAULT 'chore',
    status                  TEXT NOT NULL DEFAULT 'received',
    external_ref            TEXT,
    title                   TEXT NOT NULL,
    body                    TEXT NOT NULL DEFAULT '',
    budget_cap_usd          NUMERIC(12,4),
    workflow_rev            TEXT,
    classification_snapshot TEXT NOT NULL DEFAULT 'confidential',
    pr_url                  TEXT,
    temporal_workflow_id    TEXT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX IF NOT EXISTS task_repo_external_ref_uidx
    ON task (repo_id, external_ref)
    WHERE external_ref IS NOT NULL AND repo_id IS NOT NULL;

CREATE INDEX IF NOT EXISTS task_status_idx ON task (status);
CREATE INDEX IF NOT EXISTS task_created_at_idx ON task (created_at DESC);

CREATE TABLE IF NOT EXISTS run (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id         UUID NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    role            TEXT NOT NULL DEFAULT 'implementer',
    profile_rev     TEXT,
    tier            TEXT,
    status          TEXT NOT NULL DEFAULT 'pending',
    cost_estimated  NUMERIC(12,6) NOT NULL DEFAULT 0,
    branch          TEXT,
    adapter         TEXT,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS run_task_id_idx ON run (task_id);

CREATE TABLE IF NOT EXISTS task_event (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id     UUID NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    type        TEXT NOT NULL,
    actor       TEXT NOT NULL,
    payload     JSONB NOT NULL DEFAULT '{}'::jsonb,
    at          TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS task_event_task_id_idx ON task_event (task_id, at);

CREATE TABLE IF NOT EXISTS usage_ledger (
    id              UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id         UUID NOT NULL,
    run_id          UUID NOT NULL,
    model           TEXT NOT NULL,
    input_tokens    BIGINT NOT NULL DEFAULT 0,
    output_tokens   BIGINT NOT NULL DEFAULT 0,
    cost_usd        NUMERIC(12,6) NOT NULL DEFAULT 0,
    cost_source     TEXT NOT NULL CHECK (cost_source IN ('gateway', 'self_reported', 'estimated')),
    price_book_rev  TEXT NOT NULL DEFAULT 'v0',
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS usage_ledger_run_id_idx ON usage_ledger (run_id);
CREATE INDEX IF NOT EXISTS usage_ledger_task_id_idx ON usage_ledger (task_id);

-- Seed single tenant + Chris operator (token hash set at boot from FACTORY_ADMIN_TOKEN).
INSERT INTO tenant (id, name)
VALUES ('00000000-0000-0000-0000-000000000001', 'chris')
ON CONFLICT (id) DO NOTHING;

INSERT INTO "user" (id, tenant_id, email, role)
VALUES (
    '00000000-0000-0000-0000-000000000002',
    '00000000-0000-0000-0000-000000000001',
    'chris@example.com',
    'operator'
)
ON CONFLICT (email) DO NOTHING;
