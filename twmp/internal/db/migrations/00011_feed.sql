-- +goose Up
-- The game's feed (internal/news): what 1.03d shows every player alike,
-- so any member may see it. After each turn a short visit on a throwaway
-- copy of the saved game logs in as that turn's player and reads the
-- Daily Journal shown at login and the trader rankings (docs/events.md:
-- news, rankings). Nothing is read from the game's data files.

-- One Daily Journal entry. The journal only grows during a day, and every
-- visit shows the whole day's, so an entry is its place in its day.
CREATE TABLE game_news (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    day         text NOT NULL,    -- the journal's stardate, as the game wrote it
    idx         integer NOT NULL, -- the entry's place in that day's journal
    kind        text NOT NULL DEFAULT '',
    who         text NOT NULL DEFAULT '',
    text        text NOT NULL,
    seen_at     timestamptz NOT NULL DEFAULT now(),
    UNIQUE (universe_id, day, idx)
);
CREATE INDEX game_news_recent ON game_news (universe_id, seen_at DESC, idx DESC);

-- The trader rankings as listed after a turn, so a player can see how
-- they moved since their own last turn.
CREATE TABLE game_standings (
    id          uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    -- The player whose turn it followed.
    user_id     uuid REFERENCES users (id) ON DELETE SET NULL,
    traders     jsonb NOT NULL,
    taken_at    timestamptz NOT NULL DEFAULT now()
);
CREATE INDEX game_standings_recent ON game_standings (universe_id, taken_at DESC);
CREATE INDEX game_standings_player ON game_standings (universe_id, user_id, taken_at DESC);

-- A highlight its player chose to show the game: every member sees it in
-- the feed, and anyone sees it on a public game. NULL: not published.
ALTER TABLE highlights ADD COLUMN published_at timestamptz;
CREATE INDEX highlights_published ON highlights (universe_id, published_at DESC)
    WHERE published_at IS NOT NULL;

-- +goose Down
-- Migrations are additive only; there is no going back.
