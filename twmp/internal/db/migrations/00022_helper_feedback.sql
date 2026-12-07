-- +goose Up
-- Feedback typed into the box under the play page's terminal, offered
-- only to browsers on the local network (docs/helper.md, "Feedback for
-- agents"). Each row is one submission: the words, and in state a
-- snapshot of what the page and the server knew then (the screen, the
-- helper's View, its recent events), so an agent can read it later and
-- fix what it points at. state is capped by the web app (feedback.MaxState).
CREATE TABLE helper_feedback (
    id          bigserial PRIMARY KEY,
    created_at  timestamptz NOT NULL DEFAULT now(),
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    universe_id uuid REFERENCES universes (id) ON DELETE SET NULL,
    layout      text NOT NULL DEFAULT '',
    skin        text NOT NULL DEFAULT '',
    body        text NOT NULL,
    state       jsonb NOT NULL DEFAULT '{}'
);
CREATE INDEX helper_feedback_created ON helper_feedback (created_at DESC);

-- +goose Down
-- Migrations are additive only; there is no going back.
