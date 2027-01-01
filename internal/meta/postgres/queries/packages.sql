-- The statements of the generic package rows (internal/packages; R-ARCH-009,
-- R-ARCH-012, FMT-007): packages, package_versions, the links from items to
-- versions and the namespaced item properties. The package is a domain package and
-- imports no driver types, so parameters are plain Go types (a principal id travels
-- as text and is cast to uuid here, an id that may be absent as 0) and an absent id
-- comes back as 0.
--
-- packages.rev_seq is raised by BumpPackageRevision and by nothing else; the
-- package's writer calls it once per package per transaction, whatever the number
-- of writes (R-ARCH-009).

-- name: InsertPackage :execrows
-- A package that exists is left as it is; the caller locks it next. The count says
-- whether this statement created it. name_fold, display_fold and search_words are the
-- folds and the words of the names (textfold, Q-HA-511), which the search reads: only
-- packages.Insert calls it, which folds them (Q-HA-571).
INSERT INTO packages (repo_id, name, display_name, name_fold, display_fold, search_words)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(display_name)::text,
        sqlc.arg(name_fold)::text, sqlc.arg(display_fold)::text, sqlc.arg(search_words)::text)
ON CONFLICT (repo_id, name) DO NOTHING;

-- name: LockPackage :many
-- Locks the package row for the transaction: two writers of one package serialise
-- here (R-NPM-012).
SELECT id, repo_id, name, display_name, attributes, rev_seq
  FROM packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text
   FOR UPDATE;

-- name: LockPackageOfVersion :many
-- Locks the package row of a version, as LockPackage does by the name.
SELECT p.id, p.repo_id, p.name, p.rev_seq
  FROM package_versions v
  JOIN packages p ON p.id = v.package_id
 WHERE v.id = sqlc.arg(version_id)::bigint
   FOR UPDATE OF p;

-- name: LockPackagesOfVersions :many
-- Locks the package rows of the versions, as LockPackage does, in the order of their names, which the formats' hooks lock them in.
SELECT id
  FROM packages
 WHERE id IN (SELECT v.package_id FROM package_versions v WHERE v.id = ANY(sqlc.arg(ids)::bigint[]))
 ORDER BY name COLLATE "C"
   FOR UPDATE;

-- name: LockPackagesOfNames :many
-- Locks the package rows of a repository by their names, as LockPackage does, in the order of LockPackagesOfVersions: a job that writes the
-- rows of several packages again takes them before those rows (Q-ARCH-207040).
SELECT id
  FROM packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = ANY(sqlc.arg(names)::text[])
 ORDER BY name COLLATE "C"
   FOR UPDATE;

-- name: GetPackage :many
SELECT id, repo_id, name, display_name, attributes, rev_seq
  FROM packages
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text;

-- name: GetPackageRef :many
-- The repository and the name of a package by its id, for the signal of a package a
-- write raised without naming it (internal/packages).
SELECT id, repo_id, name
  FROM packages
 WHERE id = sqlc.arg(id)::bigint;

-- name: ListLiveVersions :many
SELECT id, version, display_version, COALESCE(lead_item_id, 0)::bigint AS lead_item_id, attributes,
       created_at, COALESCE(created_by::text, '')::text AS created_by, upstream
  FROM package_versions
 WHERE package_id = sqlc.arg(package_id)::bigint AND trashed_at IS NULL
 ORDER BY id;

-- name: ListLiveVersionsByName :many
-- The revision of a package by name with its live versions, in one statement and so in one snapshot: under READ
-- COMMITTED two statements could pair a revision with the versions of a later commit, and a list kept under that
-- revision would name versions it never had. A package without a live version answers one row whose
-- version id is 0; a name without a package answers none.
SELECT p.rev_seq, COALESCE(pv.id, 0)::bigint AS id, COALESCE(pv.version, '')::text AS version,
       COALESCE(pv.display_version, '')::text AS display_version, COALESCE(pv.lead_item_id, 0)::bigint AS lead_item_id,
       COALESCE(pv.attributes, '{}'::jsonb) AS attributes, pv.created_at, COALESCE(pv.created_by::text, '')::text AS created_by,
       COALESCE(pv.upstream, false)::boolean AS upstream
  FROM packages p
  LEFT JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
 ORDER BY pv.id NULLS FIRST;

-- name: ListPackageRevisions :many
-- The revision of one package name in each of the given repositories; a repository
-- without the package has no row (R-ARCH-015).
SELECT repo_id, rev_seq
  FROM packages
 WHERE repo_id = ANY(sqlc.arg(repo_ids)::bigint[]) AND name = sqlc.arg(name)::text;

-- name: BumpPackageRevision :one
-- Raises the revision and reads the clock after the row lock the update takes
-- (R-NPM-012: times come from PostgreSQL after the lock).
UPDATE packages SET rev_seq = rev_seq + 1
 WHERE id = sqlc.arg(id)::bigint
RETURNING rev_seq, clock_timestamp()::timestamptz AS at;

-- name: ReadPackageRevision :one
SELECT rev_seq, clock_timestamp()::timestamptz AS at
  FROM packages
 WHERE id = sqlc.arg(id)::bigint;

-- name: SetPackageDisplayName :many
-- Gives an existing package another display name (the name the screens show, never the one a rule or a grant decides on); a package
-- that does not exist, or has the name already, is left alone and nothing comes back.
UPDATE packages SET display_name = sqlc.arg(display_name)::text, display_fold = sqlc.arg(display_fold)::text,
                    search_words = sqlc.arg(search_words)::text
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND display_name <> sqlc.arg(display_name)::text
RETURNING id;

-- name: PackageFoldsPending :many
-- The packages whose folds are not written yet (rows a step added the columns to or cleared, or a fixture inserted by SQL), at most max_rows
-- in id order: the migration Job's fill (TextFolds, Q-HA-511) folds them in Go and writes them with SetPackageFolds.
-- An empty fold of a name that is not empty is a fold that was not written (the fold of a name is never empty): a writer before
-- Q-HA-571 stored it so, and the fill folds it as well.
SELECT id, name, display_name FROM packages WHERE name_fold IS NULL OR (name_fold = '' AND name <> '') ORDER BY id LIMIT sqlc.arg(max_rows)::int;

-- name: SetPackageFolds :exec
-- The folds and the words of the packages by id, the arrays side by side.
UPDATE packages p
   SET name_fold = f.name_fold, display_fold = f.display_fold, search_words = f.search_words
  FROM (SELECT unnest(sqlc.arg(ids)::bigint[]) AS id, unnest(sqlc.arg(name_folds)::text[]) AS name_fold,
               unnest(sqlc.arg(display_folds)::text[]) AS display_fold, unnest(sqlc.arg(words)::text[]) AS search_words) f
 WHERE p.id = f.id;

-- name: SetPackageAttributes :execrows
UPDATE packages SET attributes = sqlc.arg(attributes)::text::jsonb
 WHERE id = sqlc.arg(id)::bigint;

-- name: InsertPackageVersion :many
-- A live version of the same name is left as it is and nothing comes back. sort_key and prerelease are the format's (R-API-029,
-- Q-API-429); with document the version names its lead item's content, whose digest it stores (Q-API-432, ADR-280). arrived_by is how
-- the version came to its repository (storage.md Q-STOR-810): copy for a copy's writer, else fetch in a remote and upload in a local
-- repository, the only writes a remote and a local repository take besides a copy. upstream says that a copy brought a version a remote
-- fetched under its name and its version (R-REPO-023, Q-STOR-810), fetched that it brought files a remote fetched, whatever lies beside them
-- (vulnerability-scanning.md R-VULN-010); both are false for every other insert. A remote's row written anew clears the mark that
-- its upstream no longer offered the version (R-REPO-079): the remote fetched it from an upstream that had it. With unlisted it sets the
-- mark, or keeps the one there is with its time: the document the fill read leaves the version out.
WITH cleared AS (
    DELETE FROM version_upstream_gone g
     WHERE g.package_id = sqlc.arg(package_id)::bigint AND g.version = sqlc.arg(version)::text AND NOT sqlc.arg(unlisted)::boolean
), marked AS (
    INSERT INTO version_upstream_gone (package_id, version)
    SELECT sqlc.arg(package_id)::bigint, sqlc.arg(version)::text WHERE sqlc.arg(unlisted)::boolean
    ON CONFLICT (package_id, version) DO NOTHING
)
INSERT INTO package_versions (package_id, version, display_version, lead_item_id, attributes, created_by, sort_key, prerelease, document_sha256,
                              arrived_by, upstream, fetched)
VALUES (sqlc.arg(package_id)::bigint, sqlc.arg(version)::text, sqlc.arg(display_version)::text,
        NULLIF(sqlc.arg(lead_item_id)::bigint, 0), sqlc.arg(attributes)::text::jsonb,
        NULLIF(sqlc.arg(created_by)::text, '')::uuid, sqlc.arg(sort_key)::bytea, sqlc.arg(prerelease)::boolean,
        CASE WHEN sqlc.arg(document)::boolean THEN (SELECT i.blob_sha256 FROM items i WHERE i.id = sqlc.arg(lead_item_id)::bigint) END,
        CASE WHEN sqlc.arg(copied)::boolean THEN 'copy'
             WHEN (SELECT r.class FROM packages p JOIN repositories r ON r.id = p.repo_id WHERE p.id = sqlc.arg(package_id)::bigint) = 'remote'
             THEN 'fetch'
             ELSE 'upload' END,
        sqlc.arg(copied)::boolean AND sqlc.arg(upstream)::boolean,
        sqlc.arg(copied)::boolean AND sqlc.arg(fetched)::boolean)
ON CONFLICT (package_id, version) WHERE trashed_at IS NULL DO NOTHING
RETURNING id;

-- name: TrashPackageVersion :many
-- The package id of the version that lies in the trash now; one that lay there already keeps its time.
UPDATE package_versions SET trashed_at = COALESCE(trashed_at, now())
 WHERE id = sqlc.arg(id)::bigint
RETURNING package_id;

-- name: DeletePackageVersion :many
-- Deletes the row; the items that pointed at it keep their rows and lose the link
-- (ON DELETE SET NULL).
DELETE FROM package_versions
 WHERE id = sqlc.arg(id)::bigint
RETURNING package_id;

-- name: DeleteEmptiedVersions :exec
-- The trashed versions among the given ones that no item belongs to any more: a purge took their last file (storage.md Q-STOR-858).
-- trash: reads the trashed versions.
DELETE FROM package_versions v
 WHERE v.id = ANY(sqlc.arg(ids)::bigint[]) AND v.trashed_at IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM items i WHERE i.version_id = v.id);

-- name: SetPackageVersionAttributes :many
UPDATE package_versions SET attributes = sqlc.arg(attributes)::text::jsonb
 WHERE id = sqlc.arg(id)::bigint
RETURNING package_id;

-- name: LinkItemToVersion :many
-- Attaches a live item to a version of the repository; nothing comes back when
-- either does not exist or they belong to different repositories. The version's
-- package and its two marks come back: an own file ends upstream (EndUpstreamVersion), a fetched one sets fetched (MarkVersionFetched).
UPDATE items i SET version_id = v.id
  FROM package_versions v
  JOIN packages p ON p.id = v.package_id
 WHERE i.id = sqlc.arg(item_id)::bigint AND v.id = sqlc.arg(version_id)::bigint
   AND i.repo_id = p.repo_id AND i.trashed_at IS NULL
RETURNING v.package_id, p.name, v.upstream, v.fetched;

-- name: EndUpstreamVersion :exec
-- The version holds a file of the repository's own from now on: it is no upstream's any more (repositories-and-proxy.md R-REPO-023). fetched
-- stays: the files a copy brought out of a remote are still in it (vulnerability-scanning.md R-VULN-010).
UPDATE package_versions SET upstream = false WHERE id = sqlc.arg(id)::bigint;

-- name: MarkVersionFetched :exec
-- The version holds a file that a copy brought out of a remote from now on (vulnerability-scanning.md R-VULN-010). Nothing ends it.
UPDATE package_versions SET fetched = true WHERE id = sqlc.arg(id)::bigint;

-- name: SetLeadItem :many
-- With document the version names its new lead item's content (Q-API-432); without, a stored digest stays as it is.
UPDATE package_versions
   SET lead_item_id = sqlc.arg(item_id)::bigint,
       document_sha256 = CASE WHEN sqlc.arg(document)::boolean THEN (SELECT i.blob_sha256 FROM items i WHERE i.id = sqlc.arg(item_id)::bigint AND i.trashed_at IS NULL)
                              ELSE document_sha256 END
 WHERE id = sqlc.arg(version_id)::bigint
RETURNING package_id;

-- name: FirstLiveFileOfVersion :many
-- The first live file of a version by path, and whether the version has a lead item; nothing for a version without a live file.
SELECT i.id, (v.lead_item_id IS NOT NULL)::boolean AS led
  FROM package_versions v
  JOIN items i ON i.version_id = v.id AND i.kind = 'file' AND i.trashed_at IS NULL
 WHERE v.id = sqlc.arg(version_id)::bigint
 ORDER BY i.path
 LIMIT 1;

-- name: DropUnusedPackages :exec
-- Removes those of the packages that hold no version, live or in the trash can: the rows an act of several packages made before its first
-- unit and holds since (storage.md R-STOR-019).
DELETE FROM packages p
 WHERE p.id = ANY(sqlc.arg(ids)::bigint[])
   AND NOT EXISTS (SELECT 1 FROM package_versions v WHERE v.package_id = p.id);

-- name: GetItemPackage :many
-- The package an item belongs to through its version; no row for an item that
-- belongs to none.
SELECT v.package_id
  FROM items i
  JOIN package_versions v ON v.id = i.version_id
 WHERE i.id = sqlc.arg(item_id)::bigint AND i.trashed_at IS NULL;

-- name: DeleteItemProperties :exec
-- Removes the properties of an item below a namespace prefix.
DELETE FROM item_properties
 WHERE item_id = sqlc.arg(item_id)::bigint AND starts_with(key, sqlc.arg(prefix)::text);

-- name: InsertItemProperties :exec
-- The properties as a JSON object of text values (sqlc has no multi-array unnest).
INSERT INTO item_properties (item_id, key, value)
SELECT sqlc.arg(item_id)::bigint, p.key, p.value
  FROM jsonb_each_text(sqlc.arg(props)::text::jsonb) AS p(key, value)
ON CONFLICT DO NOTHING;

-- name: ItemsWithProperty :many
-- The value of one property of the items of a list that carry it: what a remote's own read of a file found, which a copy out of the
-- remote asks once per unit (storage.md R-STOR-019).
SELECT item_id, value
  FROM item_properties
 WHERE item_id = ANY(sqlc.arg(item_ids)::bigint[]) AND key = sqlc.arg(key)::text;

-- name: ReadRestoredAt :many
-- The time of the last restore as the restore wrote it (R-BAK-022); no row before
-- the first restore. A format compares a stored document's validation time with it
-- (Q-NPM-13).
SELECT (value #>> '{}')::text AS restored_at
  FROM system_state
 WHERE key = 'restored_at';
