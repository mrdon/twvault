-- +goose Up
-- The public score (docs/victories.md, "Score"): while a game is live,
-- each trader's score total, rounded to the nearest 100, published once
-- a game day from the day's last census, so the game page shows it
-- without reading the census. A narrow exception to the fog of war:
-- no parts, nothing more often than daily.
--
-- day is the day number as the stats count them (dates with a census,
-- in order); game_date 1.03d's own date and seq the save of the census
-- published: the page reads the latest on the current timeline, so a
-- load leaves out what it undid. scores is [{"name", "rival", "score"}].
--
-- Time on/off needs no data change: it is stored as the old "No end
-- date" (victory->>'endless'), so a game with an end date has Time on
-- and one without has it off.
CREATE TABLE game_scores (
    universe_id  uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    day          integer NOT NULL,
    game_date    integer NOT NULL,
    seq          integer NOT NULL,
    scores       jsonb NOT NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (universe_id, day)
);

-- +goose Down
-- Migrations are additive only; there is no going back.
