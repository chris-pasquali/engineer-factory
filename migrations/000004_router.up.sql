-- M5 router: provider catalog and task routing fields.

ALTER TABLE task ADD COLUMN IF NOT EXISTS difficulty INT;
ALTER TABLE task ADD COLUMN IF NOT EXISTS tier TEXT;

CREATE TABLE IF NOT EXISTS provider (
    name            TEXT PRIMARY KEY,
    kind            TEXT NOT NULL,
    self_hosted     BOOLEAN NOT NULL DEFAULT false,
    zero_retention  BOOLEAN NOT NULL DEFAULT false,
    no_training     BOOLEAN NOT NULL DEFAULT false,
    approved        BOOLEAN NOT NULL DEFAULT false,
    enabled         BOOLEAN NOT NULL DEFAULT true
);

INSERT INTO provider (name, kind, self_hosted, zero_retention, no_training, approved, enabled)
VALUES
    ('anthropic', 'anthropic', false, true, true, true, true),
    ('openai', 'openai', false, true, true, true, true),
    ('openai-compatible', 'openai-compatible', false, false, false, false, true),
    ('ollama', 'ollama', true, true, true, true, true)
ON CONFLICT (name) DO NOTHING;
