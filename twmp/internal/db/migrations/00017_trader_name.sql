-- +goose Up
-- The name a member's trader plays under (the game's caller name), fixed
-- when they join. 1.03d knows a trader only by that name, so rebuilding
-- it from users.handle each turn made a renamed player a stranger in
-- every game they had joined.
ALTER TABLE universe_members ADD COLUMN trader_name text;

-- +goose StatementBegin
CREATE FUNCTION trader_name_of(uid uuid) RETURNS text LANGUAGE sql STABLE AS $$
    SELECT coalesce(nullif(handle, ''), nullif(display_name, ''), 'Player') FROM users WHERE id = uid
$$;

-- Every way in (join, a new game's owner, tests) gets the name the
-- player had then, without each insert repeating the rule.
CREATE FUNCTION universe_members_name() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    IF NEW.trader_name IS NULL THEN
        NEW.trader_name := trader_name_of(NEW.user_id);
    END IF;
    RETURN NEW;
END
$$;
-- +goose StatementEnd

CREATE TRIGGER universe_members_name BEFORE INSERT ON universe_members
    FOR EACH ROW EXECUTE FUNCTION universe_members_name();

UPDATE universe_members SET trader_name = trader_name_of(user_id);
ALTER TABLE universe_members ALTER COLUMN trader_name SET NOT NULL;

-- +goose Down
DROP TRIGGER IF EXISTS universe_members_name ON universe_members;
DROP FUNCTION IF EXISTS universe_members_name();
DROP FUNCTION IF EXISTS trader_name_of(uuid);
ALTER TABLE universe_members DROP COLUMN trader_name;
