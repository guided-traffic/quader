-- The statements of the Ansible Galaxy format's remote repositories (internal/formatdata/ansible; R-ANS-018): the digests a remote's
-- version documents announce. A time travels as the column's own type here: the table is read and written by this package alone.

-- name: AnsibleUpstreamRecord :exec
-- Records the digests of version documents in the transaction that stores them. A version without a row gets one. A version
-- with a row keeps the digest recorded first while its archive is cached, a live item at the canonical path: the cached bytes were
-- verified against it, and a refreshed document that announces another one must not make them unverifiable (R-ANS-018, Q-ANS-13).
-- Without a cached archive nothing is protected, so the row follows the document: an operator who deleted the cached item (or a
-- restore that left the caches out) gets the digest the upstream announces now. names holds "<ns>.<name>".
INSERT INTO ansible_upstream_versions (repo_id, name, version, sha256, size, requires_ansible)
SELECT sqlc.arg(repo_id)::bigint, (sqlc.arg(names)::text[])[i], (sqlc.arg(versions)::text[])[i], (sqlc.arg(sha256s)::bytea[])[i],
       (sqlc.arg(sizes)::bigint[])[i], (sqlc.arg(requires)::text[])[i]
  FROM generate_series(1, cardinality(sqlc.arg(names)::text[])) AS i
ON CONFLICT (repo_id, name, version) DO UPDATE
   SET sha256 = EXCLUDED.sha256, size = EXCLUDED.size, requires_ansible = EXCLUDED.requires_ansible, recorded_at = now()
 WHERE ansible_upstream_versions.sha256 <> EXCLUDED.sha256
   AND NOT EXISTS (
         SELECT 1 FROM items i
          WHERE i.repo_id = ansible_upstream_versions.repo_id AND i.trashed_at IS NULL
            AND i.path = 'collections/' || split_part(ansible_upstream_versions.name, '.', 1) || '/' || split_part(ansible_upstream_versions.name, '.', 2)
                         || '/' || replace(ansible_upstream_versions.name, '.', '-') || '-' || ansible_upstream_versions.version || '.tar.gz');

-- name: AnsibleUpstreamRead :many
-- The recorded rows of the given versions, for the fill to tell which offered digest was not taken.
SELECT v.name, v.version, v.sha256, v.size, v.requires_ansible, v.recorded_at
  FROM generate_series(1, cardinality(sqlc.arg(names)::text[])) AS i
  JOIN ansible_upstream_versions v ON v.repo_id = sqlc.arg(repo_id)::bigint
   AND v.name = (sqlc.arg(names)::text[])[i] AND v.version = (sqlc.arg(versions)::text[])[i];

-- name: AnsibleUpstreamGet :many
SELECT name, version, sha256, size, requires_ansible, recorded_at
  FROM ansible_upstream_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text;

-- name: AnsibleUpstreamByName :many
-- The versions recorded for one collection, newest recorded last: the virtual repository's cached-version set.
SELECT name, version, sha256, size, requires_ansible, recorded_at
  FROM ansible_upstream_versions
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
 ORDER BY version
 LIMIT 10000;

-- name: AnsibleRepositoryRef :many
-- The qualified name of a repository, for the event of a digest that stayed.
SELECT (p.key || '/' || r.key)::text AS ref
  FROM repositories r
  JOIN project p ON p.id = r.project_id
 WHERE r.id = sqlc.arg(repo_id)::bigint;

-- name: AnsibleSetUpstreamDeprecated :execrows
-- Records that a remote's upstream marks a collection deprecated (R-ANS-060): the flag of its collection document, without a principal
-- and a message. A row that exists stays.
INSERT INTO ansible_collection_deprecations (repo_id, name)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text)
ON CONFLICT (repo_id, name) DO NOTHING;

-- name: BackupAnsibleDeleteCollectionDeprecations :execrows
-- The upstream's deprecations of one remote repository's collections (R-BAK-008): they go with its stored collection documents.
DELETE FROM ansible_collection_deprecations WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: BackupAnsibleDeleteUpstreamVersions :execrows
-- The recorded digests of one remote repository (R-BAK-008): they go with its cache entries and cached items.
DELETE FROM ansible_upstream_versions WHERE repo_id = sqlc.arg(repo_id)::bigint;

-- name: AnsibleRemoteDropDeprecations :exec
-- The upstream's flags of the collections whose documents the cache cleanup removes (storage.md R-STOR-045, Q-ANS-162), in its
-- transaction. A collection the repository holds a live version of, an archive it cached, keeps its flag: its pages show it.
DELETE FROM ansible_collection_deprecations d
 WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = ANY (sqlc.arg(names)::text[])
   AND NOT EXISTS (SELECT 1
                     FROM packages p
                     JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
                    WHERE p.repo_id = d.repo_id AND p.name = d.name);

-- name: AnsibleRemoteDropAnnounced :exec
-- The digests of the version documents the cache cleanup removes (storage.md R-STOR-045, Q-ANS-162). A version whose archive is cached,
-- a live item at the canonical path, keeps the digest recorded first: the cached bytes were verified against it (R-ANS-018, Q-ANS-38).
-- names and versions name the versions side by side, names "<ns>.<name>".
DELETE FROM ansible_upstream_versions u
 USING (SELECT unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(versions)::text[]) AS version) k
 WHERE u.repo_id = sqlc.arg(repo_id)::bigint AND u.name = k.name AND u.version = k.version
   AND NOT EXISTS (
         SELECT 1 FROM items i
          WHERE i.repo_id = u.repo_id AND i.trashed_at IS NULL
            AND i.path = 'collections/' || split_part(u.name, '.', 1) || '/' || split_part(u.name, '.', 2)
                         || '/' || replace(u.name, '.', '-') || '-' || u.version || '.tar.gz');

-- name: AnsibleRemoteDropDocs :exec
-- The documentation rows of the versions whose docs-blob documents the cache cleanup removes (storage.md R-STOR-045, Q-ANS-162); the
-- entries and files cascade. A version whose archive is cached keeps its documentation: its page reads the rows, never the document, so
-- the document's use says nothing about the page's.
DELETE FROM ansible_version_docs d
 USING (SELECT unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(versions)::text[]) AS version) k
 WHERE d.repo_id = sqlc.arg(repo_id)::bigint AND d.name = k.name AND d.version = k.version
   AND NOT EXISTS (
         SELECT 1 FROM items i
          WHERE i.repo_id = d.repo_id AND i.trashed_at IS NULL
            AND i.path = 'collections/' || split_part(d.name, '.', 1) || '/' || split_part(d.name, '.', 2)
                         || '/' || replace(d.name, '.', '-') || '-' || d.version || '.tar.gz');

-- name: AnsibleRemoteDropFetches :exec
-- The fetch rows of the documentation of the versions whose version or docs-blob documents the cache cleanup removes (storage.md
-- R-STOR-045, Q-ANS-162), but of a version whose archive is cached: the next fill of the version document decides the fetch again.
DELETE FROM ansible_doc_fetches f
 USING (SELECT unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(versions)::text[]) AS version) k
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.name = k.name AND f.version = k.version
   AND NOT EXISTS (
         SELECT 1 FROM items i
          WHERE i.repo_id = f.repo_id AND i.trashed_at IS NULL
            AND i.path = 'collections/' || split_part(f.name, '.', 1) || '/' || split_part(f.name, '.', 2)
                         || '/' || replace(f.name, '.', '-') || '-' || f.version || '.tar.gz');

-- name: AnsibleRemoteStoredDocuments :many
-- Which of the documents the remote has stored: what the rows of the archives a removal takes were read from (formats/ansible.md
-- Q-ANS-5390, Q-ANS-14850). paths and variants name the documents side by side. A document found is held against its removal until the
-- transaction ends, and one whose removal runs is waited for, so of a removal of the archive and one of the document at the same time the
-- later drops the rows of both.
SELECT e.path::text AS path, e.variant::text AS variant
  FROM remote_cache_entries e
  JOIN (SELECT unnest(sqlc.arg(paths)::text[]) AS path, unnest(sqlc.arg(variants)::text[]) AS variant) k
    ON e.path = k.path AND e.variant = k.variant
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata'
 ORDER BY e.path, e.variant
   FOR KEY SHARE OF e;

-- name: AnsibleRemoteVariants :many
-- The variants stored of one document path after a cursor: the role lookups of a remote, which a removal of role archives compares with
-- the owners and names of the roles (formats/ansible.md Q-ANS-14850).
SELECT e.variant::text AS variant
  FROM remote_cache_entries e
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.path = sqlc.arg(path)::text AND e.variant > sqlc.arg(after)::text AND e.kind = 'metadata'
 ORDER BY e.variant
 LIMIT sqlc.arg(row_limit)::int;
