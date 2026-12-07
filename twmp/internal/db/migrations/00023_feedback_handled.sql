-- +goose Up
-- When a sysop or an agent marked a feedback entry handled (fixed, or
-- nothing to do), from /admin/feedback or `twmp feedback handle`. NULL
-- is open: the queue an agent works through.
ALTER TABLE helper_feedback ADD COLUMN handled_at timestamptz;
CREATE INDEX helper_feedback_open ON helper_feedback (id DESC) WHERE handled_at IS NULL;

-- +goose Down
-- Migrations are additive only; there is no going back.
