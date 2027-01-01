-- The statements of the facts of the roles a remote Ansible Galaxy repository read (internal/formatdata/ansible; R-ANS-056): the table
-- ansible_roles of migration ansible_roles, and ansible_role_archives of the migration of its name. A time travels as the column's own
-- type: the tables are read and written by this package alone.
-- role_id compares byte by byte, a package's name by the database's collation: the two are joined in the name's, which its index has.

-- name: AnsibleRolesPut :exec
-- Records the facts of the roles of a lookup in the transaction that stores it. A role with a row keeps its README and the state of
-- it; a lookup that names another commit than the one the README was fetched for leaves the state as it is, and the format asks again.
-- a_words, b_words and c_words are the folded words of the owner and name, of the tags and of the description (RoleSearch, Q-HA-511),
-- of which the row's search vector is built (R-ANS-057). remote_url is the repository's address the roles were read at (Q-REPO-206370).
INSERT INTO ansible_roles (repo_id, role_id, owner, name, description, github_user, github_repo, github_branch, tags, dependencies,
                           downloads, commit_sha, imported_at, remote_url, search)
SELECT sqlc.arg(repo_id)::bigint, (sqlc.arg(ids)::text[])[i], (sqlc.arg(owners)::text[])[i], (sqlc.arg(names)::text[])[i],
       (sqlc.arg(descriptions)::text[])[i], (sqlc.arg(github_users)::text[])[i], (sqlc.arg(github_repos)::text[])[i],
       (sqlc.arg(github_branches)::text[])[i], ((sqlc.arg(tags)::text[])[i])::jsonb, ((sqlc.arg(dependencies)::text[])[i])::jsonb,
       NULLIF((sqlc.arg(downloads)::bigint[])[i], -1), (sqlc.arg(commits)::text[])[i],
       NULLIF((sqlc.arg(imported)::text[])[i], '')::timestamptz, sqlc.arg(remote_url)::text,
       setweight(to_tsvector('simple'::regconfig, (sqlc.arg(a_words)::text[])[i]), 'A')
       || setweight(to_tsvector('simple'::regconfig, (sqlc.arg(b_words)::text[])[i]), 'B')
       || setweight(to_tsvector('simple'::regconfig, (sqlc.arg(c_words)::text[])[i]), 'C')
  FROM generate_series(1, cardinality(sqlc.arg(ids)::text[])) AS i
ON CONFLICT (repo_id, role_id) DO UPDATE
   SET owner = EXCLUDED.owner, name = EXCLUDED.name, description = EXCLUDED.description, github_user = EXCLUDED.github_user,
       github_repo = EXCLUDED.github_repo, github_branch = EXCLUDED.github_branch, tags = EXCLUDED.tags,
       dependencies = EXCLUDED.dependencies, downloads = EXCLUDED.downloads, commit_sha = EXCLUDED.commit_sha,
       imported_at = EXCLUDED.imported_at, recorded_at = now(), remote_url = EXCLUDED.remote_url, search = EXCLUDED.search;

-- name: AnsibleRoleGet :many
-- The facts of a role, and whether the repository holds a version of it, whose page shows them.
SELECT r.role_id, r.owner, r.name, r.description, r.github_user, r.github_repo, r.github_branch, r.tags, r.dependencies, r.downloads,
       r.commit_sha, r.imported_at, r.readme_state, r.readme_reason, r.readme_file, r.readme_commit, r.recorded_at,
       EXISTS (SELECT 1
                 FROM packages pk
                 JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
                WHERE pk.repo_id = r.repo_id AND pk.name = ('role/' || r.role_id) COLLATE "default") AS packaged
  FROM ansible_roles r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.role_id = sqlc.arg(role_id)::text;

-- name: AnsibleRoleNames :many
-- The owner and name of each of the roles that has facts, and whether they are current (formats/ansible.md Q-ANS-30180): recorded, or
-- confirmed by the upstream for the role's own document, within the last ttl_seconds, at the address the repository has (Q-REPO-206370).
SELECT r.role_id, r.owner, r.name,
       (greatest(r.recorded_at, e.validated_at) > now() - make_interval(secs => sqlc.arg(ttl_seconds)::integer)
        AND COALESCE(r.remote_url = c.config #>> '{remote,url}', false))::boolean AS current
  FROM ansible_roles r
  JOIN repositories c ON c.id = r.repo_id
  LEFT JOIN remote_cache_entries e
    ON e.repo_id = r.repo_id AND e.path = 'roles/' || r.role_id || '/role.json' AND e.variant = 'doc'
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.role_id = ANY (sqlc.arg(ids)::text[]);

-- name: AnsibleRoleReadmeSet :execrows
-- The README of a role and its state (none, queued, available, absent, unavailable with a reason); a role without a row is left alone.
UPDATE ansible_roles
   SET readme_state = sqlc.arg(state)::text, readme_reason = sqlc.arg(reason)::text, readme_file = sqlc.arg(file)::text,
       readme_html = sqlc.arg(html)::text, readme_commit = CASE WHEN sqlc.arg(state)::text = 'queued' THEN readme_commit ELSE commit_sha END
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND role_id = sqlc.arg(role_id)::text;

-- name: AnsibleRoleQueued :execrows
-- Marks the README of a role queued, keeping what it holds until the fetch answers.
UPDATE ansible_roles SET readme_state = 'queued'
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND role_id = sqlc.arg(role_id)::text;

-- name: AnsibleRoleViewRows :many
-- The facts the package screens read for the given generic versions of roles (R-ANS-056): the package of a role is "role/<id>".
SELECT pv.id AS version_id, pk.name AS package, r.role_id, r.owner, r.name, r.description, r.github_user, r.github_repo, r.github_branch,
       r.tags, r.dependencies, r.downloads, r.imported_at, r.readme_state, r.readme_reason, r.readme_file,
       CASE WHEN sqlc.arg(readme)::boolean THEN r.readme_html ELSE '' END::text AS readme_html
  FROM package_versions pv
  JOIN packages pk ON pk.id = pv.package_id
  JOIN ansible_roles r ON r.repo_id = pk.repo_id AND pk.name = ('role/' || r.role_id) COLLATE "default"
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: AnsibleRoleViewFind :many
-- The generic versions of roles of the repositories (by key) that match, each with its rank (0 to 999), by the rule of AnsibleViewFind
-- (R-ANS-057): with a query, every word of it begins a word of the role's owner and name (weight A), of its tags (B) or of its
-- description (C), ranked by ts_rank; with a keyword, its tags hold it (rank 0). The vector is the row's search column, built of folded
-- words when the row was written (Q-HA-511); a remote holds the rows of the roles a client looked up, no index of the upstream's, so they
-- are few beside its collections.
SELECT pv.id AS version_id,
       (CASE WHEN sqlc.arg(query)::text = '' THEN 0
             ELSE least(999, floor(1000 * ts_rank(ro.search, (SELECT prefix_tsquery(sqlc.arg(query)::text))))) END)::integer AS rank
  FROM ansible_roles ro
  JOIN repositories r ON r.id = ro.repo_id
  JOIN project p ON p.id = r.project_id
  JOIN packages pk ON pk.repo_id = ro.repo_id AND pk.name = ('role/' || ro.role_id) COLLATE "default"
  JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
 WHERE (p.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND ((sqlc.arg(query)::text <> '' AND ro.search @@ (SELECT prefix_tsquery(sqlc.arg(query)::text)))
        OR (sqlc.arg(keyword)::text <> '' AND ro.tags ? sqlc.arg(keyword)::text))
 ORDER BY pv.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: AnsibleRoleSearchPending :many
-- The roles without their search vector (rows a step added the column to or cleared, or a fixture inserted by SQL), at most max_rows:
-- the migration Job's fill (TextFolds,
-- Q-HA-511) folds their words in Go and writes them with AnsibleRoleSearchSet.
SELECT repo_id, role_id, owner, name, description, tags FROM ansible_roles WHERE search IS NULL ORDER BY repo_id, role_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: AnsibleRoleSearchSet :exec
-- The search vectors of the roles by key, built of the folded words side by side (a: owner and name, b: tags, c: description).
UPDATE ansible_roles ro
   SET search = setweight(to_tsvector('simple'::regconfig, f.a_words), 'A') || setweight(to_tsvector('simple'::regconfig, f.b_words), 'B')
                || setweight(to_tsvector('simple'::regconfig, f.c_words), 'C')
  FROM (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(role_ids)::text[]) AS role_id,
               unnest(sqlc.arg(a_words)::text[]) AS a_words, unnest(sqlc.arg(b_words)::text[]) AS b_words,
               unnest(sqlc.arg(c_words)::text[]) AS c_words) f
 WHERE ro.repo_id = f.repo_id AND ro.role_id = f.role_id;

-- name: AnsibleRolesPurge :execrows
-- The facts of one remote repository's roles (R-BAK-008): they go with its cache entries.
DELETE FROM ansible_roles WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: AnsibleRolesDropLookups :exec
-- The facts of the roles whose lookups the cache cleanup removes (storage.md R-STOR-045, Q-ANS-162), by the owner and the name each
-- lookup asked for, compared without case as the upstream does: owner_patterns and name_patterns are the anchored patterns of
-- textfold.Pattern side by side (R-HA-013). A role the repository holds a live version of (its package role/<id>) keeps its facts and
-- README: its pages show them. So does a role whose own document is stored, which gives its facts too.
DELETE FROM ansible_roles r
 USING (SELECT unnest(sqlc.arg(owner_patterns)::text[]) AS owner, unnest(sqlc.arg(name_patterns)::text[]) AS name) l
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.owner ~ l.owner AND r.name ~ l.name
   AND NOT EXISTS (SELECT 1
                     FROM packages pk
                     JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
                    WHERE pk.repo_id = r.repo_id AND pk.name = ('role/' || r.role_id) COLLATE "default")
   AND NOT EXISTS (SELECT 1
                     FROM remote_cache_entries e
                    WHERE e.repo_id = r.repo_id AND e.path = 'roles/' || r.role_id || '/role.json' AND e.variant = 'doc');

-- name: AnsibleRolesDropReadmes :exec
-- The READMEs of the roles whose content documents the cache cleanup removes (storage.md R-STOR-045, Q-ANS-162): the state is none
-- again, so the fill of the role's next archive asks for it. A role the repository holds a live version of keeps its README.
UPDATE ansible_roles r
   SET readme_state = 'none', readme_reason = '', readme_file = '', readme_html = '', readme_commit = ''
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.role_id = ANY (sqlc.arg(ids)::text[])
   AND NOT EXISTS (SELECT 1
                     FROM packages pk
                     JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
                    WHERE pk.repo_id = r.repo_id AND pk.name = ('role/' || r.role_id) COLLATE "default");

-- name: AnsibleRolesUnlist :exec
-- A lookup's answer replaces what an earlier one of the same owner and name said (formats/ansible.md Q-ANS-14850): the facts of the roles
-- of that owner and name it no longer lists go, but those of a role the repository holds a live version of, which are marked with
-- recorded_at '-infinity', the mark that no stored lookup names them any more, and go with the role's last archive. The patterns are those
-- of AnsibleRolesDropLookups.
WITH gone AS (
  SELECT r.role_id, EXISTS (SELECT 1
                              FROM packages pk
                              JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
                             WHERE pk.repo_id = r.repo_id AND pk.name = ('role/' || r.role_id) COLLATE "default") AS held
    FROM ansible_roles r
   WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.owner ~ sqlc.arg(owner_pattern)::text AND r.name ~ sqlc.arg(name_pattern)::text
     AND r.role_id <> ALL (sqlc.arg(listed)::text[])
), dropped AS (
  DELETE FROM ansible_roles r USING gone WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.role_id = gone.role_id AND NOT gone.held
)
UPDATE ansible_roles r SET recorded_at = '-infinity'
  FROM gone
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.role_id = gone.role_id AND gone.held;

-- name: AnsibleRolesUnheld :many
-- Those of the roles the repository holds no live version of, after a removal of role archives: the owner and name a lookup asks for them
-- by, whether a lookup that was stored last still named them, and the time their facts were recorded, for AnsibleRolesDropFacts.
SELECT r.role_id, r.owner, r.name, isfinite(r.recorded_at)::boolean AS listed, r.recorded_at::text AS recorded
  FROM ansible_roles r
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.role_id = ANY (sqlc.arg(ids)::text[])
   AND NOT EXISTS (SELECT 1
                     FROM packages pk
                     JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
                    WHERE pk.repo_id = r.repo_id AND pk.name = ('role/' || r.role_id) COLLATE "default")
 ORDER BY r.role_id;

-- name: AnsibleRolesDropFacts :exec
-- The facts and READMEs of roles whose last archive a removal took and no stored lookup names (formats/ansible.md Q-ANS-14850). recorded is
-- what AnsibleRolesUnheld read: facts a lookup recorded anew since then stay.
DELETE FROM ansible_roles r
 USING (SELECT unnest(sqlc.arg(ids)::text[]) AS role_id, unnest(sqlc.arg(recorded)::text[]) AS recorded) k
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.role_id = k.role_id AND r.recorded_at = k.recorded::timestamptz;

-- name: AnsibleRoleArchivePut :execrows
-- What the archive of a role version says of the role; nothing is written for the facts that are there already, read by the same generator,
-- nor for an archive that left the cache, or went into the trash, while the reindex read it.
INSERT INTO ansible_role_archives AS a (item_id, generator, min_ansible_version, licenses, platforms, doc, short_description, search_text,
                                        refused)
SELECT i.id, sqlc.arg(generator)::integer, sqlc.arg(min_ansible_version)::text, sqlc.arg(licenses)::jsonb, sqlc.arg(platforms)::jsonb,
       NULLIF(sqlc.arg(doc)::text, '')::jsonb, sqlc.arg(short_description)::text, sqlc.arg(search_text)::text,
       sqlc.arg(refused)::text
  FROM items i
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.trashed_at IS NULL
ON CONFLICT (item_id) DO UPDATE
   SET generator = EXCLUDED.generator, min_ansible_version = EXCLUDED.min_ansible_version, licenses = EXCLUDED.licenses,
       platforms = EXCLUDED.platforms, doc = EXCLUDED.doc, short_description = EXCLUDED.short_description,
       search_text = EXCLUDED.search_text, refused = EXCLUDED.refused, read_at = now()
 WHERE (a.generator, a.min_ansible_version, a.licenses, a.platforms, a.doc, a.short_description, a.search_text, a.refused)
       IS DISTINCT FROM (EXCLUDED.generator, EXCLUDED.min_ansible_version, EXCLUDED.licenses, EXCLUDED.platforms, EXCLUDED.doc,
                         EXCLUDED.short_description, EXCLUDED.search_text, EXCLUDED.refused);

-- name: AnsibleRoleArchiveViewRows :many
-- What the package screens read of the archives of the given generic versions of roles (R-ANS-056).
SELECT pv.id AS version_id, a.min_ansible_version, a.licenses, a.platforms
  FROM package_versions pv
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL
  JOIN ansible_role_archives a ON a.item_id = i.id
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: AnsibleRoleDocGet :many
-- The entry points of a role version (R-ANS-052, R-ANS-056), or the code refused of argument specs that could not be read; none for a
-- version whose archive names none. The entry is named by the role, by its id when the repository holds no facts of its lookup. matches says whether every term of a search finds it, by the rule of
-- AnsibleDocsTree.
WITH t AS MATERIALIZED (
  SELECT (sqlc.arg(patterns)::text[])[i] AS pattern, prefix_tsquery((sqlc.arg(word_queries)::text[])[i]) AS query
    FROM generate_series(1, cardinality(sqlc.arg(patterns)::text[])) AS i
), role AS (
  SELECT COALESCE(ro.name, split_part(pk.name, '/', 2))::text AS entry, a.doc, a.short_description, a.search_text, a.refused, a.read_at
    FROM packages pk
    JOIN package_versions pv ON pv.package_id = pk.id AND pv.version = sqlc.arg(version)::text AND pv.trashed_at IS NULL
    JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL
    JOIN ansible_role_archives a ON a.item_id = i.id AND (a.doc IS NOT NULL OR a.refused <> '')
    LEFT JOIN ansible_roles ro ON ro.repo_id = pk.repo_id AND pk.name = ('role/' || ro.role_id) COLLATE "default"
   WHERE pk.repo_id = sqlc.arg(repo_id)::bigint AND pk.name = sqlc.arg(name)::text
   LIMIT 1
)
SELECT entry, doc, short_description, refused, read_at,
       (NOT EXISTS (SELECT 1 FROM t WHERE NOT (entry ~ t.pattern
                                               OR COALESCE(to_tsvector('simple'::regconfig, search_text) @@ t.query, false))))::boolean AS matches
  FROM role;

-- name: AnsibleRoleArchivesStale :many
-- The step of the reindex of a remote for its roles (R-ANS-044): the cached archives after the checkpoint (an item's id) that were not read,
-- or were read by a generator older than the given one.
SELECT i.id AS item_id, pk.name, pv.version, i.path, i.blob_sha256 AS sha256, COALESCE(i.size, 0)::bigint AS size
  FROM packages pk
  JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
  JOIN items i ON i.version_id = pv.id AND i.trashed_at IS NULL AND i.blob_sha256 IS NOT NULL
  LEFT JOIN ansible_role_archives a ON a.item_id = i.id
 WHERE pk.repo_id = sqlc.arg(repo_id)::bigint AND pk.name LIKE 'role/%'
   AND i.id > sqlc.arg(after)::bigint
   AND (a.generator IS NULL OR a.generator < sqlc.arg(generator)::integer)
 ORDER BY i.id
 LIMIT sqlc.arg(row_limit)::integer;
