-- +goose Up
-- Every turn is recorded (internal/replays): a write-once recording blob,
-- universes/<id>/rec-<seq>.twrec, next to the snapshot the turn saved
-- (snap-<seq>.zip). Replaying it once when the turn ends checks it and
-- tags the highlights; its screen output, timed, is kept as another blob
-- (screen_key) for the replay viewer and clips.
CREATE TABLE turn_recordings (
    id            uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    universe_id   uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id       uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    snapshot_seq  integer NOT NULL,
    recording_key text NOT NULL UNIQUE,
    bytes         bigint NOT NULL,
    started_at    timestamptz NOT NULL,
    ended_at      timestamptz NOT NULL DEFAULT now(),
    -- Set once the recording has been replayed and tagged.
    screen_key    text,
    duration_ms   bigint,
    tagged_at     timestamptz,
    -- Why the replay failed (e.g. it diverged); not retried.
    tag_error     text,
    UNIQUE (universe_id, snapshot_seq)
);
CREATE INDEX turn_recordings_player ON turn_recordings (universe_id, user_id, ended_at DESC);
CREATE INDEX turn_recordings_untagged ON turn_recordings (ended_at) WHERE tagged_at IS NULL AND tag_error IS NULL;

-- Key moments tagged from a recording's events (docs/events.md). Times
-- are on the game's clock from the recording's start: play from start_ms,
-- the moment shows at at_ms. Only the recording's player sees them while
-- the game runs (fog of war).
CREATE TABLE highlights (
    id           uuid PRIMARY KEY DEFAULT gen_random_uuid(),
    recording_id uuid NOT NULL REFERENCES turn_recordings (id) ON DELETE CASCADE,
    universe_id  uuid NOT NULL REFERENCES universes (id) ON DELETE CASCADE,
    user_id      uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind         text NOT NULL,
    text         text NOT NULL,
    seq          integer NOT NULL, -- the event stream's turn
    start_ms     bigint NOT NULL,
    at_ms        bigint NOT NULL,
    end_ms       bigint NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    -- The rendered GIF, a write-once blob made on first request.
    gif_key      text,
    -- A public share link: SHA-256 of its token (only the hash is kept;
    -- the player sees the link once). NULL: not shared, or revoked.
    share_hash   bytea UNIQUE,
    shared_at    timestamptz,
    UNIQUE (recording_id, seq, kind)
);
CREATE INDEX highlights_player ON highlights (universe_id, user_id, created_at DESC);

-- +goose Down
-- Migrations are additive only; there is no going back.
