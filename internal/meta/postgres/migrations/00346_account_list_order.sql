-- quader:phase expand
--
-- The administrators' list of all service accounts is in the order of the names it shows (Q-UI-2604). A stored name is <name>,
-- <project>/<name> or <project>/<repository>/<name>, so its own order is the project's.
--
-- account_list_key is the place of a stored name in that list: the last part, then the project, then the repository, an account of the
-- instance before a project's of its name. The parts end in U+0001, which sorts before every character of a name, so that "web" comes
-- before "web-a" as it does alone.
CREATE FUNCTION account_list_key(name text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT split_part(name, '/', -1) || chr(1) || replace(left(name, -char_length(split_part(name, '/', -1))), '/', chr(1))
$$;

CREATE INDEX principal_account_list ON principal (account_list_key(name)) WHERE kind = 'service_account';
