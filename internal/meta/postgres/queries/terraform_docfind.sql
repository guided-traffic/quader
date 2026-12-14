-- name: TerraformDocFind :many
-- The versions of the given Terraform repositories (qualified names, <project>/<key>) whose documentation holds a resource or a data
-- source named name as a configuration writes it (R-API-029, Q-TF-82): <type>_<slug>, the type the last segment of the provider's
-- address, or a slug that already starts with <type>_. slugs are the slugs name can end in (name itself and the part after its first
-- underscore, since a provider's type holds none), which tf_doc_pages_names (00272) reads. Live versions only, at most max_rows; the caller asks for one more than it
-- accepts and keeps the versions whose wiki the subject may read.
SELECT DISTINCT pv.id
  FROM tf_doc_pages d
  JOIN repositories r ON r.id = d.repo_id
  JOIN project rp ON rp.id = r.project_id
  JOIN packages p ON p.repo_id = d.repo_id AND p.name = d.name COLLATE "default"
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = d.version COLLATE "default"
 WHERE d.kind IN ('resources', 'data-sources') AND d.slug = ANY(sqlc.arg(slugs)::text[])
   AND r.format = 'terraform' AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND pv.trashed_at IS NULL
   AND (CASE WHEN starts_with(d.slug, split_part(d.name, '/', 2) || '_') THEN d.slug::text
             ELSE split_part(d.name, '/', 2) || '_' || d.slug END) = sqlc.arg(name)::text
 ORDER BY pv.id
 LIMIT sqlc.arg(max_rows)::int;
