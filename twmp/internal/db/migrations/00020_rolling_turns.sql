-- +goose Up
-- How a game hands out turns (docs/server.md, "Rolling turns"). 'classic'
-- is 1.03d's own: a day's turns on a trader's first call of each day.
-- 'rolling' patches that refill out (internal/tw103d/fixes, mode
-- rolling-turns, listed in fixes) and twmp adds turns as hours pass,
-- grant_hours at a time, up to bank_days days' worth. The patch is in
-- the game's programs from its Big Bang, so the mode never changes.
ALTER TABLE universes ADD COLUMN turn_mode text NOT NULL DEFAULT 'classic'
    CHECK (turn_mode IN ('classic', 'rolling'));
ALTER TABLE universes ADD COLUMN bank_days integer NOT NULL DEFAULT 2
    CHECK (bank_days BETWEEN 1 AND 3);
ALTER TABLE universes ADD COLUMN grant_hours integer NOT NULL DEFAULT 1
    CHECK (grant_hours IN (1, 4, 24));
-- Rolling turns don't come in days, so a rolling game's day (EXTERN,
-- idle deletion) turns at midnight, never when everyone's done.
ALTER TABLE universes ADD CONSTRAINT universes_rolling_midnight
    CHECK (turn_mode = 'classic' OR day_ends = 'midnight');

-- The time the member's turns were last counted up to; NULL until the
-- first call that finds their trader.
ALTER TABLE universe_members ADD COLUMN turns_granted_at timestamptz;

-- +goose Down
-- Migrations are additive only; there is no going back.
