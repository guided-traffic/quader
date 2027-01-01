-- The Hugging Face side of the package view (formats/huggingface.md R-HF-014): the statements behind
-- internal/formatdata/huggingface. The format has no side tables; its screens read the metadata documents a remote stored
-- (the refs, the model infos, the pages of a commit's listing) from the remote's cache entries.

-- name: HuggingFaceStoredDocuments :many
-- The metadata documents the repository of the given version stores whose path lies in [lower, upper), with the blob of each, in the
-- order of their path and variant, at most max_rows. A document the upstream deleted stays stored and is listed (R-REPO-029).
SELECT e.path::text AS path,
       e.variant::text AS variant,
       e.validated_at,
       e.blob_sha256,
       b.size
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN remote_cache_entries e ON e.repo_id = p.repo_id
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE pv.id = sqlc.arg(version_id)::bigint AND e.kind = 'metadata'
   AND e.path >= sqlc.arg(lower)::text COLLATE "C" AND e.path < sqlc.arg(upper)::text COLLATE "C"
 ORDER BY e.path, e.variant
 LIMIT sqlc.arg(max_rows)::int;

-- name: HuggingFaceVersionFile :many
-- The live file of the given version at the given path, with its blob and size: a commit's model card (formats/huggingface.md
-- R-HF-018). At most one row: a version holds one item per path.
SELECT i.blob_sha256, b.size
  FROM items i
  JOIN blobs b ON b.sha256 = i.blob_sha256
 WHERE i.version_id = sqlc.arg(version_id)::bigint AND i.path = sqlc.arg(path)::text AND i.kind = 'file' AND i.trashed_at IS NULL
 LIMIT 1;

-- name: HuggingFaceRepoDocuments :many
-- The metadata documents the repository repo_id stores whose path lies in [lower, upper), as HuggingFaceStoredDocuments lists them: the
-- commit of a commit's first file reads what the remote stored before it (R-HF-014).
SELECT e.path::text AS path,
       e.variant::text AS variant,
       e.validated_at,
       e.blob_sha256,
       b.size
  FROM remote_cache_entries e
  JOIN blobs b ON b.sha256 = e.blob_sha256
 WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata'
   AND e.path >= sqlc.arg(lower)::text COLLATE "C" AND e.path < sqlc.arg(upper)::text COLLATE "C"
 ORDER BY e.path, e.variant
 LIMIT sqlc.arg(max_rows)::int;

-- name: HuggingFaceRefDocuments :many
-- The metadata documents of the given models in the repository repo_id that name their commits (formats/huggingface.md R-HF-004): per
-- model the model info (infos), the refs (refs) and the model infos at a revision, every path in [lowers, uppers); never the pages of a
-- listing. A cleanup run's protections of a page of models read them in one statement (storage.md Q-STOR-829), outside a transaction of
-- the engine, as HuggingFaceStoredDocuments lists them, at most max_rows per model; gone_at is when the upstream answered that a
-- document it once served exists no longer, null while it does; gone_here is whether the
-- repository's address answered so (Q-REPO-206370).
SELECT x.model::text AS model, d.path::text AS path, d.variant::text AS variant, d.validated_at, d.blob_sha256, d.size::bigint AS size,
       d.upstream_gone_at AS gone_at, d.gone_here::boolean AS gone_here
  FROM (SELECT unnest(sqlc.arg(models)::text[]) AS model, unnest(sqlc.arg(infos)::text[]) AS info, unnest(sqlc.arg(refs)::text[]) AS refs,
               unnest(sqlc.arg(lowers)::text[]) AS lower, unnest(sqlc.arg(uppers)::text[]) AS upper) x
 CROSS JOIN LATERAL (
       SELECT e.path, e.variant, e.validated_at, e.blob_sha256, b.size, e.upstream_gone_at,
              COALESCE(e.upstream_gone_at IS NOT NULL AND e.gone_remote_url = r.config #>> '{remote,url}', false) AS gone_here
         FROM remote_cache_entries e
         JOIN blobs b ON b.sha256 = e.blob_sha256
         JOIN repositories r ON r.id = e.repo_id
        WHERE e.repo_id = sqlc.arg(repo_id)::bigint AND e.kind = 'metadata' AND e.variant = ''
          AND (e.path IN (x.info, x.refs) OR (e.path >= x.lower COLLATE "C" AND e.path < x.upper COLLATE "C"))
        ORDER BY e.path, e.variant
        LIMIT sqlc.arg(max_rows)::int
       ) d
 ORDER BY x.model, d.path, d.variant;

-- name: HuggingFaceVersionAttributes :many
-- The attributes of the given versions as the format recorded them: a commit's origin (R-HF-014).
SELECT pv.id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
  FROM package_versions pv
 WHERE pv.id = ANY(sqlc.arg(ids)::bigint[]);

-- name: HuggingFaceCommitAttributes :many
-- The attributes of the given commits (package and commit, by position) that the repository repo_id stores, as the format recorded them:
-- what names a commit of a download's row that no branch or tag names now (R-HF-014). One statement for the rows of a page.
SELECT x.package::text AS package, x.commit_id::text AS commit_id, COALESCE(pv.attributes, '{}'::jsonb)::text AS attributes
  FROM (SELECT unnest(sqlc.arg(packages)::text[]) AS package, unnest(sqlc.arg(commits)::text[]) AS commit_id) x
  JOIN packages p ON p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = x.package
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = x.commit_id AND pv.trashed_at IS NULL;

-- name: HuggingFaceLatestFacts :many
-- What names a model's latest commit (formats/huggingface.md R-HF-014, Q-HF-53), for each given version (by id) and its model's paths
-- of the documents that name the default branch's commit (the model info, the refs and the model info of revision main): those of them
-- the version's repository stores, with their blobs, found by their key; and, as a row without a path, the live version of the version's
-- package with the newest recorded upstream date (the attribute committedAt, Q-HF-42; RFC 3339 in UTC, so its text sorts as its time).
-- One statement for the models of a page of packages.
SELECT x.version_id::bigint AS version_id, d.path::text AS path, d.validated_at, d.blob_sha256, d.size::bigint AS size,
       d.newest::text AS newest
  FROM (SELECT unnest(sqlc.arg(version_ids)::bigint[]) AS version_id, unnest(sqlc.arg(info_paths)::text[]) AS info_path,
               unnest(sqlc.arg(refs_paths)::text[]) AS refs_path, unnest(sqlc.arg(main_paths)::text[]) AS main_path) x
  JOIN package_versions pv ON pv.id = x.version_id
  JOIN packages p ON p.id = pv.package_id
  CROSS JOIN LATERAL (
       SELECT e.path, e.validated_at, e.blob_sha256, b.size, ''::text AS newest
         FROM remote_cache_entries e
         JOIN blobs b ON b.sha256 = e.blob_sha256
        WHERE e.repo_id = p.repo_id AND e.kind = 'metadata' AND e.variant = ''
          AND e.path IN (x.info_path, x.refs_path, x.main_path)
       UNION ALL
       (SELECT ''::text, NULL::timestamptz, NULL::bytea, 0::bigint, v.version
          FROM package_versions v
         WHERE v.package_id = p.id AND v.trashed_at IS NULL AND v.attributes ->> 'committedAt' IS NOT NULL
         ORDER BY (v.attributes ->> 'committedAt') COLLATE "C" DESC, v.created_at DESC, v.id DESC
         LIMIT 1)
  ) d;
