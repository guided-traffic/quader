-- The statements of the npm format's local repositories (internal/formatdata/npm;
-- R-NPM-006 to R-NPM-008, R-NPM-016). The package is a domain package and imports no
-- driver types, so a time travels as text and is cast to timestamptz here, a principal
-- id as text cast to uuid, and a value that may be absent as the empty string.
--
-- Every write runs in the transaction of the publish or of the change, under the lock
-- of the package's generic row (packages), which the core writer took: the writes of
-- one package serialize on it (R-NPM-007 step 5).

-- name: NPMInsertPackage :execrows
-- The npm row of a package. The unique (repo_id, name_fold) is the look-alike rule of
-- R-NPM-002: of two concurrent first publishes of acme-ui and acme_ui through
-- different replicas the second blocks on the index until the first commits, then
-- inserts nothing, and the caller finds it has no row of its own. A package that has
-- its row already conflicts on the primary key and inserts nothing as well.
INSERT INTO npm_packages (package_id, repo_id, name_fold, modified_at)
VALUES (sqlc.arg(package_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(name_fold)::text, sqlc.arg(at)::text::timestamptz)
ON CONFLICT DO NOTHING;

-- name: NPMReadTags :many
-- The dist-tags of a package, locked. No row: the package has no npm row yet.
SELECT dist_tags::text AS dist_tags
  FROM npm_packages
 WHERE package_id = sqlc.arg(package_id)::bigint
   FOR UPDATE;

-- name: NPMVersionDeprecated :many
-- The deprecation message of a version of a locked package ("" for none), read before it changes (R-NPM-018, R-API-085).
SELECT COALESCE(deprecated, '')::text AS deprecated
  FROM npm_versions
 WHERE version_id = sqlc.arg(version_id)::bigint;

-- name: NPMSetDeprecated :execrows
-- Sets the deprecation message of a version of a locked package, or clears it with an empty message, and moves the package's
-- modified_at forward as NPMSetTags does, so that the document tells its clients it changed (R-NPM-012, R-NPM-018).
WITH v AS (
  UPDATE npm_versions SET deprecated = NULLIF(sqlc.arg(message)::text, '')
   WHERE version_id = sqlc.arg(version_id)::bigint
  RETURNING version_id
)
UPDATE npm_packages
   SET modified_at = greatest(modified_at + interval '1 millisecond', sqlc.arg(at)::text::timestamptz)
 WHERE package_id = sqlc.arg(package_id)::bigint AND EXISTS (SELECT 1 FROM v);

-- name: NPMSetTags :execrows
-- Stores the dist-tags a change produced. modified_at moves forward by at least a
-- millisecond, so two changes in one clock tick still tell a client the document
-- changed (R-NPM-012).
UPDATE npm_packages
   SET dist_tags = sqlc.arg(dist_tags)::text::jsonb,
       modified_at = greatest(modified_at + interval '1 millisecond', sqlc.arg(at)::text::timestamptz)
 WHERE package_id = sqlc.arg(package_id)::bigint;

-- name: NPMTombstoned :one
SELECT EXISTS (
    SELECT 1 FROM npm_tombstones
     WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND version = sqlc.arg(version)::text
)::boolean AS tombstoned;

-- name: NPMInsertVersion :exec
INSERT INTO npm_versions (version_id, manifest, integrity, shasum, file_count, unpacked_size,
                          has_install_script, has_shrinkwrap, readme, readme_filename, publish_tag, published_at)
VALUES (sqlc.arg(version_id)::bigint, sqlc.arg(manifest)::text::jsonb, sqlc.arg(integrity)::text, sqlc.arg(shasum)::text,
        sqlc.arg(file_count)::integer, sqlc.arg(unpacked_size)::bigint,
        sqlc.arg(has_install_script)::boolean, sqlc.arg(has_shrinkwrap)::boolean,
        NULLIF(sqlc.arg(readme)::text, ''), NULLIF(sqlc.arg(readme_filename)::text, ''),
        sqlc.arg(publish_tag)::text, sqlc.arg(published_at)::text::timestamptz);

-- name: NPMCopySource :many
-- The row of a version a copy takes (storage.md R-STOR-019, Q-NPM-97): the target's row repeats the stored manifest and the tarball's
-- facts, the bytes being the same. No row: a remote's cached version the describe job has not written yet (R-NPM-050).
SELECT manifest::text AS manifest, integrity, shasum, file_count::bigint AS file_count, unpacked_size,
       has_install_script, has_shrinkwrap, COALESCE(readme, '')::text AS readme, COALESCE(readme_filename, '')::text AS readme_filename
  FROM npm_versions
 WHERE version_id = sqlc.arg(version_id)::bigint;

-- name: NPMVersionFacts :many
-- What the immutability and the acknowledged-retry rules read of a live version. The
-- clock is PostgreSQL's, read in the same statement as published_at (R-NPM-007 step 4).
SELECT nv.integrity,
       nv.publish_tag,
       COALESCE(pv.created_by::text, '')::text AS published_by,
       nv.published_at,
       clock_timestamp()::timestamptz AS now
  FROM npm_versions nv
  JOIN package_versions pv ON pv.id = nv.version_id
  JOIN packages p ON p.id = pv.package_id
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint
   AND p.name = sqlc.arg(name)::text
   AND pv.version = sqlc.arg(version)::text
   AND pv.trashed_at IS NULL;

-- name: NPMInsertTombstone :one
-- The tombstone of a live version, with the integrity its row holds (R-NPM-008). It
-- outlives the version row, the item and its permanent removal. A version that is
-- tombstoned already (by a restore's replay, R-NPM-047) keeps its first
-- tombstone, and its integrity comes back all the same.
INSERT INTO npm_tombstones (repo_id, name, version, integrity, source, unpublished_at, unpublished_by)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, pv.version, nv.integrity, sqlc.arg(source)::text,
       sqlc.arg(at)::text::timestamptz, sqlc.arg(by)::text::uuid
  FROM package_versions pv
  JOIN npm_versions nv ON nv.version_id = pv.id
 WHERE pv.id = sqlc.arg(version_id)::bigint
ON CONFLICT (repo_id, name, version) DO UPDATE SET source = npm_tombstones.source
RETURNING integrity;

-- >>> M2 npm-read
-- The reads of package documents, dist-tags and tarball state (R-NPM-010, R-NPM-014,
-- R-NPM-015, R-NPM-016, R-NPM-017, R-NPM-047).

-- name: NPMLocalDocument :many
-- The rows of a package document in one statement, so the revision, the tags and the
-- versions belong to one snapshot (R-NPM-010, R-ARCH-012). A version is in the document
-- when it is neither trashed nor tombstoned (R-NPM-047). The README is read only of the version the latest
-- tag points to. A package whose versions are all gone yields one row with an empty
-- version; a package without an npm row yields none. signatures is the JSON array of
-- Quader's registry signatures of the version's tarball whose identity is listed: current
-- or previous while an identity with a P-256 key is current (signatures.md R-SIG-045,
-- R-SIG-050, Q-SIG-53); '' for none. served are those identities, as this statement read them: the document's
-- validator names them beside the revision (Q-SIG-28270). upstream marks a version that is a copy of an upstream's (R-NPM-031).
WITH listed AS (
  SELECT si.id FROM signing_identities si
   WHERE si.state IN ('current', 'previous') AND si.npm_keyid IS NOT NULL
     AND EXISTS (SELECT 1 FROM signing_identities c WHERE c.state = 'current' AND c.npm_keyid IS NOT NULL)
)
SELECT p.id AS package_id,
       p.rev_seq,
       p.created_at,
       n.modified_at,
       n.dist_tags::text AS dist_tags,
       COALESCE(pv.version, '')::text AS version,
       COALESCE(nv.manifest::text, '')::text AS manifest,
       COALESCE(nv.deprecated, '')::text AS deprecated,
       COALESCE(nv.published_at, p.created_at)::timestamptz AS published_at,
       COALESCE(pv.upstream, false)::boolean AS upstream,
       CASE WHEN pv.version = n.dist_tags ->> 'latest' THEN COALESCE(nv.readme, '') ELSE '' END::text AS readme,
       CASE WHEN pv.version = n.dist_tags ->> 'latest' THEN COALESCE(nv.readme_filename, '') ELSE '' END::text AS readme_filename,
       COALESCE(sg.entries, '')::text AS signatures,
       ARRAY(SELECT l.id FROM listed l ORDER BY l.id)::bigint[] AS served
  FROM packages p
  JOIN npm_packages n ON n.package_id = p.id
  LEFT JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
        AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version)
  LEFT JOIN npm_versions nv ON nv.version_id = pv.id
  LEFT JOIN LATERAL (SELECT '[' || string_agg(convert_from(o.raw, 'UTF8'), ',' ORDER BY s.id) || ']' AS entries
                       FROM signature_attachments a
                       JOIN signatures s ON s.id = a.signature_id
                       JOIN signature_objects o ON o.sha256 = s.object_sha256 AND o.scheme = 'npm-registry' AND o.raw IS NOT NULL
                       JOIN listed l ON l.id = s.identity_id
                      WHERE a.item_id = pv.lead_item_id AND a.source = 'issued') AS sg ON true
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
 ORDER BY pv.id;

-- name: NPMLocalVersion :many
-- One version of a document, named by its number or by a dist-tag (R-NPM-014), with the
-- tags and the revision of the same snapshot and Quader's registry signatures as the
-- document reads them. No row: the package or the version is not in the document.
WITH listed AS (
  SELECT si.id FROM signing_identities si
   WHERE si.state IN ('current', 'previous') AND si.npm_keyid IS NOT NULL
     AND EXISTS (SELECT 1 FROM signing_identities c WHERE c.state = 'current' AND c.npm_keyid IS NOT NULL)
)
SELECT p.id AS package_id,
       p.rev_seq,
       p.created_at,
       n.modified_at,
       n.dist_tags::text AS dist_tags,
       pv.version,
       nv.manifest::text AS manifest,
       COALESCE(nv.deprecated, '')::text AS deprecated,
       nv.published_at,
       COALESCE(sg.entries, '')::text AS signatures,
       ARRAY(SELECT l.id FROM listed l ORDER BY l.id)::bigint[] AS served
  FROM packages p
  JOIN npm_packages n ON n.package_id = p.id
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN npm_versions nv ON nv.version_id = pv.id
  LEFT JOIN LATERAL (SELECT '[' || string_agg(convert_from(o.raw, 'UTF8'), ',' ORDER BY s.id) || ']' AS entries
                       FROM signature_attachments a
                       JOIN signatures s ON s.id = a.signature_id
                       JOIN signature_objects o ON o.sha256 = s.object_sha256 AND o.scheme = 'npm-registry' AND o.raw IS NOT NULL
                       JOIN listed l ON l.id = s.identity_id
                      WHERE a.item_id = pv.lead_item_id AND a.source = 'issued') AS sg ON true
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
   AND (pv.version = sqlc.arg(version)::text OR pv.version = n.dist_tags ->> sqlc.arg(tag)::text)
   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version);

-- name: NPMDistTags :many
-- The dist-tags of a package with its revision, and whether the document holds a
-- version. No row: the package has no npm row.
SELECT p.rev_seq,
       n.dist_tags::text AS dist_tags,
       EXISTS (
           SELECT 1 FROM package_versions pv
            WHERE pv.package_id = p.id AND pv.trashed_at IS NULL
              AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version)
       )::boolean AS has_versions
  FROM packages p
  JOIN npm_packages n ON n.package_id = p.id
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text;

-- name: NPMDistTagsOf :many
-- The dist-tags of the named packages of a repository whose document holds a version, one row per such package: a cleanup run's
-- protections of a page of packages in one statement (storage.md Q-STOR-829).
SELECT p.name, n.dist_tags::text AS dist_tags
  FROM packages p
  JOIN npm_packages n ON n.package_id = p.id
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = ANY(sqlc.arg(names)::text[])
   AND EXISTS (
       SELECT 1 FROM package_versions pv
        WHERE pv.package_id = p.id AND pv.trashed_at IS NULL
          AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version)
   );

-- name: NPMLiveVersions :many
-- The versions of a locked package that its document holds, in publish order: not
-- trashed, not tombstoned. The unpublish and the tag writes decide on these.
SELECT pv.id, pv.version
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
 WHERE pv.package_id = sqlc.arg(package_id)::bigint AND pv.trashed_at IS NULL
   AND NOT EXISTS (SELECT 1 FROM npm_tombstones t WHERE t.repo_id = p.repo_id AND t.name = p.name AND t.version = pv.version)
 ORDER BY pv.id;

-- name: NPMDeleteTombstone :many
-- Removes the tombstone of a version that is stored again with the integrity the
-- tombstone holds (a restore from the trash can, R-NPM-008): the same bytes come back,
-- never new ones. It returns the integrity, which the restore's journal entry names.
DELETE FROM npm_tombstones t
 USING package_versions pv, npm_versions nv
 WHERE pv.id = sqlc.arg(version_id)::bigint AND nv.version_id = pv.id
   AND t.repo_id = sqlc.arg(repo_id)::bigint AND t.name = sqlc.arg(name)::text AND t.version = pv.version
   AND t.integrity = nv.integrity
RETURNING t.integrity;
-- <<< M2 npm-read

-- name: NPMVersionRepositories :many
-- The repository member of the stored manifests of versions of a local repository (signatures.md R-SIG-084): the publisher statement a
-- version's provenance is held to. '' for a manifest that names none; no row for a version without a stored manifest.
SELECT p.name::text AS name, pv.version::text AS version, COALESCE((nv.manifest -> 'repository')::text, '')::text AS repository
  FROM generate_series(1, cardinality(sqlc.arg(names)::text[])) AS i
  JOIN packages p ON p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = (sqlc.arg(names)::text[])[i]
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = (sqlc.arg(versions)::text[])[i]
  JOIN npm_versions nv ON nv.version_id = pv.id;
