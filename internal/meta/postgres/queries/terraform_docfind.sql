-- name: TerraformDocFind :many
-- The versions of the given Terraform repositories (qualified names, <project>/<key>) whose documentation holds a resource or a data
-- source named name as a configuration writes it (R-API-029, Q-TF-82): <type>_<slug>, the type the last segment of the provider's
-- address (a remote's provider has three, <hostname>/<namespace>/<type>), or a slug that already starts with <type>_. slugs are the
-- slugs name can end in (name itself and the part after its first underscore, since a provider's type holds none). The pages are read
-- first, through tf_doc_pages_names (00272), in a materialized step: a generic plan otherwise starts at the repositories and reads every
-- page of each for each of its packages (measured, TestR_TF_024_TheDocumentationStatementsReadTheirIndexes). Live versions only, at most
-- max_rows, the ones stored last (the highest id first: the suggestions' rung D offers the newest, api-and-ui.md Q-API-569); the caller
-- asks for one more than it accepts and keeps the versions whose wiki the subject may read.
WITH hit AS MATERIALIZED (
  SELECT DISTINCT d.repo_id, d.name, d.version
    FROM tf_doc_pages d
   WHERE d.kind IN ('resources', 'data-sources') AND d.slug = ANY(sqlc.arg(slugs)::text[])
     AND (CASE WHEN starts_with(d.slug, split_part(d.name, '/', -1) || '_') THEN d.slug::text
               ELSE split_part(d.name, '/', -1) || '_' || d.slug END) = sqlc.arg(name)::text
)
SELECT DISTINCT pv.id
  FROM hit d
  JOIN repositories r ON r.id = d.repo_id
  JOIN project rp ON rp.id = r.project_id
  JOIN packages p ON p.repo_id = d.repo_id AND p.name = d.name COLLATE "default"
  JOIN package_versions pv ON pv.package_id = p.id AND pv.version = d.version COLLATE "default"
 WHERE r.format = 'terraform' AND (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND pv.trashed_at IS NULL
 ORDER BY pv.id DESC
 LIMIT sqlc.arg(max_rows)::int;
