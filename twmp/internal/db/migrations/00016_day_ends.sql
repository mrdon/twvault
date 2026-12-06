-- +goose Up
-- When a game's day ends (docs/server.md, "When the day ends"). By
-- default at the host's midnight, as on a BBS. With 'all_done' the day
-- ends once every player is done (out of turns, destroyed, or pressed
-- Done for today), or day_hours after it began, whichever comes first:
-- twmp then keeps the game's calendar itself, pinned to game_day.
ALTER TABLE universes ADD COLUMN day_ends text NOT NULL DEFAULT 'midnight'
    CHECK (day_ends IN ('midnight', 'all_done'));
ALTER TABLE universes ADD COLUMN day_hours integer NOT NULL DEFAULT 24
    CHECK (day_hours BETWEEN 1 AND 168);
-- The game's date while day_ends is 'all_done'; NULL until the first
-- turn reads it from the game.
ALTER TABLE universes ADD COLUMN game_day date;
ALTER TABLE universes ADD COLUMN day_started_at timestamptz;

-- The game day the member finished. They are done for today while it
-- equals the universe's game_day.
ALTER TABLE universe_members ADD COLUMN done_day date;

-- +goose Down
-- Migrations are additive only; there is no going back.
