-- +goose Up
-- Win conditions (twmp/internal/victory, docs/victories.md). A game with
-- rules has an end date; games made before them have neither and play on.
ALTER TABLE universes ADD COLUMN victory jsonb;      -- victory.Rules; NULL: no wins
ALTER TABLE universes ADD COLUMN ends_at timestamptz;
ALTER TABLE universes ADD COLUMN ended_at timestamptz;

-- For each member and each win that is on: their progress at the last
-- census of the game's files, what the checks remember (victory.State),
-- and their wealth then, which breaks a tie on the end date.
CREATE TABLE victory_progress (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    win         text NOT NULL,
    share       double precision NOT NULL DEFAULT 0,
    state       jsonb NOT NULL DEFAULT '{}',
    wealth      bigint NOT NULL DEFAULT 0,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id, win)
);

-- What everyone in the game is told: warnings, targets met, wins and
-- the end date's result, in the Daily Log's voice.
CREATE TABLE game_bulletins (
    id          bigserial PRIMARY KEY,
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    win         text NOT NULL DEFAULT '',
    kind        text NOT NULL,
    text        text NOT NULL,
    created_at  timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX game_bulletins_recent ON game_bulletins (universe_id, created_at DESC);

-- How the game ended: a win, or who led on the end date. winner_id is
-- NULL when nobody did.
CREATE TABLE game_results (
    universe_id uuid PRIMARY KEY REFERENCES universes (id) ON DELETE CASCADE,
    winner_id   uuid REFERENCES users (id) ON DELETE SET NULL,
    win         text NOT NULL DEFAULT '',
    how         text NOT NULL CHECK (how IN ('won', 'end_date')),
    share       double precision NOT NULL DEFAULT 0,
    text        text NOT NULL,
    decided_at  timestamptz NOT NULL DEFAULT now()
);

-- +goose Down
-- Migrations are additive only; there is no going back.
