-- +goose Up
-- A game's saves (twmp/internal/saves; docs/server.md, "Saves"): one
-- row per snapshot blob, written in the transaction that makes it the
-- game's latest, so the owner can list them and load one. seq is the
-- blob's (snap-<seq>.zip), 0 for the Big Bang's initial blob. state is
-- what the database held about the game's timeline as that save stood
-- (the day's clock, members' turns and days, rivals' clocks, progress
-- toward the wins, the result), which a load puts back; NULL for none.
-- kind says what saved it: a player's call, a call salvaged after a
-- crash, the rivals' moves after a call, a fast forward, the Big Bang.
CREATE TABLE universe_snapshots (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    seq         integer NOT NULL,
    blob_key    text NOT NULL,
    kind        text NOT NULL CHECK (kind IN ('call', 'salvage', 'rivals', 'forward', 'bang')),
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    game_day    date,
    saved_at    timestamptz NOT NULL DEFAULT now(),
    state       jsonb,
    -- The owner's name for it, so it's easy to find.
    label       text CHECK (length(label) <= 60),
    labelled_at timestamptz,
    -- When it was last loaded, and by whom.
    loaded_at   timestamptz,
    loaded_by   uuid REFERENCES users (id) ON DELETE SET NULL,
    PRIMARY KEY (universe_id, seq)
);
CREATE INDEX universe_snapshots_time ON universe_snapshots (universe_id, saved_at);

-- +goose Down
-- Migrations are additive only; there is no going back.
