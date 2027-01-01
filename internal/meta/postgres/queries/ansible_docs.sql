-- The statements of the documentation of Ansible Galaxy collections (R-ANS-033 to R-ANS-036, R-ANS-044, R-ANS-053, R-ANS-063). The tables
-- are ansible_doc_tables (ansible_version_docs, ansible_doc_entries, ansible_doc_files), ansible_doc_fetches, ansible_changelogs,
-- ansible_doc_fragments and ansible_role_specs. The documentation is derived data. ansible_role_specs has the argument specs of the roles
-- of a remote's cached archives (R-ANS-052): the reads join a role's to its entry of the upstream's documentation, which has no entry
-- points; a role the documentation does not list has no entry to join. In both classes a row with refused names a role whose specs could
-- not be read, and has no document.

-- name: AnsibleDocsDeleteVersion :execrows
-- The rows of a version go with their version row: the entries and files cascade.
DELETE FROM ansible_version_docs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleDocsInsertVersion :exec
INSERT INTO ansible_version_docs (repo_id, name, version, source, generator, entry_count, total_bytes, truncated, warnings, built_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(source)::text, sqlc.arg(generator)::integer,
        sqlc.arg(entry_count)::integer, sqlc.arg(total_bytes)::bigint, sqlc.arg(truncated)::boolean, sqlc.arg(warnings)::jsonb, now());

-- name: AnsibleDocsInsertEntry :exec
-- One entry. doc is the text of the JSON ('' for none), the readmes are '' for none.
INSERT INTO ansible_doc_entries (repo_id, name, version, content_type, content_name, short_description, has_docs, doc, readme_md, readme_html,
                                 search_text)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(content_type)::text, sqlc.arg(content_name)::text,
        sqlc.arg(short_description)::text, sqlc.arg(has_docs)::boolean, NULLIF(sqlc.arg(doc)::text, '')::jsonb,
        NULLIF(sqlc.arg(readme_md)::text, ''), NULLIF(sqlc.arg(readme_html)::text, ''), sqlc.arg(search_text)::text);

-- name: AnsibleDocsInsertFile :exec
INSERT INTO ansible_doc_files (repo_id, name, version, file_name, format, body)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(file_name)::text, sqlc.arg(format)::text,
        sqlc.arg(body)::text);

-- name: AnsibleDocsDeleteFetch :exec
DELETE FROM ansible_doc_fetches
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleDocsUpsertFetch :exec
INSERT INTO ansible_doc_fetches (repo_id, name, version, state, reason, updated_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(state)::text, sqlc.arg(reason)::text, now())
ON CONFLICT (repo_id, name, version) DO UPDATE SET state = EXCLUDED.state, reason = EXCLUDED.reason, updated_at = now();

-- name: AnsibleDocsGetFetch :one
-- fresh says that a queued row is younger than an hour; an older one counts as none (R-ANS-033).
SELECT state, reason, (updated_at > now() - interval '1 hour')::boolean AS fresh
  FROM ansible_doc_fetches
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleDocsGetVersion :one
-- The documentation row of a version. A generated row without an entry and without a file records that the archive yields none
-- (Q-ANS-167) and is not found: the version has no documentation.
SELECT d.source, d.generator, d.entry_count, d.total_bytes, d.truncated, d.warnings, d.built_at
  FROM ansible_version_docs d
 WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = sqlc.arg(name)::text AND d.version = sqlc.arg(version)::text
   AND (d.source <> 'generated' OR d.entry_count > 0
        OR EXISTS (SELECT 1 FROM ansible_doc_files f WHERE f.repo_id = d.repo_id AND f.name = d.name AND f.version = d.version));

-- name: AnsibleDocsTree :many
-- The entries of a version in type and name order. With has_terms every term must match the name (a substring in any case: patterns holds
-- textfold.Pattern of each term) or with every one of its words the start of a word of the search vector (word_queries:
-- textfold.PrefixQuery of each term, '' for a term without a letter or digit, read once per term by prefix_tsquery, 00287, Q-NPM-124).
-- Terms, patterns and queries side by side are parameters built by the caller; nothing of a term is ever put into query text (Q-ANS-67, Q-HA-511).
WITH t AS MATERIALIZED (
  SELECT (sqlc.arg(patterns)::text[])[i] AS pattern, prefix_tsquery((sqlc.arg(word_queries)::text[])[i]) AS query
    FROM generate_series(1, cardinality(sqlc.arg(patterns)::text[])) AS i
)
SELECT e.content_type, e.content_name, COALESCE(NULLIF(e.short_description, ''), s.short_description, '')::text AS short_description,
       (e.has_docs OR COALESCE(s.refused = '', false))::boolean AS has_docs
  FROM ansible_doc_entries e
  LEFT JOIN ansible_role_specs s ON e.content_type = 'role' AND s.repo_id = e.repo_id AND s.name = e.name AND s.version = e.version
                                AND s.role = e.content_name
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.name = sqlc.arg(name)::text AND e.version = sqlc.arg(version)::text
   AND (NOT sqlc.arg(has_terms)::boolean OR NOT EXISTS (
         SELECT 1 FROM t WHERE NOT (e.content_name ~ t.pattern OR COALESCE(e.search @@ t.query, false) OR COALESCE(s.search @@ t.query, false))))
 ORDER BY e.content_type, e.content_name
 LIMIT 5000;

-- name: AnsibleDocsTypeCounts :many
SELECT content_type, count(*)::integer AS entries
  FROM ansible_doc_entries
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
 GROUP BY content_type;

-- name: AnsibleDocsFileHeads :many
-- The first 16 KiB of each file: enough for the title (rows.DocFileTitle).
SELECT file_name, format, left(body, 16384)::text AS head
  FROM ansible_doc_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
 ORDER BY file_name;

-- name: AnsibleDocsGetEntry :one
-- One entry; a role's document is the one of its argument specs where the archive a remote cached has them (R-ANS-052). refused is the code
-- of specs that could not be read, '' else.
SELECT e.content_type, e.content_name, COALESCE(NULLIF(e.short_description, ''), s.short_description, '')::text AS short_description,
       (e.has_docs OR COALESCE(s.refused = '', false))::boolean AS has_docs, (CASE WHEN s.refused = '' THEN s.doc ELSE e.doc END)::jsonb AS doc, e.readme_md, e.readme_html, e.search_text,
       COALESCE(s.refused, '')::text AS refused
  FROM ansible_doc_entries e
  LEFT JOIN ansible_role_specs s ON e.content_type = 'role' AND s.repo_id = e.repo_id AND s.name = e.name AND s.version = e.version
                                AND s.role = e.content_name
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.name = sqlc.arg(name)::text AND e.version = sqlc.arg(version)::text
   AND e.content_type = sqlc.arg(content_type)::text AND e.content_name = sqlc.arg(content_name)::text;

-- name: AnsibleDocsGetFile :one
SELECT file_name, format, body
  FROM ansible_doc_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND file_name = sqlc.arg(file_name)::text;

-- name: AnsibleDocsAllEntries :many
-- The stored entries of a version, a role's with the code of argument specs that could not be read, '' else.
SELECT e.content_type, e.content_name, e.short_description, e.has_docs, e.doc, e.readme_md, e.readme_html, e.search_text,
       COALESCE(s.refused, '')::text AS refused
  FROM ansible_doc_entries e
  LEFT JOIN ansible_role_specs s ON e.content_type = 'role' AND s.repo_id = e.repo_id AND s.name = e.name AND s.version = e.version
                                AND s.role = e.content_name
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.name = sqlc.arg(name)::text AND e.version = sqlc.arg(version)::text
 ORDER BY e.content_type, e.content_name;

-- name: AnsibleDocsAllFiles :many
SELECT file_name, format, body
  FROM ansible_doc_files
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
 ORDER BY file_name;

-- name: AnsibleDocsStaleVersions :many
-- The step of the reindex: the stored versions of a local repository after the checkpoint (name and version joined by a slash) whose
-- documentation or changelog is missing or was made by a generator older than the given one.
SELECT v.item_id, v.name, v.version, i.path, i.blob_sha256 AS sha256, COALESCE(i.size, 0)::bigint AS size
  FROM ansible_collection_versions v
  JOIN items i ON i.id = v.item_id AND i.trashed_at IS NULL
  LEFT JOIN ansible_version_docs d ON d.repo_id = v.repo_id AND d.name = v.name AND d.version = v.version
  LEFT JOIN ansible_changelogs c ON c.repo_id = v.repo_id AND c.name = v.name AND c.version = v.version
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint
   AND v.name || '/' || v.version > sqlc.arg(after)::text
   AND i.blob_sha256 IS NOT NULL
   AND (d.generator IS NULL OR d.generator < sqlc.arg(generator)::integer
        OR c.generator IS NULL OR c.generator < sqlc.arg(generator)::integer)
 ORDER BY v.name || '/' || v.version
 LIMIT sqlc.arg(row_limit)::integer;

-- name: AnsibleDocsStaleVersion :many
-- One version of AnsibleDocsStaleVersions: the reindex a restore or a copy runs in its request (Q-ANS-166).
SELECT v.item_id, v.name, v.version, i.path, i.blob_sha256 AS sha256, COALESCE(i.size, 0)::bigint AS size
  FROM ansible_collection_versions v
  JOIN items i ON i.id = v.item_id AND i.trashed_at IS NULL
  LEFT JOIN ansible_version_docs d ON d.repo_id = v.repo_id AND d.name = v.name AND d.version = v.version
  LEFT JOIN ansible_changelogs c ON c.repo_id = v.repo_id AND c.name = v.name AND c.version = v.version
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
   AND i.blob_sha256 IS NOT NULL
   AND (d.generator IS NULL OR d.generator < sqlc.arg(generator)::integer
        OR c.generator IS NULL OR c.generator < sqlc.arg(generator)::integer);

-- name: AnsibleChangelogStaleVersions :many
-- The changelog step of the reindex of a remote (R-ANS-053): the cached versions after the checkpoint whose changelog was not read, or was
-- read by a generator older than the given one.
SELECT v.item_id, v.name, v.version, i.path, i.blob_sha256 AS sha256, COALESCE(i.size, 0)::bigint AS size
  FROM ansible_collection_versions v
  JOIN items i ON i.id = v.item_id AND i.trashed_at IS NULL
  LEFT JOIN ansible_changelogs c ON c.repo_id = v.repo_id AND c.name = v.name AND c.version = v.version
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint
   AND v.name || '/' || v.version > sqlc.arg(after)::text
   AND i.blob_sha256 IS NOT NULL
   AND (c.generator IS NULL OR c.generator < sqlc.arg(generator)::integer)
 ORDER BY v.name || '/' || v.version
 LIMIT sqlc.arg(row_limit)::integer;

-- name: AnsibleDocsStaleRepositories :many
-- The local and remote Ansible Galaxy repositories after the cursor that the task describe queues the reindex for (R-ANS-044,
-- R-ANS-053, Q-ANS-99): those that hold a version whose changelog, or a role version whose archive, was not read by the given generator, or
-- whose generated documentation is older than it. A version of a local repository without any documentation has no row of
-- ansible_version_docs and is not stale for that alone, so a store whose archives hold none does not queue a reindex at every start.
SELECT r.id
  FROM repositories r
 WHERE r.format = 'ansible' AND r.class IN ('local', 'remote') AND r.id > sqlc.arg(after)::bigint
   AND EXISTS (
         SELECT 1
           FROM ansible_collection_versions v
           JOIN items i ON i.id = v.item_id AND i.blob_sha256 IS NOT NULL AND i.trashed_at IS NULL
           LEFT JOIN ansible_changelogs c ON c.repo_id = v.repo_id AND c.name = v.name AND c.version = v.version
           LEFT JOIN ansible_version_docs d ON d.repo_id = v.repo_id AND d.name = v.name AND d.version = v.version
          WHERE v.repo_id = r.id
            AND (c.generator IS NULL OR c.generator < sqlc.arg(generator)::integer
                 OR (d.source = 'generated' AND d.generator < sqlc.arg(generator)::integer))
         UNION ALL
         SELECT 1
           FROM packages pk
           JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
           JOIN items i ON i.version_id = pv.id AND i.blob_sha256 IS NOT NULL AND i.trashed_at IS NULL
           LEFT JOIN ansible_role_archives a ON a.item_id = i.id
          WHERE r.class = 'remote' AND pk.repo_id = r.id AND pk.name LIKE 'role/%'
            AND (a.generator IS NULL OR a.generator < sqlc.arg(generator)::integer))
 ORDER BY r.id
 LIMIT sqlc.arg(row_limit)::integer;

-- name: AnsibleReindexRepository :many
-- The class of the Ansible Galaxy repository a reindex job names; a job about any other repository finds nothing.
SELECT r.class::text AS class
  FROM repositories r
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'ansible';

-- name: AnsibleChangelogUpsert :exec
-- The changelog of a version, or the record that it has none (format none); the version row exists in the same transaction.
INSERT INTO ansible_changelogs (repo_id, name, version, generator, format, source, body, truncated, read_at)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(generator)::integer, sqlc.arg(format)::text,
        sqlc.arg(source)::text, sqlc.arg(body)::text, sqlc.arg(truncated)::boolean, now())
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET generator = EXCLUDED.generator, format = EXCLUDED.format, source = EXCLUDED.source, body = EXCLUDED.body,
       truncated = EXCLUDED.truncated, read_at = now();

-- name: AnsibleChangelogGet :one
-- The changelog of a version; a version without one has no row of a format other than none.
SELECT format, source, body, truncated
  FROM ansible_changelogs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text AND format <> 'none';

-- name: AnsibleChangelogHead :one
-- Whether a version has a changelog, without its body: the tree names it (R-ANS-053).
SELECT format, source, truncated
  FROM ansible_changelogs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text AND format <> 'none';

-- name: AnsibleDocsRemoteRepository :many
-- The remote Ansible Galaxy repository a documentation job names; a job about any other repository finds nothing.
SELECT r.id
  FROM repositories r
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'ansible' AND r.class = 'remote';

-- name: AnsibleDocsPurgeVersions :execrows
-- The documentation rows of a repository, entries and files with them: a remote's, when its caches are dropped (R-BAK-008).
DELETE FROM ansible_version_docs WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: AnsibleDocsPurgeFetches :execrows
DELETE FROM ansible_doc_fetches WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: AnsibleDocsRemoteWithoutRows :many
-- The step of the reindex of a remote: the versions whose version document is known (a row of ansible_upstream_versions) and that have no
-- documentation rows, after the checkpoint (name and version joined by a slash).
SELECT u.name, u.version
  FROM ansible_upstream_versions u
  LEFT JOIN ansible_version_docs d ON d.repo_id = u.repo_id AND d.name = u.name AND d.version = u.version
 WHERE u.repo_id = sqlc.arg(repo_id)::bigint AND u.name || '/' || u.version > sqlc.arg(after)::text AND d.name IS NULL
 ORDER BY u.name || '/' || u.version
 LIMIT sqlc.arg(row_limit)::integer;

-- name: AnsibleDocsAddWords :exec
-- The words of the entries' names (names, folded) join the vocabulary of the similar names (search_words, 00214, Q-API-500), so that the
-- documentation's search finds an entry by a similar name (Q-ANS-20240). Once a version, sorted, so that two writers of the same new
-- words wait for each other in one order; a word is never removed, as those of the files and the packages.
INSERT INTO search_words (word)
SELECT DISTINCT w FROM unnest(sqlc.arg(names)::text[]) AS n, LATERAL search_words_of(n) AS w
 ORDER BY w
ON CONFLICT DO NOTHING;

-- name: AnsibleDocsCandidates :many
-- The first step of the documentation searched across collections (R-ANS-058, Q-ANS-127): the versions of the repositories asked that
-- hold an entry every word of the query begins a word of (its name, short description, options, return values: the search vector of
-- R-ANS-036), through the index ansible_doc_entries_search. query is a text of the folded words of the text (textfold.PrefixQuery:
-- 'w1':* & 'w2':*), read by prefix_tsquery (00287, Q-NPM-124), not in a subquery: the call's cost on every row of another index is
-- what keeps the generic plan on ansible_doc_entries_search (a subquery read once lets it walk the primary key by repo_id and filter).
-- The search text was folded when the entry was stored (Q-HA-511).
-- The caller keeps the newest version of each collection the reader may read the wiki of, then reads their entries
-- (AnsibleDocsSearch); a version without a matching entry is never read. For the similar names (Q-ANS-20240) query names the similar
-- words, any of them, and similar_re is the expression of a name that holds one as a whole word (textfold.WholeWordsAnyCase), '' else.
-- The second branch finds a role by the words of its argument specs (R-ANS-052), through ansible_role_specs_search.
SELECT DISTINCT c.repo_id, (c.name COLLATE "C")::text AS name, (c.version COLLATE "C")::text AS version
  FROM (SELECT e.repo_id, e.name, e.version
          FROM ansible_doc_entries e
         WHERE e.search @@ prefix_tsquery(sqlc.arg(query)::text)
           AND e.repo_id = ANY(sqlc.arg(repo_ids)::bigint[])
           AND (sqlc.arg(similar_re)::text = '' OR e.content_name ~ sqlc.arg(similar_re)::text)
        UNION ALL
        SELECT s.repo_id, s.name, s.version
          FROM ansible_role_specs s
          JOIN ansible_doc_entries e ON e.repo_id = s.repo_id AND e.name = s.name AND e.version = s.version AND e.content_type = 'role'
                                    AND e.content_name = s.role
         WHERE s.search @@ prefix_tsquery(sqlc.arg(query)::text)
           AND s.repo_id = ANY(sqlc.arg(repo_ids)::bigint[])
           AND (sqlc.arg(similar_re)::text = '' OR s.role ~ sqlc.arg(similar_re)::text)) c
 LIMIT sqlc.arg(max_rows)::int;

-- name: AnsibleDocsSearch :many
-- The documentation searched across collections (R-ANS-058, Q-ANS-125 to Q-ANS-128): the entries of the given versions (repo_ids, names
-- and versions side by side: the newest version of every collection with a match whose documentation the caller may read, which the
-- caller decided from AnsibleDocsCandidates) every word of the query begins a word of the search vector. tier ranks the name against
-- the whole text in any case (text_pattern, textfold.Pattern of the text, Q-HA-511): 0 it equals the text, 1 it starts with it, 2 it
-- holds it, 3 a match of the words elsewhere. Keyset order: tier, the
-- entry's name, the collection, the repository and the type; after_* is the last entry of the previous page. The versions' entries are
-- read through the primary key and the vector's match, so the cost grows with the entries of the versions that match. For the similar
-- names (Q-ANS-20240) similar_res holds the expression of each similar word as a whole word, the most similar first, query names any of the
-- words, and unlike is the query of the text itself, whose entries the tiers 0 to 3 answered: the tier is 3 and the place of the first
-- similar word the name holds, and an entry whose name holds none is left out. Both are empty else. deprecated and
-- deprecation_message are the collection's deprecation in its repository (R-ANS-060), read for the page's hits by their key, as is the
-- short description of a role's argument specs; a role matches by their words as by its entry's (R-ANS-052).
WITH k AS (
  SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name,
         unnest(sqlc.arg(versions)::text[]) AS version
), hits AS (
  SELECT e.repo_id, e.name, e.version, e.content_type, e.content_name, e.short_description,
         (CASE WHEN cardinality(sqlc.arg(similar_res)::text[]) > 0
               THEN (SELECT 3 + min(w.n) FROM unnest(sqlc.arg(similar_res)::text[]) WITH ORDINALITY AS w(re, n) WHERE e.content_name ~ w.re)
               WHEN e.content_name ~ ('^' || sqlc.arg(text_pattern)::text || '$') THEN 0
               WHEN e.content_name ~ ('^' || sqlc.arg(text_pattern)::text) THEN 1
               WHEN e.content_name ~ sqlc.arg(text_pattern)::text THEN 2
               ELSE 3 END)::integer AS tier
    FROM k
    JOIN ansible_doc_entries e ON e.repo_id = k.repo_id AND e.name = k.name AND e.version = k.version
   WHERE (e.search @@ (SELECT prefix_tsquery(sqlc.arg(query)::text))
          OR e.content_type = 'role' AND EXISTS (
               SELECT 1 FROM ansible_role_specs s
                WHERE s.repo_id = e.repo_id AND s.name = e.name AND s.version = e.version AND s.role = e.content_name
                  AND s.search @@ (SELECT prefix_tsquery(sqlc.arg(query)::text))))
     AND (sqlc.arg(unlike)::text = ''
          OR NOT e.search @@ (SELECT prefix_tsquery(sqlc.arg(unlike)::text))
             AND NOT (e.content_type = 'role' AND EXISTS (
               SELECT 1 FROM ansible_role_specs s
                WHERE s.repo_id = e.repo_id AND s.name = e.name AND s.version = e.version AND s.role = e.content_name
                  AND s.search @@ (SELECT prefix_tsquery(sqlc.arg(unlike)::text)))))
)
SELECT pg.repo_id, pg.name, pg.version, pg.content_type, pg.content_name,
       COALESCE(NULLIF(pg.short_description, ''), s.short_description, '')::text AS short_description, pg.tier,
       (d.repo_id IS NOT NULL)::boolean AS deprecated, COALESCE(d.message, '')::text AS deprecation_message
  FROM (SELECT h.repo_id, (h.name COLLATE "C")::text AS name, (h.version COLLATE "C")::text AS version,
               (h.content_type COLLATE "C")::text AS content_type, (h.content_name COLLATE "C")::text AS content_name,
               h.short_description, h.tier
          FROM hits h
         WHERE h.tier IS NOT NULL AND (NOT sqlc.arg(has_after)::boolean
            OR (h.tier, h.content_name COLLATE "C", h.name COLLATE "C", h.repo_id, h.content_type COLLATE "C")
               > (sqlc.arg(after_tier)::integer, sqlc.arg(after_entry)::text COLLATE "C", sqlc.arg(after_name)::text COLLATE "C",
                  sqlc.arg(after_repo)::bigint, sqlc.arg(after_type)::text COLLATE "C"))
         ORDER BY h.tier, h.content_name COLLATE "C", h.name COLLATE "C", h.repo_id, h.content_type COLLATE "C"
         LIMIT sqlc.arg(max_rows)::int) pg
  LEFT JOIN ansible_collection_deprecations d ON d.repo_id = pg.repo_id AND d.name = pg.name
  LEFT JOIN ansible_role_specs s ON pg.content_type = 'role' AND s.repo_id = pg.repo_id AND s.name = pg.name AND s.version = pg.version
                                AND s.role = pg.content_name
 ORDER BY pg.tier, pg.content_name, pg.name, pg.repo_id, pg.content_type;

-- name: AnsibleViewReadme :many
-- The README a publish's generation stored for a generic version (R-ANS-033, the file README.md of format markdown), for the package
-- screens (R-ANS-026): none when the documentation is an upstream's, when the generator did not take the README the manifest names
-- (a warning on readme_path: too large, not UTF-8, not Markdown), or when there are no rows; the caller then streams the archive.
SELECT f.body
  FROM package_versions pv
  JOIN packages pk ON pk.id = pv.package_id
  JOIN ansible_version_docs vd ON vd.repo_id = pk.repo_id AND vd.name = pk.name AND vd.version = pv.version
  JOIN ansible_doc_files f ON f.repo_id = vd.repo_id AND f.name = vd.name AND f.version = vd.version AND f.file_name = 'README.md'
 WHERE pv.id = sqlc.arg(version_id)::bigint AND vd.source = 'generated' AND f.format = 'markdown'
   AND NOT vd.warnings @> jsonb_build_array(jsonb_build_object('path', sqlc.arg(readme_path)::text));

-- name: AnsibleRoleSpecsDelete :exec
DELETE FROM ansible_role_specs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleRoleSpecsInsert :exec
-- doc is the text of the JSON, '' for a role whose specs could not be read.
INSERT INTO ansible_role_specs (repo_id, name, version, role, short_description, doc, search_text, refused)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(role)::text, sqlc.arg(short_description)::text,
        COALESCE(NULLIF(sqlc.arg(doc)::text, ''), '{}')::jsonb, sqlc.arg(search_text)::text, sqlc.arg(refused)::text);

-- name: AnsibleFragmentsDelete :exec
DELETE FROM ansible_doc_fragments
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleFragmentInsert :exec
INSERT INTO ansible_doc_fragments (repo_id, name, version, fragment, attribute, doc)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(fragment)::text, sqlc.arg(attribute)::text,
        sqlc.arg(doc)::jsonb);

-- name: AnsibleFragmentsGet :many
-- The attributes of the fragments of the given names in one version, or of every fragment of it (a copy).
SELECT fragment, attribute, doc
  FROM ansible_doc_fragments
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND (sqlc.arg(every)::boolean OR fragment = ANY(sqlc.arg(fragments)::text[]))
 ORDER BY fragment, attribute;

-- name: AnsibleFragmentHolders :many
-- The versions of a collection the given repositories hold an archive of, the highest first; the limit leaves out the oldest.
SELECT v.repo_id, v.version
  FROM ansible_collection_versions v
  JOIN items i ON i.id = v.item_id AND i.trashed_at IS NULL
 WHERE v.repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND v.name = sqlc.arg(name)::text
 ORDER BY v.sort_key DESC, v.repo_id
 LIMIT 5000;

-- name: AnsibleVersionRequirement :one
-- What a collection version declares it needs of another collection; '' for no dependency on it.
SELECT COALESCE(dependencies ->> sqlc.arg(collection)::text, '')::text AS requirement
  FROM ansible_collection_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;
