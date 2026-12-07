-- +goose Up
-- Computer rivals (twmp/internal/rivals; docs/server.md, "Rivals"). A
-- game's creator adds them when making it; they can't be added or
-- removed later. They play only right after a human's turn is saved.

-- The seed every rival's choices in the game are drawn from, so the
-- same game plays the same way. rival_cursor is how far the order
-- rivals go in has turned (rivals.Order), so one skipped for time goes
-- first next.
ALTER TABLE universes ADD COLUMN rival_seed bigint NOT NULL
    DEFAULT (floor(random() * 4611686018427387903))::bigint;
ALTER TABLE universes ADD COLUMN rival_cursor integer NOT NULL DEFAULT 0;

-- One row per rival. slot 0-9 is both its order and the cap of ten per
-- game. preset is a rivals.Presets key; the dials, when set, override
-- the preset's. last_run_at is when its rolling-turns grant was last
-- counted up to (NULL before its first run).
CREATE TABLE universe_rivals (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    slot        integer NOT NULL CHECK (slot BETWEEN 0 AND 9),
    name        text NOT NULL CHECK (length(name) BETWEEN 2 AND 20),
    preset      text NOT NULL,
    boldness    smallint CHECK (boldness BETWEEN 0 AND 10),
    forgiveness smallint CHECK (forgiveness BETWEEN 0 AND 10),
    loyalty     smallint CHECK (loyalty BETWEEN 0 AND 10),
    chattiness  smallint CHECK (chattiness BETWEEN 0 AND 10),
    last_run_at timestamptz,
    -- Why its last slice failed, and when: it sits out a while, then
    -- goes last, so it can't keep the others from playing.
    last_error    text,
    last_error_at timestamptz,
    created_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, slot)
);
-- 1.03d finds a trader by name, ignoring case.
CREATE UNIQUE INDEX universe_rivals_name ON universe_rivals (universe_id, lower(name));

-- A rival's progress toward the wins, as victory_progress is a member's:
-- rivals race for the same wins as players.
CREATE TABLE rival_victory_progress (
    universe_id uuid NOT NULL,
    slot        integer NOT NULL,
    win         text NOT NULL,
    share       double precision NOT NULL DEFAULT 0,
    state       jsonb NOT NULL DEFAULT '{}',
    wealth      bigint NOT NULL DEFAULT 0,
    updated_at  timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, slot, win),
    FOREIGN KEY (universe_id, slot) REFERENCES universe_rivals (universe_id, slot) ON DELETE CASCADE
);

-- A game a rival won (or led on its end date) has no winner_id: this
-- names it instead.
ALTER TABLE game_results ADD COLUMN winner_rival text;

-- +goose Down
-- Migrations are additive only; there is no going back.
