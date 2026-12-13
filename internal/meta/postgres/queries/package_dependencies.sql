-- Who depends on a package (api-and-ui.md R-API-086): the writes of the table package_dependencies (migration 00139), which a format's
-- extractor fills where the version's facts are written (internal/packages/dependents), and the selection of the task describe's
-- entry that fills it for what was stored before. The reads of the package view are in queries/package_view.sql
-- (PackageViewDependents, PackageViewDependentVersions, PackageViewProvided).
--
-- The mark of a version (package_dependency_reads) is the lock of its rows: every writer takes it before it clears and writes them, the
-- extractor unconditionally (PackageDependenciesMark), the task only where no current mark is there (PackageDependenciesClaim). The
-- writers of a version so run one after the other, and the task never replaces what an extractor wrote meanwhile.

-- name: PackageDependenciesClear :exec
-- The rows of a version before they are written again, after its mark: a version's dependencies are replaced, never merged.
DELETE FROM package_dependencies WHERE version_id = sqlc.arg(version_id)::bigint;

-- name: PackageDependenciesMark :exec
-- Marks a version read by the extractor of version reader and locks the mark until the transaction ends; the extractor's first statement
-- for the version, before it clears and writes the rows. A version that no longer exists writes nothing.
INSERT INTO package_dependency_reads (version_id, reader)
SELECT pv.id, sqlc.arg(reader)::integer FROM package_versions pv WHERE pv.id = sqlc.arg(version_id)::bigint
ON CONFLICT (version_id) DO UPDATE SET reader = EXCLUDED.reader;

-- name: PackageDependenciesClaim :many
-- The task describe's mark: marks the versions read by the extractor of version reader where no mark of that reader or a later one is
-- there, and returns those, the versions the task writes. A version an extractor marks in an open transaction is waited for and then
-- left. The marks are taken in version order, so that two claims never wait for each other.
INSERT INTO package_dependency_reads (version_id, reader)
SELECT pv.id, sqlc.arg(reader)::integer FROM package_versions pv WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) ORDER BY pv.id
ON CONFLICT (version_id) DO UPDATE SET reader = EXCLUDED.reader WHERE package_dependency_reads.reader < EXCLUDED.reader
RETURNING version_id;

-- name: PackageDependenciesPut :exec
-- The rows of a version, with its repository, after its mark (PackageDependenciesMark or PackageDependenciesClaim). The four lists are
-- side by side (unnest in the select list zips arrays of one length); a row that is there already is kept. A version that no longer
-- exists writes nothing.
INSERT INTO package_dependencies (version_id, repo_id, name, kind, range, provides)
SELECT pv.id, p.repo_id, d.name, d.kind, d.range, d.provides
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
 CROSS JOIN (SELECT unnest(sqlc.arg(names)::text[]) AS name, unnest(sqlc.arg(kinds)::text[]) AS kind,
                    unnest(sqlc.arg(ranges)::text[]) AS range, unnest(sqlc.arg(provides)::boolean[]) AS provides) d
 WHERE pv.id = sqlc.arg(version_id)::bigint
ON CONFLICT DO NOTHING;

-- name: PackageDependenciesVersionOfItem :many
-- The version a file belongs to (items.version_id): a Debian package file and an Ansible Galaxy archive name their version by their item.
SELECT version_id::bigint AS version_id FROM items WHERE id = sqlc.arg(item_id)::bigint AND version_id IS NOT NULL AND trashed_at IS NULL;

-- name: PackageDependenciesUnread :many
-- The live versions of the formats after the cursor (by version id) whose dependencies no extractor of version reader or later has read:
-- what the task describe's entry reads, at most row_limit of them, oldest id first.
SELECT pv.id AS version_id, r.format
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN repositories r ON r.id = p.repo_id
 WHERE pv.id > sqlc.arg(after)::bigint AND pv.trashed_at IS NULL
   AND r.format = ANY(sqlc.arg(formats)::text[])
   AND NOT EXISTS (SELECT 1 FROM package_dependency_reads d WHERE d.version_id = pv.id AND d.reader >= sqlc.arg(reader)::integer)
 ORDER BY pv.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: PackageDependenciesNPMManifests :many
-- The stored manifests of npm versions, which name their dependencies (npm_versions.manifest; a local publish's and a remote's described
-- version's).
SELECT version_id, manifest FROM npm_versions WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[]);

-- name: PackageDependenciesNuGetMetadata :many
-- The stored metadata of NuGet versions, whose dependencyGroups name their dependencies (nuget_version.metadata).
SELECT version_id, metadata FROM nuget_version WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[]);

-- name: PackageDependenciesDebControls :many
-- The control paragraphs of the live package files of Debian versions, one per architecture: a version depends on what any of its files
-- depends on.
SELECT i.version_id::bigint AS version_id, b.control
  FROM items i
  JOIN deb_binaries b ON b.item_id = i.id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL
 ORDER BY i.version_id, b.item_id;

-- name: PackageDependenciesAnsible :many
-- The stored dependencies of Ansible Galaxy collection versions (ansible_collection_versions.dependencies), by the version of their archive.
SELECT i.version_id::bigint AS version_id, a.dependencies
  FROM items i
  JOIN ansible_collection_versions a ON a.item_id = i.id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL;
