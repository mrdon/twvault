-- +goose Up
-- A clip's share link stays copyable: the token itself is kept, as with
-- a game's invite link, so its player can see and copy the link any
-- time. share_hash is still what a link is looked up by, so links made
-- before this (hash only) keep working; their player sees no link until
-- they make a new one. NULL: not shared, revoked, or made before this.
ALTER TABLE highlights ADD COLUMN share_token text UNIQUE;

-- A player's own clips are highlights of kind 'clip' over a range they
-- chose in the replay viewer (internal/replays/clips.go). A clip is no
-- event's turn, so its seq comes from here, which keeps
-- UNIQUE (recording_id, seq, kind) out of the way of a second clip.
CREATE SEQUENCE highlight_clip_seq AS integer;

-- +goose Down
-- Migrations are additive only; there is no going back.
