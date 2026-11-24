-- M3 runner artifacts (transcripts, diffs, command logs) with 30-day expiry.

CREATE TABLE IF NOT EXISTS artifact (
    id          UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    run_id      UUID NOT NULL REFERENCES run(id) ON DELETE CASCADE,
    kind        TEXT NOT NULL CHECK (kind IN ('transcript', 'diff', 'command_log')),
    object_key  TEXT NOT NULL,
    expires_at  TIMESTAMPTZ NOT NULL,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE INDEX IF NOT EXISTS artifact_expires_at_idx ON artifact (expires_at);
CREATE INDEX IF NOT EXISTS artifact_run_id_idx ON artifact (run_id);
