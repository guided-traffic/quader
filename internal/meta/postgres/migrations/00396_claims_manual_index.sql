-- quader:phase expand
--
-- What a statement needs that asks which claims can cover one name (repositories-and-proxy.md Q-REPO-747, vulnerability-scanning.md
-- Q-VULN-24480): the manual claims and the name's exact claim. An automatic claim is one exact name, so it reads no other of them.
--
-- 1. The manual claims of a repository, in the order of their patterns, without a visit to its automatic ones.
CREATE INDEX namespace_claims_manual ON namespace_claims (repo_id, pattern) WHERE source = 'manual';

-- 2. The pattern of the exact claim of a normalized name, as namespace_claims stores it: a `\`, `*` or `?` of the name carries a
--    backslash. The backslash goes first, or it would double the ones the other two add. The Go twin is exactClaim of
--    internal/repository/routing.go. The planner writes it into the statement, so the primary key serves c.pattern = claim_exact(name).
CREATE FUNCTION claim_exact(name text) RETURNS text
    LANGUAGE sql IMMUTABLE STRICT PARALLEL SAFE AS $$
  SELECT replace(replace(replace(name, chr(92), chr(92) || chr(92)), '*', chr(92) || '*'), '?', chr(92) || '?')
$$;
