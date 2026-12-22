-- quader:phase expand
--
-- The administrators' list of users is in the order of the names it shows (Q-UI-2610): the display name where a user has one, else the
-- username, without regard to case, then the username. The two names stand in two tables, so the place is a column of its own.
--
-- display_fold is the display name folded in Go (textfold.Fold, Q-HA-511), written with it; `quader migrate` fills the rows stored
-- before this step. list_key is the place in the list, set by the triggers below, so no writer of a name can forget it. Its parts are
-- divided by U+0001, which sorts before every character of a name, and it ends in the username, so no two users share one. A row
-- without its fold stands where its display name as stored puts it.
CREATE FUNCTION user_list_key(display text, username text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT left(coalesce(nullif(display, ''), username), 256) || chr(1) || username
$$;

ALTER TABLE app_user
    ADD COLUMN display_fold text COLLATE "C",
    ADD COLUMN list_key     text COLLATE "C" NOT NULL DEFAULT '';
UPDATE app_user u SET list_key = user_list_key(u.display_name, p.name) FROM principal p WHERE p.id = u.principal_id;
CREATE UNIQUE INDEX app_user_list ON app_user (list_key);

CREATE FUNCTION app_user_list_key_set() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    NEW.list_key := user_list_key(coalesce(NEW.display_fold, NEW.display_name), (SELECT p.name FROM principal p WHERE p.id = NEW.principal_id));
    RETURN NEW;
END
$$;
CREATE TRIGGER app_user_list_key BEFORE INSERT OR UPDATE OF display_name, display_fold ON app_user
    FOR EACH ROW EXECUTE FUNCTION app_user_list_key_set();

CREATE FUNCTION app_user_list_key_rename() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE app_user u SET list_key = user_list_key(coalesce(u.display_fold, u.display_name), NEW.name) WHERE u.principal_id = NEW.id;
    RETURN NULL;
END
$$;
CREATE TRIGGER principal_user_list_key AFTER UPDATE OF name ON principal
    FOR EACH ROW WHEN (NEW.kind = 'user' AND OLD.name IS DISTINCT FROM NEW.name) EXECUTE FUNCTION app_user_list_key_rename();
