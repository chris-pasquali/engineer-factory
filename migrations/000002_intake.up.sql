-- M2 intake: task source fields, gates, repo uniqueness, webhook idempotency

ALTER TABLE repo
    ADD COLUMN IF NOT EXISTS default_branch TEXT NOT NULL DEFAULT 'main';

CREATE UNIQUE INDEX IF NOT EXISTS repo_full_name_uidx ON repo (full_name);

ALTER TABLE task ADD COLUMN IF NOT EXISTS requester TEXT;
ALTER TABLE task ADD COLUMN IF NOT EXISTS base_branch TEXT;
ALTER TABLE task ADD COLUMN IF NOT EXISTS source TEXT NOT NULL DEFAULT 'api';

CREATE TABLE IF NOT EXISTS gate (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    task_id     UUID NOT NULL REFERENCES task(id) ON DELETE CASCADE,
    type        TEXT NOT NULL,
    status      TEXT NOT NULL DEFAULT 'open'
                CHECK (status IN ('open', 'answered', 'expired', 'cancelled')),
    assignees   JSONB NOT NULL DEFAULT '[]'::jsonb,
    sla_at      TIMESTAMPTZ,
    decided_by  TEXT,
    decision    TEXT,
    comment     TEXT,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS gate_task_id_idx ON gate (task_id);
CREATE INDEX IF NOT EXISTS gate_status_idx ON gate (status);

CREATE TABLE IF NOT EXISTS webhook_delivery (
    delivery_id TEXT PRIMARY KEY,
    event       TEXT NOT NULL,
    received_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    outcome     TEXT NOT NULL
);
