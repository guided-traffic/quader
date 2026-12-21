-- What the screens and the search read of VS Code extension versions (internal/formatdata/vsx/view.go; formats/vsx.md R-VSX-025): a
-- version's .vsix files are reached through the generic version their items link, live and not in the trash.

-- name: VsxViewFiles :many
-- Every live .vsix of the given versions, one per target platform, with its signature's check and the stored item the readme and the
-- icon are read from.
SELECT i.version_id::bigint AS version_id, f.platform, f.signature, f.key_id, i.path, COALESCE(i.size, 0)::bigint AS size,
       i.blob_sha256
  FROM items i
  JOIN vsx_files f ON f.item_id = i.id AND f.repo_id = i.repo_id
 WHERE i.version_id = ANY(sqlc.arg(version_ids)::bigint[]) AND i.trashed_at IS NULL
 ORDER BY i.version_id, f.platform;

-- name: VsxViewFind :many
-- Versions of the given VS Code extension repositories (qualified names, <project>/<key>) with a live .vsix whose extension's display
-- name or description contains the text in any case (text is textfold.Pattern of it, Q-HA-511; R-API-062). The repositories bound the
-- scan. At most max_rows ids; the caller asks for one more than it accepts and intersects them with what the subject may read.
SELECT DISTINCT i.version_id::bigint AS version_id
  FROM vsx_files f
  JOIN items i ON i.id = f.item_id AND i.repo_id = f.repo_id
  JOIN vsx_extensions e ON e.repo_id = f.repo_id AND e.folded = f.folded
  JOIN repositories r ON r.id = f.repo_id
  JOIN project rp ON rp.id = r.project_id
 WHERE i.trashed_at IS NULL AND i.version_id IS NOT NULL AND r.format = 'vsx'
   AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND (e.display_name ~ sqlc.arg(text)::text OR COALESCE(e.facts ->> 'description', '') ~ sqlc.arg(text)::text)
 ORDER BY version_id
 LIMIT sqlc.arg(max_rows)::int;

-- name: VsxStoredVersions :many
-- At most max_rows versions of an extension of a repository that hold a live .vsix, newest first: by the upstream's time where the
-- version's rows name one, the newest arrival otherwise (R-EP-016).
SELECT f.version::text AS version
  FROM vsx_files f
  JOIN items i ON i.id = f.item_id AND i.repo_id = f.repo_id AND i.trashed_at IS NULL
  LEFT JOIN vsx_versions v ON v.repo_id = f.repo_id AND v.folded = f.folded AND v.version = f.version AND v.platform = f.platform
 WHERE f.repo_id = sqlc.arg(repo_id)::bigint AND f.folded = sqlc.arg(folded)::text
 GROUP BY f.version
 ORDER BY max(v.published_at) DESC NULLS LAST, max(i.id) DESC
 LIMIT sqlc.arg(max_rows)::int;
