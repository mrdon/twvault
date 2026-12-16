-- +goose Up
-- Keep playing or end the game (docs/victories.md, "When a game is
-- won"): a win, or the end date's settling, records the result and waits
-- for the game's owner to choose. choice is NULL until then; 'keep'
-- plays on with the result kept, 'end' closes the game (universes.
-- ended_at). Results from before this were ended on the spot: their
-- games' ended_at is set, which is what counts.
--
-- day is the game's day number at the result; ending is what the
-- endings show (twmp/internal/ending.Facts, JSON), taken from the census
-- at the result: the end-of-game exception to fog of war.
ALTER TABLE game_results ADD COLUMN choice text CHECK (choice IN ('keep', 'end'));
ALTER TABLE game_results ADD COLUMN chosen_by uuid REFERENCES users (id) ON DELETE SET NULL;
ALTER TABLE game_results ADD COLUMN chosen_at timestamptz;
ALTER TABLE game_results ADD COLUMN day integer;
ALTER TABLE game_results ADD COLUMN ending jsonb;

-- The last census's traders as the endings need them (victory.brief),
-- so settling at the end date, which has no census of its own, can
-- tell of them. Referee-private: only the endings read it, once the
-- game has a result.
CREATE TABLE victory_briefs (
    universe_id uuid PRIMARY KEY REFERENCES universes (id) ON DELETE CASCADE,
    brief       jsonb NOT NULL,
    taken_at    timestamptz NOT NULL DEFAULT now()
);

-- Which result's ending each member has seen (by its decided_at), so
-- the game page plays it once by itself; a later result (after a load)
-- plays again.
CREATE TABLE game_ending_views (
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    decided_at  timestamptz NOT NULL,
    seen_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, user_id)
);

-- +goose Down
-- Migrations are additive only; there is no going back.
