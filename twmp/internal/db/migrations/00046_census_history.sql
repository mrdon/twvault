-- +goose Up
-- The end-of-game stats (twmp/internal/victory, stats*.go; docs/victories.md,
-- "Stats"): every census the referee takes, every trader's numbers, so
-- once the game is over its page can chart them day by day. It reads
-- every trader, so nothing shows it while the game is live.
--
-- seq is the save the census was taken at (universe_snapshots.seq):
-- the page reads only the rows of saves on the current timeline (back
-- from the latest save, through each load's loaded_from), so loading a
-- save leaves out what it undid, and loading a later save back brings
-- it back. game_date is 1.03d's own day count (census.Day);
-- the page numbers days by the dates with a census, as days played
-- counts dates with a saved call. traders is one object per trader
-- (stats_history.go), territory the sectors with a trader's fighters
-- as [sector, record number] pairs. backfilled marks rows read from old
-- saves rather than taken live.
CREATE TABLE census_history (
    id          bigserial PRIMARY KEY,
    universe_id uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    seq         integer NOT NULL,
    game_date   integer NOT NULL,
    taken_at    timestamptz NOT NULL DEFAULT now(),
    backfilled  boolean NOT NULL DEFAULT false,
    traders     jsonb NOT NULL,
    territory   jsonb NOT NULL
);
CREATE INDEX census_history_universe ON census_history (universe_id, seq);

-- One row per game whose stats were first viewed: the backfill from
-- its saves has run (it runs once), and the warp map with its layout
-- for the territory view ({"warps": [[a, b], ...], "xy": [[x, y], ...]}).
CREATE TABLE game_stats_maps (
    universe_id uuid PRIMARY KEY REFERENCES universes (id) ON DELETE CASCADE,
    made_at     timestamptz NOT NULL DEFAULT now(),
    map         jsonb
);

-- +goose Down
-- Migrations are additive only; there is no going back.
