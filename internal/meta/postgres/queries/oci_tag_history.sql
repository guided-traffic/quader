-- The earlier images of a tag (formats/oci.md R-OCI-058, Q-OCI-318; migration 00254): the storage hook records the manifest a moved or
-- removed tag of a local repository named, and the tag's version page lists them while the untagged retention keeps them.

-- name: OCITagHistoryRecord :execrows
-- Records that the tag named the manifest until now, by the principal (empty, or an actor that is no principal id, for none), in the
-- commit's transaction. A manifest the name holds no row of (one the same removal took already) records nothing; a tag that named the
-- digest before renews its row.
INSERT INTO oci_tag_history (repo_id, name, tag, digest, replaced_at, replaced_by)
SELECT m.repo_id, m.name, sqlc.arg(tag)::text, m.digest, now(),
       CASE WHEN sqlc.arg(actor)::text ~ '^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$' THEN sqlc.arg(actor)::text::uuid END
  FROM oci_manifests m
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)::bytea
ON CONFLICT (repo_id, name, tag, digest) DO UPDATE SET replaced_at = EXCLUDED.replaced_at, replaced_by = EXCLUDED.replaced_by;

-- name: OCIEarlierImages :many
-- The earlier images of the tags with the given version ids, newest first, at most per_version each, with their number (total): the
-- recorded manifests the tag does not name now whose manifest item is live (one in the trash is not pullable). Per image what the page
-- shows: who replaced it, what its size is made of (as OCITagSizes counts it), its platforms (an index's children without the attestation
-- entries, at most max_platforms with the number of the others in platform_names_more; an image's configuration's own), whether a tag names it or an index a tag names lists it (tagged: the retention does not run),
-- and from when the retention counts: the later of the sweep's mark (else the replacement) and the manifest's last pull by digest (else
-- its creation). retention_days is the repository's own value, 0 for the installation's. A remote's tag (a negative id) has none.
WITH tags AS (
  SELECT pv.id, p.repo_id, p.name, pv.version, ti.blob_sha256 AS current_digest,
         COALESCE(CASE WHEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays') ~ '^[0-9]{1,4}$'
                       THEN (r.config -> 'oci' ->> 'untaggedManifestRetentionDays')::int END, 0)::int AS retention_days
    FROM package_versions pv
    JOIN packages p ON p.id = pv.package_id
    JOIN repositories r ON r.id = p.repo_id
    JOIN items ti ON ti.id = pv.lead_item_id
   WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) AND pv.trashed_at IS NULL AND ti.trashed_at IS NULL AND r.class = 'local'
)
SELECT t.id AS version_id, t.retention_days, e.digest, e.replaced_at, e.replaced_by, e.content_size,
       e.children, e.children_stored, e.children_size, e.platforms, e.platforms_stored, e.platforms_size,
       e.platform_names, e.platform_names_more, e.tagged, e.kept_from, e.total
FROM tags t
CROSS JOIN LATERAL (
  SELECT h.digest, h.replaced_at, COALESCE(pr.name, '')::text AS replaced_by, m.content_size,
         k.children, k.children_stored, k.children_size, k.platforms, k.platforms_stored, k.platforms_size,
         COALESCE(k.platform_names, CASE WHEN m.config_facts -> 'image' ->> 'os' <> '' THEN ARRAY[concat_ws('/',
           m.config_facts -> 'image' ->> 'os', NULLIF(m.config_facts -> 'image' ->> 'architecture', ''),
           NULLIF(m.config_facts -> 'image' ->> 'variant', ''))] END, '{}')::text[] AS platform_names,
         GREATEST(k.platform_names_total - sqlc.arg(max_platforms)::int, 0)::bigint AS platform_names_more,
         EXISTS (SELECT 1 FROM items g
                  WHERE g.repo_id = h.repo_id AND g.parent_path = h.name || '/_tags' AND g.kind = 'file' AND g.trashed_at IS NULL
                    AND g.path !~ '/_tags/sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
                    AND (g.blob_sha256 = h.digest
                         OR g.blob_sha256 IN (SELECT x.manifest FROM oci_references x
                                               WHERE x.repo_id = h.repo_id AND x.name = h.name AND x.target = h.digest AND x.kind = 'manifest')))::boolean
           AS tagged,
         GREATEST(COALESCE(m.unreachable_since, h.replaced_at), i.created_at, COALESCE(s.last_download_at, i.created_at))::timestamptz
           AS kept_from,
         count(*) OVER ()::bigint AS total
    FROM oci_tag_history h
    JOIN oci_manifests m ON m.repo_id = h.repo_id AND m.name = h.name AND m.digest = h.digest
    JOIN items i ON i.repo_id = h.repo_id AND i.path = h.name || '/_manifests/sha256:' || encode(h.digest, 'hex')
                AND i.kind = 'file' AND i.trashed_at IS NULL
    LEFT JOIN item_download_stats s ON s.item_id = i.id
    LEFT JOIN principal pr ON pr.id = h.replaced_by
    CROSS JOIN LATERAL (
      SELECT count(r.target)::bigint AS children,
             count(c.digest)::bigint AS children_stored,
             LEAST(COALESCE(sum(c.content_size), 0), 9223372036854775807)::bigint AS children_size,
             (count(r.target) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'))::bigint AS platforms,
             (count(c.digest) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'))::bigint AS platforms_stored,
             LEAST(COALESCE(sum(c.content_size) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'), 0), 9223372036854775807)::bigint
               AS platforms_size,
             (array_agg(DISTINCT r.platform ORDER BY r.platform)
               FILTER (WHERE r.platform IS NOT NULL AND r.platform <> 'unknown/unknown'))[1:sqlc.arg(max_platforms)::int] AS platform_names,
             count(DISTINCT r.platform) FILTER (WHERE r.platform IS NOT NULL AND r.platform <> 'unknown/unknown') AS platform_names_total
        FROM oci_references r
        LEFT JOIN oci_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
       WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'manifest'
    ) k
   WHERE h.repo_id = t.repo_id AND h.name = t.name AND h.tag = t.version AND h.digest <> t.current_digest
   ORDER BY h.replaced_at DESC, h.digest
   LIMIT sqlc.arg(per_version)::int
) e
ORDER BY t.id, e.replaced_at DESC, e.digest;
