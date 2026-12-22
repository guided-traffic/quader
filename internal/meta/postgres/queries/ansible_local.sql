-- The statements of the Ansible Galaxy format's local class (R-ANS-008 to R-ANS-012, R-ANS-029). The tables are 00068_ansible_collections and
-- 00069_ansible_import_tasks; the queries of the remote class are queries/ansible_remote.sql.

-- name: AnsibleUpsertVersion :exec
-- The row of a stored version. A row of the same number is replaced by the one the commit under the package row lock decided on; the
-- time and the principal of the first publish stay. search_a, search_b and search_c are the folded words of the namespace and name, of
-- the tags and of the description (CollectionSearch, Q-HA-511), of which the row's search vector is built (R-ANS-057).
INSERT INTO ansible_collection_versions (repo_id, name, version, sort_key, item_id, sha256, size, requires_ansible, dependencies,
                                         collection_info, published_by, published_at, search)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(sort_key)::bytea, sqlc.arg(item_id)::bigint,
        sqlc.arg(sha256)::bytea, sqlc.arg(size)::bigint, sqlc.arg(requires_ansible)::text, sqlc.arg(dependencies)::jsonb,
        sqlc.arg(collection_info)::jsonb, sqlc.arg(published_by)::text, sqlc.arg(published_at),
        setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_a)::text), 'A')
        || setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_b)::text), 'B')
        || setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_c)::text), 'C'))
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET sort_key = EXCLUDED.sort_key, item_id = EXCLUDED.item_id, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       requires_ansible = EXCLUDED.requires_ansible, dependencies = EXCLUDED.dependencies, collection_info = EXCLUDED.collection_info,
       search = EXCLUDED.search;

-- name: AnsibleRewriteVersion :execrows
-- The reindex rewrites what the archive says (R-ANS-012); the item, the digest, the time and the principal are the item's.
UPDATE ansible_collection_versions
   SET sort_key = sqlc.arg(sort_key)::bytea, requires_ansible = sqlc.arg(requires_ansible)::text,
       dependencies = sqlc.arg(dependencies)::jsonb, collection_info = sqlc.arg(collection_info)::jsonb,
       search = setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_a)::text), 'A')
        || setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_b)::text), 'B')
        || setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_c)::text), 'C')
 WHERE item_id = sqlc.arg(item_id)::bigint
   AND (sort_key, requires_ansible, dependencies, collection_info)
       IS DISTINCT FROM (sqlc.arg(sort_key)::bytea, sqlc.arg(requires_ansible)::text, sqlc.arg(dependencies)::jsonb, sqlc.arg(collection_info)::jsonb);

-- name: AnsibleInsertVersionFromItem :exec
-- The reindex creates the row of an archive that has none from the archive's manifest and from the item: its blob, its size, its time
-- and its principal (R-ANS-012).
INSERT INTO ansible_collection_versions (repo_id, name, version, sort_key, item_id, sha256, size, requires_ansible, dependencies,
                                         collection_info, published_by, published_at, search)
SELECT i.repo_id, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(sort_key)::bytea, i.id, i.blob_sha256, COALESCE(i.size, 0),
       sqlc.arg(requires_ansible)::text, sqlc.arg(dependencies)::jsonb, sqlc.arg(collection_info)::jsonb,
       COALESCE(i.created_by::text, '00000000-0000-0000-0000-000000000000'), i.created_at,
       setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_a)::text), 'A')
       || setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_b)::text), 'B')
       || setweight(to_tsvector('simple'::regconfig, sqlc.arg(search_c)::text), 'C')
  FROM items i
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.blob_sha256 IS NOT NULL AND i.trashed_at IS NULL
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET sort_key = EXCLUDED.sort_key, item_id = EXCLUDED.item_id, sha256 = EXCLUDED.sha256, size = EXCLUDED.size,
       requires_ansible = EXCLUDED.requires_ansible, dependencies = EXCLUDED.dependencies, collection_info = EXCLUDED.collection_info,
       search = EXCLUDED.search;

-- name: AnsibleGetVersion :many
SELECT repo_id, name, version, sort_key, item_id, sha256, size, requires_ansible, dependencies, collection_info, published_by, published_at
  FROM ansible_collection_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleListVersions :many
-- The versions of a collection newest first by precedence (R-ANS-004).
SELECT repo_id, name, version, sort_key, item_id, sha256, size, requires_ansible, dependencies, collection_info, published_by, published_at
  FROM ansible_collection_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
 ORDER BY sort_key DESC
 LIMIT sqlc.arg(row_limit)::int OFFSET sqlc.arg(row_offset)::int;

-- name: AnsibleCountVersions :one
SELECT count(*)::bigint FROM ansible_collection_versions WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: AnsibleCollectionSummary :one
-- What the collection document shows: the first and the newest publish, the highest version (the highest release, a pre-release only
-- where the collection has no release, Q-ANS-158: a version is a pre-release when its text before any build metadata holds a '-', which
-- the core of three numbers never does), and whether the collection is deprecated (R-ANS-060).
SELECT count(*)::bigint AS versions,
       COALESCE((extract(epoch FROM min(published_at)) * 1000000)::bigint, 0)::bigint AS created_us,
       COALESCE((extract(epoch FROM max(published_at)) * 1000000)::bigint, 0)::bigint AS updated_us,
       COALESCE((SELECT v.version FROM ansible_collection_versions v
                  WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text
                  ORDER BY strpos(split_part(v.version, '+', 1), '-') = 0 DESC, v.sort_key DESC LIMIT 1), '')::text AS highest,
       EXISTS (SELECT 1 FROM ansible_collection_deprecations d
                WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = sqlc.arg(name)::text)::boolean AS deprecated
  FROM ansible_collection_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: AnsibleCollectionDeprecation :many
-- The deprecation of a collection of a repository (R-ANS-060); no row when it is not deprecated.
SELECT COALESCE(deprecated_by, '')::text AS deprecated_by, COALESCE(message, '')::text AS message, deprecated_at
  FROM ansible_collection_deprecations
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: AnsibleSetCollectionDeprecation :execrows
-- Deprecates a collection of a repository, or changes the message of its deprecation; a row that holds that message already is not
-- touched, so the count says whether anything changed.
INSERT INTO ansible_collection_deprecations (repo_id, name, deprecated_by, message)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, NULLIF(sqlc.arg(deprecated_by)::text, ''), NULLIF(sqlc.arg(message)::text, ''))
ON CONFLICT (repo_id, name) DO UPDATE
   SET message = EXCLUDED.message, deprecated_by = EXCLUDED.deprecated_by, deprecated_at = now()
 WHERE ansible_collection_deprecations.message IS DISTINCT FROM EXCLUDED.message;

-- name: AnsibleClearCollectionDeprecation :execrows
-- Clears the deprecation of a collection of a repository; the count says whether it was deprecated.
DELETE FROM ansible_collection_deprecations WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: AnsibleDeleteVersion :many
-- Deletes the row of a version and returns what it held; none when the row is gone already (the cascade of a permanent delete).
DELETE FROM ansible_collection_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
RETURNING sha256, item_id;

-- name: AnsibleInsertTombstone :execrows
-- The first tombstone of a number stays (R-ANS-012); the count says whether this call wrote it.
INSERT INTO ansible_tombstones (repo_id, name, version, sha256, deleted_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(sha256)::bytea, sqlc.arg(deleted_by)::text)
ON CONFLICT (repo_id, name, version) DO NOTHING;

-- name: AnsibleGetTombstone :many
SELECT repo_id, name, version, sha256, deleted_at, deleted_by
  FROM ansible_tombstones
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleDeleteTombstone :many
-- The digest of the tombstone that went, none when the number had none.
DELETE FROM ansible_tombstones
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
RETURNING sha256;

-- name: AnsibleListTombstones :many
-- In name and version order after the cursor, which is the name and the version of the last tombstone seen.
SELECT repo_id, name, version, sha256, deleted_at, deleted_by
  FROM ansible_tombstones
 WHERE repo_id = sqlc.arg(repo_id)::bigint
   AND (name, version) > (sqlc.arg(after_name)::text, sqlc.arg(after_version)::text)
 ORDER BY name, version
 LIMIT sqlc.arg(row_limit)::int;

-- name: AnsibleInsertTask :exec
INSERT INTO ansible_import_tasks (id, repo_id, name, version, state, error_code, error_description, messages, created_by, created_at, finished_at)
VALUES (CAST(sqlc.arg(id)::text AS uuid), sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(state)::text,
        NULLIF(sqlc.arg(error_code)::text, ''), NULLIF(sqlc.arg(error_description)::text, ''), sqlc.arg(messages)::jsonb,
        sqlc.arg(created_by)::text, sqlc.arg(created_at), sqlc.arg(finished_at));

-- name: AnsibleGetTask :many
SELECT id::text AS id, repo_id, name, version, state, COALESCE(error_code, '')::text AS error_code,
       COALESCE(error_description, '')::text AS error_description, messages, created_by, created_at, finished_at
  FROM ansible_import_tasks
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND id = CAST(sqlc.arg(id)::text AS uuid);

-- name: AnsibleListTasks :many
-- Newest first, optionally of one state, collection and version, after the cursor, which is the id of the last task seen.
SELECT t.id::text AS id, t.repo_id, t.name, t.version, t.state, COALESCE(t.error_code, '')::text AS error_code,
       COALESCE(t.error_description, '')::text AS error_description, t.messages, t.created_by, t.created_at, t.finished_at
  FROM ansible_import_tasks t
 WHERE t.repo_id = sqlc.arg(repo_id)::bigint
   AND (sqlc.arg(state)::text = '' OR t.state = sqlc.arg(state)::text)
   AND (sqlc.arg(name)::text = '' OR t.name = sqlc.arg(name)::text)
   AND (sqlc.arg(version)::text = '' OR t.version = sqlc.arg(version)::text)
   AND (sqlc.arg(after)::text = '' OR (t.created_at, t.id) < (SELECT a.created_at, a.id FROM ansible_import_tasks a
                                                                WHERE a.repo_id = t.repo_id AND a.id = NULLIF(sqlc.arg(after)::text, '')::uuid))
 ORDER BY t.created_at DESC, t.id DESC
 LIMIT sqlc.arg(row_limit)::int;

-- name: AnsibleSweepTasks :execrows
-- Deletes the tasks older than the retention (R-ANS-009); the versions they describe stay.
DELETE FROM ansible_import_tasks WHERE created_at < now() - make_interval(secs => sqlc.arg(keep_seconds)::double precision);

-- name: AnsibleArchivesAfter :many
-- The live archives of a local repository after a path, in path order, with the row each has (the reindex, R-ANS-012). A file below
-- collections/ whose name ends in .tar.gz is an archive; the trash can's items are not. missing_only keeps the archives without a row
-- (the narrowed reindex of a restore and a copy, Q-ANS-159).
SELECT i.id AS item_id, i.path, COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256, COALESCE(i.size, 0)::bigint AS size,
       (v.item_id IS NOT NULL)::boolean AS has_row
  FROM items i
  LEFT JOIN ansible_collection_versions v ON v.item_id = i.id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL AND i.blob_sha256 IS NOT NULL
   AND i.path LIKE 'collections/%.tar.gz' AND i.path > sqlc.arg(after)::text
   AND (NOT sqlc.arg(missing_only)::boolean OR v.item_id IS NULL)
 ORDER BY i.path
 LIMIT sqlc.arg(row_limit)::int;

-- name: AnsibleArchiveAt :many
-- The live archive of a local repository at its path, with whether it has a row: the reindex a restore or a copy runs in its request
-- (Q-ANS-166).
SELECT i.id AS item_id, i.path, COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256, COALESCE(i.size, 0)::bigint AS size,
       (v.item_id IS NOT NULL)::boolean AS has_row
  FROM items i
  LEFT JOIN ansible_collection_versions v ON v.item_id = i.id
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL
   AND i.blob_sha256 IS NOT NULL;

-- name: AnsibleLiveArchivesOfNumber :many
-- The digests of the live archives of a local repository whose version is the number, with or without build metadata: a clearing
-- lists a live archive the tombstone withheld, and its replay keeps the tombstone of a live archive (R-ANS-029, Q-ANS-172).
SELECT COALESCE(i.blob_sha256, ''::bytea)::bytea AS sha256
  FROM items i
 WHERE i.repo_id = sqlc.arg(repo_id)::bigint AND i.kind = 'file' AND i.trashed_at IS NULL AND i.blob_sha256 IS NOT NULL
   AND (i.path = sqlc.arg(path)::text
        OR (starts_with(i.path, sqlc.arg(build_prefix)::text) AND right(i.path, 7) = '.tar.gz'));

-- name: AnsibleBumpPackage :execrows
-- Raises the revision of a package whose rows the reindex changed (R-ANS-012), so the documents' validators change.
UPDATE packages SET rev_seq = rev_seq + 1 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: AnsibleReplayRepository :many
-- The local Ansible Galaxy repository a journal entry names; an entry about any other repository finds nothing.
SELECT r.id, (p.key || '/' || r.key)::text AS ref
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint AND r.format = 'ansible' AND r.class = 'local';

-- name: AnsibleViewRows :many
-- The rows the package screens read for the given generic versions (R-ANS-026), with the deprecation of their collection (R-ANS-060).
SELECT pv.id AS version_id, v.name, v.version, v.requires_ansible, v.dependencies, v.collection_info, v.sha256, v.size, v.published_at,
       (d.repo_id IS NOT NULL)::boolean AS deprecated, COALESCE(d.message, '')::text AS deprecation_message
  FROM package_versions pv
  JOIN packages pk ON pk.id = pv.package_id
  JOIN ansible_collection_versions v ON v.repo_id = pk.repo_id AND v.name = pk.name AND v.version = pv.version
  LEFT JOIN ansible_collection_deprecations d ON d.repo_id = pk.repo_id AND d.name = pk.name
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: AnsibleViewDeprecated :many
-- The generic versions of the repositories (by key) whose collection is deprecated (R-ANS-060), at most row_limit.
SELECT pv.id AS version_id
  FROM ansible_collection_deprecations d
  JOIN repositories r ON r.id = d.repo_id
  JOIN project p ON p.id = r.project_id
  JOIN packages pk ON pk.repo_id = d.repo_id AND pk.name = d.name
  JOIN package_versions pv ON pv.package_id = pk.id AND pv.trashed_at IS NULL
 WHERE (p.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
 ORDER BY pv.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: AnsibleViewFind :many
-- The generic versions of the repositories (by key) that match, each with its rank (0 to 999): with a query, every word of it begins a
-- word of the collection's namespace and name (weight A), of its tags (B) or of its description (C), the full-text configuration of
-- the documentation search ('simple', R-ANS-036), ranked by ts_rank (R-ANS-057, Q-ANS-120); with a keyword, its tags hold it (rank
-- 0). query is a text of the folded words of the text (textfold.PrefixQuery: 'w1':* & 'w2':*), so no operator of the tsquery
-- syntax reaches it from a request, read once by prefix_tsquery (00287, Q-NPM-124). The vector is the row's search column, built of
-- folded words when the row was written (Q-HA-511), and the matching rows are read through its index ansible_collection_versions_search first (MATERIALIZED), then joined to the
-- repositories asked: the vector built per row took 447 ms with 50,000 collections (the measurement in docs/developer/packages.md). The
-- two branches are apart (UNION ALL), so the query's branch keeps the index in a generic plan; an empty query or keyword switches its
-- branch off.
WITH m AS MATERIALIZED (
  -- The matching rows through the index alone, before any join: a join that led from the repositories would read every version.
  -- The name in the collation of packages.name, so that the join below reads packages_repo_id_name_key by both columns.
  SELECT v.repo_id, (v.name COLLATE "default") AS name, v.version,
         least(999, floor(1000 * ts_rank(v.search, (SELECT prefix_tsquery(sqlc.arg(query)::text)))))::integer AS rank
    FROM ansible_collection_versions v
   WHERE sqlc.arg(query)::text <> ''
     AND v.search @@ (SELECT prefix_tsquery(sqlc.arg(query)::text))
)
SELECT pv.id AS version_id, m.rank
  FROM m
  JOIN repositories r ON r.id = m.repo_id
  JOIN project p ON p.id = r.project_id
  JOIN packages pk ON pk.repo_id = m.repo_id AND pk.name = m.name
  JOIN package_versions pv ON pv.package_id = pk.id AND pv.version = m.version AND pv.trashed_at IS NULL
 WHERE (p.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
UNION ALL
SELECT pv.id, 0
  FROM ansible_collection_versions v
  JOIN repositories r ON r.id = v.repo_id
  JOIN project p ON p.id = r.project_id
  JOIN packages pk ON pk.repo_id = v.repo_id AND pk.name = v.name
  JOIN package_versions pv ON pv.package_id = pk.id AND pv.version = v.version AND pv.trashed_at IS NULL
 WHERE sqlc.arg(keyword)::text <> ''
   AND (p.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND v.collection_info -> 'tags' ? sqlc.arg(keyword)::text
 ORDER BY 1
 LIMIT sqlc.arg(row_limit)::int;

-- name: AnsibleCollectionSearchPending :many
-- The collection versions without their search vector (rows a step added the column to or cleared, or a fixture inserted by SQL), at
-- most max_rows: the migration Job's fill
-- (TextFolds, Q-HA-511) folds their words in Go and writes them with AnsibleCollectionSearchSet.
SELECT repo_id, (name COLLATE "C")::text AS name, (version COLLATE "C")::text AS version, collection_info
  FROM ansible_collection_versions
 WHERE search IS NULL
 ORDER BY repo_id, name, version
 LIMIT sqlc.arg(max_rows)::int;

-- name: AnsibleCollectionSearchSet :exec
-- The search vectors of the versions by key, built of the folded words side by side (a: namespace and name, b: tags, c: description).
UPDATE ansible_collection_versions v
   SET search = setweight(to_tsvector('simple'::regconfig, f.a_words), 'A') || setweight(to_tsvector('simple'::regconfig, f.b_words), 'B')
                || setweight(to_tsvector('simple'::regconfig, f.c_words), 'C')
  FROM (SELECT unnest(sqlc.arg(repo_ids)::bigint[]) AS repo_id, unnest(sqlc.arg(names)::text[]) AS name,
               unnest(sqlc.arg(versions)::text[]) AS version, unnest(sqlc.arg(a_words)::text[]) AS a_words,
               unnest(sqlc.arg(b_words)::text[]) AS b_words, unnest(sqlc.arg(c_words)::text[]) AS c_words) f
 WHERE v.repo_id = f.repo_id AND v.name = f.name AND v.version = f.version;

-- name: AnsibleViewStored :many
-- The versions a local repository serves of a collection, newest first by precedence.
SELECT version FROM ansible_collection_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
 ORDER BY sort_key DESC LIMIT sqlc.arg(row_limit)::int;

-- name: AnsibleViewWithheld :many
-- The generic versions of the repositories (by key) whose number a tombstone withholds although the version is still stored: what a
-- restore's replay leaves (R-ANS-029).
SELECT pv.id AS version_id
  FROM ansible_tombstones t
  JOIN repositories r ON r.id = t.repo_id
  JOIN project p ON p.id = r.project_id
  JOIN packages pk ON pk.repo_id = t.repo_id AND pk.name = t.name
  JOIN package_versions pv ON pv.package_id = pk.id AND pv.version = t.version AND pv.trashed_at IS NULL
 WHERE (p.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
 ORDER BY pv.id;

-- name: AnsibleVersionSignatures :many
-- The signatures posted for a version of a local repository, oldest first (R-SIG-031): what signatures[] of its document serves.
SELECT fingerprint, signature
  FROM ansible_version_signatures
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
 ORDER BY posted_at, fingerprint;

-- name: AnsibleCountVersionSignatures :one
SELECT count(*)::bigint
  FROM ansible_version_signatures
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleLockVersion :many
-- The row of a version, held against a removal until the transaction ends: a posted signature belongs to a version that is there.
SELECT v.item_id, v.sha256, v.size, i.path::text AS path
  FROM ansible_collection_versions v
  JOIN items i ON i.id = v.item_id AND i.trashed_at IS NULL
 WHERE v.repo_id = sqlc.arg(repo_id)::bigint AND v.name = sqlc.arg(name)::text AND v.version = sqlc.arg(version)::text
   FOR SHARE OF v;

-- name: AnsibleInsertVersionSignature :execrows
-- A posted signature; one of the same key that is there already is replaced.
INSERT INTO ansible_version_signatures (repo_id, name, version, fingerprint, signature, posted_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(fingerprint)::text,
        sqlc.arg(signature)::text, sqlc.arg(posted_by)::text)
ON CONFLICT (repo_id, name, version, fingerprint) DO UPDATE
   SET signature = EXCLUDED.signature, posted_by = EXCLUDED.posted_by, posted_at = now();

-- name: AnsibleDeleteVersionSignature :execrows
DELETE FROM ansible_version_signatures
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
   AND fingerprint = sqlc.arg(fingerprint)::text;

-- name: AnsibleCopyVersionSignatures :execrows
-- The posted signatures of a version copied to another repository's row of the version (R-ANS-012), with who posted them and when; a
-- signature of a key the target's row holds already stays.
INSERT INTO ansible_version_signatures (repo_id, name, version, fingerprint, signature, posted_by, posted_at)
SELECT sqlc.arg(to_repo)::bigint, s.name, s.version, s.fingerprint, s.signature, s.posted_by, s.posted_at
  FROM ansible_version_signatures s
 WHERE s.repo_id = sqlc.arg(from_repo)::bigint AND s.name = sqlc.arg(name)::text AND s.version = sqlc.arg(version)::text
ON CONFLICT (repo_id, name, version, fingerprint) DO NOTHING;

-- name: AnsibleDocumentSignatures :many
-- The signatures a remote's version documents of a collection name for an archive (the attachments of the source document), each object
-- once with its bytes: what a copy of the version writes as the target's own (Q-ANS-160). An object kept without bytes of its own has
-- none to write.
SELECT DISTINCT ON (o.sha256) o.sha256, o.raw, s.role
  FROM signature_attachments a
  JOIN signatures s ON s.id = a.signature_id
  JOIN signature_objects o ON o.sha256 = s.object_sha256
 WHERE a.repo_id = sqlc.arg(repo_id)::bigint AND a.source = 'document' AND a.name = sqlc.arg(name)::text
   AND s.subject_sha256 = sqlc.arg(subject)::bytea AND o.raw IS NOT NULL
 ORDER BY o.sha256, s.part
 LIMIT sqlc.arg(max_rows)::int;

-- name: AnsibleInsertCopiedSignature :execrows
-- A signature a copy writes for the target's version from its source's document (Q-ANS-160); one of the same key the version holds
-- already stays.
INSERT INTO ansible_version_signatures (repo_id, name, version, fingerprint, signature, posted_by)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(version)::text, sqlc.arg(fingerprint)::text,
        sqlc.arg(signature)::text, sqlc.arg(posted_by)::text)
ON CONFLICT (repo_id, name, version, fingerprint) DO NOTHING;
