-- The statements of a local Hugging Face repository (formats/huggingface.md R-HF-020, R-HF-036, R-HF-045): the rows of a commit, its
-- listing and its package's branches and tags (migrations 00268 and 00318; a package is a model or a dataset), written in the transaction
-- that writes the commit's items and read by the routes of L1. A commit is visible while its version row is live: a trashed version
-- hides its commit, its listing and the names on it.

-- name: HuggingFacePutLocalCommit :exec
-- Records a commit on its version row.
INSERT INTO huggingface_commits (version_id, repo_id, package, commit_id, parent_id, summary, description)
VALUES (sqlc.arg(version_id)::bigint, sqlc.arg(repo_id)::bigint, sqlc.arg(package)::text, sqlc.arg(commit_id)::text,
        NULLIF(sqlc.arg(parent_id)::text, ''), sqlc.arg(summary)::text, sqlc.arg(description)::text);

-- name: HuggingFacePutLocalFiles :exec
-- The listing of a commit, one row per file. The files travel as one JSON array of {"path", "size", "sha256": "<hex>", "git": "<hex>"}
-- (sqlc has no multi-array unnest); an empty git is an LFS file.
INSERT INTO huggingface_commit_files (version_id, path, size, sha256, git_sha1)
SELECT sqlc.arg(version_id)::bigint, e ->> 'path', (e ->> 'size')::bigint, decode(e ->> 'sha256', 'hex'),
       CASE WHEN e ->> 'git' = '' THEN NULL ELSE decode(e ->> 'git', 'hex') END
  FROM jsonb_array_elements(sqlc.arg(files)::jsonb) AS e;

-- name: HuggingFaceLocalCommit :many
-- The live commit of a package by its ID, with its version's time and the time of the package's first live commit. At most one row.
SELECT c.version_id, c.commit_id::text AS commit_id, COALESCE(c.parent_id, '')::text AS parent_id, c.summary, c.description,
       pv.created_at,
       (SELECT min(fv.created_at) FROM huggingface_commits f JOIN package_versions fv ON fv.id = f.version_id
         WHERE f.repo_id = c.repo_id AND f.package = c.package AND fv.trashed_at IS NULL)::timestamptz AS package_created_at
  FROM huggingface_commits c
  JOIN package_versions pv ON pv.id = c.version_id
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.package = sqlc.arg(package)::text AND c.commit_id = sqlc.arg(commit_id)::text
   AND pv.trashed_at IS NULL
 LIMIT 1;

-- name: HuggingFaceLocalFiles :many
-- The listing of a commit in the order of its paths, at most max_rows.
SELECT path::text AS path, size, sha256, git_sha1
  FROM huggingface_commit_files
 WHERE version_id = sqlc.arg(version_id)::bigint
 ORDER BY path
 LIMIT sqlc.arg(max_rows)::int;

-- name: HuggingFaceLocalRefs :many
-- The branches and tags of a package whose commit is live, by kind and name, at most max_rows; without the tags' messages, which no list
-- shows.
SELECT r.name::text AS name, r.kind, c.commit_id::text AS commit_id, r.version_id, r.created_at
  FROM huggingface_refs r
  JOIN huggingface_commits c ON c.version_id = r.version_id
  JOIN package_versions pv ON pv.id = r.version_id
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.package = sqlc.arg(package)::text AND pv.trashed_at IS NULL
 ORDER BY r.kind, r.name
 LIMIT sqlc.arg(max_rows)::int;

-- name: HuggingFaceCountLocalRefs :one
-- How many branches and tags of a package name a live commit: what a new name and a restore from the trash are held to under the package
-- row's lock (R-HF-026, R-HF-036, Q-HF-185).
SELECT count(*)
  FROM huggingface_refs r
  JOIN package_versions pv ON pv.id = r.version_id
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.package = sqlc.arg(package)::text AND pv.trashed_at IS NULL;

-- name: HuggingFaceLocalRef :many
-- A branch or tag of a package by its name, when its commit is live. At most one row.
SELECT r.name::text AS name, r.kind, c.commit_id::text AS commit_id, r.version_id, r.message, r.created_at
  FROM huggingface_refs r
  JOIN huggingface_commits c ON c.version_id = r.version_id
  JOIN package_versions pv ON pv.id = r.version_id
 WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.package = sqlc.arg(package)::text AND r.name = sqlc.arg(name)::text
   AND pv.trashed_at IS NULL
 LIMIT 1;

-- name: HuggingFaceLocalFilesBySHA256 :many
-- The files of a package's live commits by their SHA-256, one per SHA-256 of the list, with its commit and the size of its live item:
-- what an LFS batch skips and a commit's lfsFile takes from what the package stores (R-HF-027, R-HF-025, Q-HF-75). One statement for the
-- whole list: the package's commits come by the unique index of (repo_id, package, commit_id), their files by their version, and each
-- file's item by items_live_path at prefix || commit || '/' || path (huggingface.FilePath, prefix "models/{id}/" or "datasets/{id}/"), a
-- live file. Of several files of one SHA-256 the newest commit's is taken. Measured (2026-12-14, 11,600 file rows, 51,000 versions; a
-- model of 200 commits of 20 files): no scan of a table; the read is the model's 4,000 file rows, filtered (top node Unique, cost 1,273,
-- 3.8 ms custom and 9 ms generic for 100 sums). No index on sha256: with one, the planner chose in one of two measured states a merge
-- join of 7 million rows (1.4 s).
SELECT DISTINCT ON (f.sha256) f.sha256, c.commit_id::text AS commit_id, f.path::text AS path, COALESCE(i.size, 0)::bigint AS size
  FROM huggingface_commits c
  JOIN package_versions pv ON pv.id = c.version_id
  JOIN huggingface_commit_files f ON f.version_id = c.version_id
  JOIN items i ON i.repo_id = c.repo_id AND i.path = sqlc.arg(prefix)::text || c.commit_id || '/' || f.path AND i.trashed_at IS NULL
               AND i.kind = 'file'
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.package = sqlc.arg(package)::text AND f.sha256 = ANY(sqlc.arg(sums)::bytea[])
   AND pv.trashed_at IS NULL
 ORDER BY f.sha256, c.version_id DESC;

-- name: HuggingFaceLocalPackageExists :one
-- Whether a package holds a live commit.
SELECT EXISTS (
  SELECT 1 FROM huggingface_commits c JOIN package_versions pv ON pv.id = c.version_id
   WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.package = sqlc.arg(package)::text AND pv.trashed_at IS NULL
)::boolean AS found;

-- name: HuggingFaceSetLocalRef :exec
-- Points a branch or a tag at a commit: a new name is created, a name of the same kind moves (a tag only by its delete and create, which
-- the caller decides). A name of the other kind keeps its kind and target: the caller refuses it first (Q-HF-77).
INSERT INTO huggingface_refs (repo_id, package, name, kind, version_id, message)
VALUES (sqlc.arg(repo_id)::bigint, sqlc.arg(package)::text, sqlc.arg(name)::text, sqlc.arg(kind)::text, sqlc.arg(version_id)::bigint,
        sqlc.arg(message)::text)
ON CONFLICT (repo_id, package, name) DO UPDATE SET version_id = EXCLUDED.version_id, message = EXCLUDED.message
 WHERE huggingface_refs.kind = EXCLUDED.kind;

-- name: HuggingFaceDeleteLocalRef :execrows
-- Deletes a branch or a tag of a package by its name.
DELETE FROM huggingface_refs
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND package = sqlc.arg(package)::text AND name = sqlc.arg(name)::text;

-- name: HuggingFaceLocalNames :many
-- The branches and tags that name the given commits (their version rows), by commit and name: what a removal of a commit refuses, what a
-- commit keeps in the trash and what a cleanup rule keeps (R-HF-036, R-HF-004).
SELECT version_id, name::text AS name, kind, message
  FROM huggingface_refs
 WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[])
 ORDER BY version_id, name;

-- name: HuggingFaceLocalCommitViews :many
-- The summaries of the given commits (their version rows) with the branches and tags that name each, by kind and name: what the screens
-- name a local commit by (R-HF-037). A commit no name names has one row with an empty name; a version row of no local commit has none.
SELECT c.version_id, c.summary, COALESCE(r.name, '')::text AS name, COALESCE(r.kind, '')::text AS kind
  FROM huggingface_commits c
  LEFT JOIN huggingface_refs r ON r.version_id = c.version_id
 WHERE c.version_id = ANY(sqlc.arg(version_ids)::bigint[])
 ORDER BY c.version_id, r.kind, r.name;

-- name: HuggingFaceLocalCommitSizes :many
-- The size of each of the given commits (their version rows): the sum of the sizes of its files, a file of two commits counted in each. A
-- commit without files is absent.
SELECT version_id, sum(size)::bigint AS size
  FROM huggingface_commit_files
 WHERE version_id = ANY(sqlc.arg(version_ids)::bigint[])
 GROUP BY version_id;

-- name: HuggingFaceLocalCommitNames :many
-- What names the given live commits (package and commit, by position): each one's time, the one its version recorded, else when it was
-- made, and at most max_refs of the branches and tags on it, the default branch first and then by kind and name (R-HF-014, api-and-ui.md
-- R-UI-283). A commit no name names has one row with an empty name. One statement for the folders of a page: a commit by its unique key, its
-- names by huggingface_refs_version.
SELECT c.package::text AS package, c.commit_id::text AS commit_id, COALESCE(pv.attributes ->> 'committedAt', '')::text AS committed_at,
       pv.created_at, COALESCE(r.name, '')::text AS name, COALESCE(r.kind, '')::text AS kind
  FROM (SELECT DISTINCT unnest(sqlc.arg(packages)::text[]) AS package, unnest(sqlc.arg(commits)::text[]) AS commit_id) x
  JOIN huggingface_commits c ON c.repo_id = sqlc.arg(repo_id)::bigint AND c.package = x.package AND c.commit_id = x.commit_id
  JOIN package_versions pv ON pv.id = c.version_id AND pv.trashed_at IS NULL
  LEFT JOIN LATERAL (
       SELECT n.name, n.kind, row_number() OVER (ORDER BY (n.kind = 'branch' AND n.name = sqlc.arg(default_branch)::text) DESC, n.kind, n.name) AS place
         FROM huggingface_refs n
        WHERE n.version_id = c.version_id
        ORDER BY place
        LIMIT sqlc.arg(max_refs)::int) r ON true
 ORDER BY c.package, c.commit_id, r.place;

-- name: HuggingFaceLocalPackageNames :many
-- The live commits the branches and tags of the given packages name, by package and name, at most max_rows per package: a cleanup run's
-- protections of a page of packages in one statement (R-HF-004, storage.md Q-STOR-829). The names a deleted model left on its commits in
-- the trash stay out: with those of the model created again under its ID they could pass the bound of one model (Q-HF-185).
SELECT m.package::text AS package, n.name::text AS name, n.kind::text AS kind, n.commit_id::text AS commit_id
  FROM (SELECT unnest(sqlc.arg(packages)::text[]) AS package) m
 CROSS JOIN LATERAL (
       SELECT r.name, r.kind, c.commit_id
         FROM huggingface_refs r
         JOIN huggingface_commits c ON c.version_id = r.version_id
         JOIN package_versions pv ON pv.id = r.version_id
        WHERE r.repo_id = sqlc.arg(repo_id)::bigint AND r.package = m.package AND pv.trashed_at IS NULL
        ORDER BY r.name
        LIMIT sqlc.arg(max_rows)::int
       ) n
 ORDER BY m.package, n.name;

-- name: HuggingFaceLiveVersionFiles :many
-- The paths of the live files of a version, at most max_rows: what a removal of some of a commit's files leaves (R-HF-036).
SELECT path::text AS path
  FROM items
 WHERE version_id = sqlc.arg(version_id)::bigint AND kind = 'file' AND trashed_at IS NULL
 ORDER BY path
 LIMIT sqlc.arg(max_rows)::int;

-- name: HuggingFaceTrashedHistories :many
-- The histories of a package, each named by its first commit (the version's attributes.root, Q-HF-80), whose trashed commits hold a
-- trashed file: an empty commit of a deleted package goes to the trash while its history has one there, and is deleted for good otherwise
-- (Q-HF-126). trash: reads the trashed commits and files on purpose.
SELECT DISTINCT (pv.attributes ->> 'root')::text AS root
  FROM huggingface_commits c
  JOIN package_versions pv ON pv.id = c.version_id
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.package = sqlc.arg(package)::text AND pv.trashed_at IS NOT NULL
   AND pv.attributes ->> 'root' IS NOT NULL
   AND EXISTS (SELECT 1 FROM items i WHERE i.version_id = pv.id AND i.trashed_at IS NOT NULL)
 ORDER BY 1;

-- name: HuggingFaceRestoreEmptyCommits :many
-- Brings the trashed commits of a package that hold no file back with a restore of a commit of their history (Q-HF-126), with the commit
-- rows, the empty listing and the names that hang on them, where no live row of their version exists; the restored version rows come
-- back. trash: a commit holds no file when no item row, live or trashed, names its version.
UPDATE package_versions pv
   SET trashed_at = NULL
  FROM huggingface_commits c
 WHERE c.version_id = pv.id AND c.repo_id = sqlc.arg(repo_id)::bigint AND c.package = sqlc.arg(package)::text
   AND pv.trashed_at IS NOT NULL AND pv.attributes ->> 'root' = ANY(sqlc.arg(roots)::text[])
   AND NOT EXISTS (SELECT 1 FROM items i WHERE i.version_id = pv.id)
   AND NOT EXISTS (SELECT 1 FROM package_versions l WHERE l.package_id = pv.package_id AND l.version = pv.version AND l.trashed_at IS NULL)
RETURNING pv.id;

-- name: HuggingFaceEmptyCommitsWithoutHistory :many
-- The trashed commits of a package that hold no file and whose history has no trashed commit with a file left: the purge of the trash that
-- took the last of those deletes them (Q-HF-126). trash: reads the trashed commits and files on purpose.
SELECT pv.id
  FROM huggingface_commits c
  JOIN package_versions pv ON pv.id = c.version_id
 WHERE c.repo_id = sqlc.arg(repo_id)::bigint AND c.package = sqlc.arg(package)::text AND pv.trashed_at IS NOT NULL
   AND NOT EXISTS (SELECT 1 FROM items i WHERE i.version_id = pv.id)
   AND NOT EXISTS (
         SELECT 1
           FROM huggingface_commits fc
           JOIN package_versions fv ON fv.id = fc.version_id
          WHERE fc.repo_id = c.repo_id AND fc.package = c.package AND fv.trashed_at IS NOT NULL
            AND fv.attributes ->> 'root' IS NOT DISTINCT FROM pv.attributes ->> 'root'
            AND EXISTS (SELECT 1 FROM items i WHERE i.version_id = fv.id AND i.trashed_at IS NOT NULL))
 ORDER BY pv.id;
