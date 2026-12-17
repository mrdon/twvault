-- +goose Up
-- What a held turn is doing: 'playing' while its player's session runs,
-- 'saving' once it has ended and the lease is held only for the work
-- after (the save, the referee, the rivals' slice). The game's pages
-- show "Saving..." then, not the player as on. A lease taken by
-- anything other than a call (a fast forward, a save loaded) stays
-- 'playing', as all leases read before this column.
ALTER TABLE universe_turns ADD COLUMN phase text NOT NULL DEFAULT 'playing'
    CHECK (phase IN ('playing', 'saving'));

-- +goose Down
ALTER TABLE universe_turns DROP COLUMN phase;
