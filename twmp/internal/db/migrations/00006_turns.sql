-- +goose Up
-- Playing a universe (internal/turns). One player at a time holds its
-- turn: a lease that expires unless the live session keeps refreshing
-- it, so a crash or restart never leaves a universe locked for good.
-- token tells this holder's writes from a later one's after a takeover.
CREATE TABLE universe_turns (
    universe_id uuid PRIMARY KEY REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    token       uuid NOT NULL,
    taken_at    timestamptz NOT NULL DEFAULT now(),
    expires_at  timestamptz NOT NULL
);

-- Each turn ends with a new write-once snapshot blob,
-- universes/<id>/snap-<seq>.zip. latest_blob names the newest (NULL:
-- still initial_blob); snapshot_seq hands out the numbers, never reused.
ALTER TABLE universes ADD COLUMN latest_blob text;
ALTER TABLE universes ADD COLUMN snapshot_seq integer NOT NULL DEFAULT 0;

-- +goose Down
-- Migrations are additive only; there is no going back.
