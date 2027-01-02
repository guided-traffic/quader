-- The statements of the OCI data port for manifests: the rows a push writes, the checks it makes under the package's lock, and
-- the reads of the package view (internal/formatdata/oci/store_manifests.go; R-OCI-007, R-OCI-013, R-OCI-031, R-OCI-033).
-- A digest travels as bytea; the format's paths are built by the format and arrive as text.

-- name: OCIPutManifest :exec
-- Records a manifest of an image name; its row is a function of its bytes, so one that is recorded already keeps what it holds. Only
-- the facts of an image's configuration (R-OCI-040) that a row lacks are written again, when the configuration was not read. A
-- configuration that another manifest of the name names was read already when that one's was: its facts are a function of the config's
-- bytes, so they are taken over. A Helm chart's README and values (chart_files, Q-OCI-348) are kept and taken over the same way, by the
-- digest of its content layer. A row that waits for a build cache's config (cache_config_unread, Q-OCI-5740) takes what a later push read
-- of it, and one that waits for its layers (layers_unread, signatures.md R-SIG-063) what a later push read of them; a row that does not wait
-- keeps what it is. The mark of Quader's own attestation (receipt, signatures.md R-SIG-054) is set and never taken back.
INSERT INTO oci_manifests (repo_id, name, digest, media_type, artifact_type, subject, size, content_size, annotations, annotations_cut,
                           attachment, receipt, image, layers_unread, cache_config_unread, config_digest, blobs, config_facts, chart_layer, chart_files)
VALUES (
  sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(digest)::bytea, sqlc.arg(media_type)::text,
  NULLIF(sqlc.arg(artifact_type)::text, ''), sqlc.narg(subject)::bytea, sqlc.arg(size)::bigint, sqlc.arg(content_size)::bigint,
  sqlc.narg(annotations)::jsonb, sqlc.arg(annotations_cut)::boolean, sqlc.arg(attachment)::boolean, sqlc.arg(receipt)::boolean, sqlc.arg(image)::boolean,
  sqlc.arg(layers_unread)::boolean,
  sqlc.narg(cache_config_unread)::bytea, sqlc.narg(config_digest)::bytea, sqlc.narg(blobs)::jsonb,
  COALESCE(sqlc.narg(config_facts)::jsonb,
           (SELECT s.config_facts FROM oci_manifests s
             WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.name = sqlc.arg(name)::text
               AND s.config_digest = sqlc.narg(config_digest)::bytea AND s.config_facts IS NOT NULL
             LIMIT 1)),
  sqlc.narg(chart_layer)::bytea,
  COALESCE(sqlc.narg(chart_files)::jsonb,
           (SELECT s.chart_files FROM oci_manifests s
             WHERE s.repo_id = sqlc.arg(repo_id)::bigint AND s.name = sqlc.arg(name)::text
               AND s.chart_layer = sqlc.narg(chart_layer)::bytea AND s.chart_files IS NOT NULL
             LIMIT 1))
)
ON CONFLICT (repo_id, name, digest) DO UPDATE
   SET config_facts = COALESCE(oci_manifests.config_facts, EXCLUDED.config_facts),
       chart_files = COALESCE(oci_manifests.chart_files, EXCLUDED.chart_files),
       receipt = oci_manifests.receipt OR EXCLUDED.receipt,
       image = CASE WHEN oci_manifests.cache_config_unread IS NULL AND NOT oci_manifests.layers_unread THEN oci_manifests.image ELSE EXCLUDED.image END,
       attachment = CASE WHEN oci_manifests.layers_unread THEN EXCLUDED.attachment ELSE oci_manifests.attachment END,
       layers_unread = oci_manifests.layers_unread AND EXCLUDED.layers_unread,
       cache_config_unread = CASE WHEN oci_manifests.cache_config_unread IS NULL THEN NULL ELSE EXCLUDED.cache_config_unread END
 WHERE (oci_manifests.config_facts IS NULL AND EXCLUDED.config_facts IS NOT NULL)
    OR (oci_manifests.chart_files IS NULL AND EXCLUDED.chart_files IS NOT NULL)
    OR (oci_manifests.cache_config_unread IS NOT NULL AND EXCLUDED.cache_config_unread IS NULL)
    OR (oci_manifests.layers_unread AND NOT EXCLUDED.layers_unread)
    OR (EXCLUDED.receipt AND NOT oci_manifests.receipt);

-- name: OCIConfigWaiting :many
-- The manifests of the name that name the blob as a configuration not read yet (an image's, R-OCI-040, or a Helm chart's, R-OCI-042):
-- the question of every commit of a blob, answered from the partial index of such manifests, whose answer is the read the commit queues.
SELECT digest FROM oci_manifests
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND config_digest = sqlc.arg(config_digest)::bytea
   AND config_facts IS NULL
 ORDER BY digest
 LIMIT 64;

-- name: OCIChartWaiting :many
-- The Helm charts of the name whose content layer is the blob and whose README and values are not read yet (R-OCI-042, Q-OCI-348): the
-- other question of every commit of a blob, answered from the partial index of such manifests.
SELECT digest FROM oci_manifests
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND chart_layer = sqlc.arg(chart_layer)::bytea
   AND chart_files IS NULL
 ORDER BY digest
 LIMIT 64;

-- name: OCICacheConfigWaiting :many
-- The manifests of the name that are images only until the blob, which each names as a build cache's config, was read (Q-OCI-5740): the
-- third question of every commit of a blob, answered from the partial index of such manifests.
SELECT digest FROM oci_manifests
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND cache_config_unread = sqlc.arg(cache_config)::bytea
 ORDER BY digest
 LIMIT 64;

-- name: OCILayersWaiting :many
-- The manifests of the name that wait for their layers to be read and name the blob (signatures.md R-SIG-063): the fourth question of every
-- commit of a blob, answered from the partial index of such manifests.
SELECT m.digest FROM oci_manifests m
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.layers_unread
   AND EXISTS (SELECT 1 FROM oci_references r
                WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.target = sqlc.arg(layer)::bytea)
 ORDER BY m.digest
 LIMIT 64;

-- name: OCIWaitingLayers :many
-- The layers of a manifest that waits for them (signatures.md R-SIG-063), in its order, each with the stored size of its item under the
-- name (-1 for one the repository does not hold). No row for a manifest that does not wait.
SELECT (l.layer ->> 'digest')::text AS digest,
       COALESCE((SELECT i.size FROM items i
                  WHERE i.repo_id = m.repo_id AND i.path = m.name || '/_blobs/' || (l.layer ->> 'digest')
                    AND i.kind = 'file' AND i.trashed_at IS NULL), -1)::bigint AS size
  FROM oci_manifests m
 CROSS JOIN LATERAL jsonb_array_elements(m.blobs -> 'layers') WITH ORDINALITY AS l(layer, n)
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)::bytea AND m.layers_unread
 ORDER BY l.n;

-- name: OCISettleLayers :execrows
-- Records what the layers of a waiting manifest say (signatures.md R-SIG-063): an attachment, or an artifact and an image. A row that does
-- not wait keeps what it is.
UPDATE oci_manifests
   SET attachment = sqlc.arg(attachment)::boolean, image = NOT sqlc.arg(attachment)::boolean, layers_unread = false
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = sqlc.arg(digest)::bytea AND layers_unread;

-- name: OCIDescribeTarget :many
-- What the job oci-describe reads of a manifest (R-OCI-040, Q-OCI-271): its configuration's digest and media type and whether it is
-- read, and the stored size of the configuration's item under the name (-1 for one the repository does not hold); for a Helm chart
-- (R-OCI-042, Q-OCI-348) the same of its content layer, and for a manifest that waits for a build cache's config (Q-OCI-5740) that
-- config's digest and stored size; and whether the manifest waits for its layers (signatures.md R-SIG-063).
SELECT m.config_digest, (m.config_facts IS NULL)::boolean AS facts_unread,
       COALESCE(m.blobs -> 'config' ->> 'mediaType', '')::text AS config_media_type,
       COALESCE((SELECT i.size FROM items i
                  WHERE i.repo_id = m.repo_id AND i.path = m.name || '/_blobs/sha256:' || encode(m.config_digest, 'hex')
                    AND i.kind = 'file' AND i.trashed_at IS NULL), -1)::bigint AS config_size,
       m.chart_layer, (m.chart_files IS NULL)::boolean AS chart_unread,
       COALESCE((SELECT i.size FROM items i
                  WHERE m.chart_layer IS NOT NULL
                    AND i.repo_id = m.repo_id AND i.path = m.name || '/_blobs/sha256:' || encode(m.chart_layer, 'hex')
                    AND i.kind = 'file' AND i.trashed_at IS NULL), -1)::bigint AS chart_size,
       m.cache_config_unread,
       COALESCE((SELECT i.size FROM items i
                  WHERE m.cache_config_unread IS NOT NULL
                    AND i.repo_id = m.repo_id AND i.path = m.name || '/_blobs/sha256:' || encode(m.cache_config_unread, 'hex')
                    AND i.kind = 'file' AND i.trashed_at IS NULL), -1)::bigint AS cache_config_size,
       m.layers_unread
  FROM oci_manifests m
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)::bytea;

-- name: OCIUndescribedManifests :many
-- The manifests after the cursor (by the id of the manifest's item) that the job oci-describe has to describe, at most row_limit of them
-- (the task describe, R-OCI-040, Q-OCI-271), in local and remote repositories alike: a manifest whose configuration is stored and not
-- read, a Helm chart whose content layer is stored and whose README and values are not read (Q-OCI-349), or a manifest that waits for a
-- build cache's config that is stored (Q-OCI-5740) or for its layers, which are all stored (signatures.md R-SIG-063), answered from the partial indexes of such manifests; a blob the repository does not hold is no candidate, since nothing could read it without a request to an
-- upstream.
SELECT i.id, m.repo_id, m.name::text AS name, m.digest
  FROM oci_manifests m
  JOIN items i ON i.repo_id = m.repo_id AND i.path = m.name || '/_manifests/sha256:' || encode(m.digest, 'hex')
              AND i.kind = 'file' AND i.trashed_at IS NULL
 WHERE i.id > sqlc.arg(after)::bigint
   AND ((m.config_digest IS NOT NULL AND m.config_facts IS NULL
         AND EXISTS (SELECT 1 FROM items c
                      WHERE c.repo_id = m.repo_id AND c.path = m.name || '/_blobs/sha256:' || encode(m.config_digest, 'hex')
                        AND c.kind = 'file' AND c.trashed_at IS NULL))
     OR (m.chart_layer IS NOT NULL AND m.chart_files IS NULL
         AND EXISTS (SELECT 1 FROM items c
                      WHERE c.repo_id = m.repo_id AND c.path = m.name || '/_blobs/sha256:' || encode(m.chart_layer, 'hex')
                        AND c.kind = 'file' AND c.trashed_at IS NULL))
     OR (m.cache_config_unread IS NOT NULL
         AND EXISTS (SELECT 1 FROM items c
                      WHERE c.repo_id = m.repo_id AND c.path = m.name || '/_blobs/sha256:' || encode(m.cache_config_unread, 'hex')
                        AND c.kind = 'file' AND c.trashed_at IS NULL))
     OR (m.layers_unread
         AND NOT EXISTS (SELECT 1 FROM jsonb_array_elements(m.blobs -> 'layers') AS l(layer)
                          WHERE NOT EXISTS (SELECT 1 FROM items c
                                             WHERE c.repo_id = m.repo_id AND c.path = m.name || '/_blobs/' || (l.layer ->> 'digest')
                                               AND c.kind = 'file' AND c.trashed_at IS NULL))))
 ORDER BY i.id
 LIMIT sqlc.arg(row_limit)::int;

-- name: OCIPutConfigFacts :execrows
-- Records what the reader read of a configuration in every manifest of the name that names it and has none yet (R-OCI-040).
UPDATE oci_manifests
   SET config_facts = sqlc.arg(config_facts)::jsonb
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND config_digest = sqlc.arg(config_digest)::bytea
   AND config_facts IS NULL;

-- name: OCIVersionsToDepend :many
-- The versions of an image name whose dependencies a write settles (api-and-ui.md R-API-086, R-OCI-042), in id order, which is the order
-- their marks are taken in: the live tags whose item holds the manifest manifest_digest, tag alone when it is not empty; with
-- config_digest instead, those whose manifest names that configuration. A remote's tags are no versions of the table.
SELECT pv.id
  FROM packages p
  JOIN package_versions pv ON pv.package_id = p.id AND pv.trashed_at IS NULL
  JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
 WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text
   AND (sqlc.arg(tag)::text = '' OR pv.version = sqlc.arg(tag)::text)
   AND (i.blob_sha256 = sqlc.narg(manifest_digest)::bytea
     OR EXISTS (SELECT 1 FROM oci_manifests m
                 WHERE m.repo_id = p.repo_id AND m.name = p.name AND m.digest = i.blob_sha256
                   AND m.config_digest = sqlc.narg(config_digest)::bytea))
 ORDER BY pv.id;

-- name: OCIChartDependencies :many
-- The dependencies the Chart.yaml of the charts the given versions point at names, as the configuration's reader kept them (R-OCI-042);
-- a version that is no chart, or whose configuration is not read, has no row.
SELECT pv.id AS version_id, (m.config_facts->'chart'->'dependencies')::jsonb AS dependencies
  FROM package_versions pv
  JOIN packages p ON p.id = pv.package_id
  JOIN items i ON i.id = pv.lead_item_id AND i.trashed_at IS NULL
  JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = i.blob_sha256
 WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) AND pv.trashed_at IS NULL
   AND m.config_facts->'chart'->'dependencies' IS NOT NULL
 ORDER BY pv.id;

-- name: OCIPutCacheConfigRead :execrows
-- Records that a build cache's config was read, in every manifest of the name that waits for it (Q-OCI-5740): one that is a cache's makes
-- them no image to scan, any other leaves them images.
UPDATE oci_manifests
   SET image = NOT sqlc.arg(is_cache)::boolean, cache_config_unread = NULL
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND cache_config_unread = sqlc.arg(cache_config)::bytea;

-- name: OCIPutChartFiles :execrows
-- Records what the reader read of a Helm chart's content layer in every chart of the name that names it and has none yet (R-OCI-042,
-- Q-OCI-348).
UPDATE oci_manifests
   SET chart_files = sqlc.arg(chart_files)::jsonb
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND chart_layer = sqlc.arg(chart_layer)::bytea
   AND chart_files IS NULL;

-- name: OCIGateFacts :many
-- What the signature gate asks of manifests of image names of a repository (signatures.md R-SIG-063): whether each is an attachment the
-- format recognised or waits for its layers to say so, and the indexes of the name that list it. The rows of every asked name and every asked digest come
-- back, and the caller keeps the pairs it asked for; a manifest that is not recorded has no row.
SELECT m.name::text AS name, m.digest, m.attachment, m.layers_unread,
       COALESCE((SELECT array_agg(r.manifest ORDER BY r.manifest)
                   FROM oci_references r
                  WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.target = m.digest AND r.kind = 'manifest'), '{}')::bytea[] AS indexes
  FROM oci_manifests m
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.digest = ANY(sqlc.arg(digests)::bytea[]) AND m.name = ANY(sqlc.arg(names)::text[]);

-- name: OCISetIndexContentSize :exec
-- Sets the content size of an index to its own (own_size: the blob entries it names, R-OCI-053) and the sum of its children's,
-- saturated at the largest bigint (R-OCI-031, Q-OCI-130); a repeated call writes the same value. Every child is required and stored before the index (the commit transaction holds it against a
-- removal; an entry of a manifest type is never foreign, R-OCI-056) and a listed child cannot be removed while the index exists, so the
-- sum is final and, for a child that is an index itself, correct at any depth.
UPDATE oci_manifests m
   SET content_size = LEAST(sqlc.arg(own_size)::bigint::numeric + COALESCE((
         SELECT sum(c.content_size)
           FROM oci_references r
           JOIN oci_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
          WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'manifest'), 0),
         9223372036854775807)::bigint
 WHERE m.repo_id = sqlc.arg(repo_id)::bigint AND m.name = sqlc.arg(name)::text AND m.digest = sqlc.arg(digest)::bytea;

-- name: OCITagSizes :many
-- A remote's tag is read by its cache entry's id, the negated version id the listing gave (R-OCI-036): the listing decided that it is
-- listed, so the entry and its package are read by the primary key alone, which the view, read from the manifest's side, would not
-- (Q-OCI-267). The same in OCITagViews and OCIChildPlatforms.
-- What the size of the image each of the tags with the given version ids points at is made of (R-OCI-031, Q-OCI-221): the content
-- size of its manifest (the config and the layers an image manifest names) and, for an index, how many children it names, how many of
-- them this repository holds and their summed content size, counted once over every child and once over the children that are images
-- of a platform (an attestation manifest is named with the platform unknown/unknown). A remote repository holds a child once a client
-- fetched it, so the sum is read here and not from the index's own row, which was written before. One statement for any number of
-- packages.
WITH tags AS (
  SELECT pv.id, pv.package_id, i.blob_sha256 AS manifest_sha256
    FROM package_versions pv JOIN items i ON i.id = pv.lead_item_id
   WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
  UNION ALL
  SELECT -e.id, p.id, e.blob_sha256
    FROM remote_cache_entries e
    JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
   WHERE e.id = ANY(SELECT -x FROM unnest(sqlc.arg(version_ids)::bigint[]) AS x)
)
SELECT t.id AS version_id, m.content_size,
       count(r.target)::bigint AS children,
       count(c.digest)::bigint AS children_stored,
       LEAST(COALESCE(sum(c.content_size), 0), 9223372036854775807)::bigint AS children_size,
       (count(r.target) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'))::bigint AS platforms,
       (count(c.digest) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'))::bigint AS platforms_stored,
       LEAST(COALESCE(sum(c.content_size) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'), 0), 9223372036854775807)::bigint AS platforms_size
FROM tags t
JOIN packages p ON p.id = t.package_id
JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = t.manifest_sha256
LEFT JOIN oci_references r ON r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'manifest'
LEFT JOIN oci_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
GROUP BY t.id, m.content_size
ORDER BY t.id;

-- name: OCIPutReferences :exec
-- The edges of a manifest, one per target; an edge that is recorded already changes nothing. They travel as one JSON array of
-- {"target": "<hex>", "kind": "...", "platform": "..."} (sqlc has no multi-array unnest); an empty platform is none.
INSERT INTO oci_references (repo_id, name, manifest, target, kind, platform)
SELECT sqlc.arg(repo_id)::bigint, sqlc.arg(name)::text, sqlc.arg(manifest)::bytea, decode(e ->> 'target', 'hex'), e ->> 'kind',
       NULLIF(e ->> 'platform', '')
FROM jsonb_array_elements(sqlc.arg(refs)::jsonb) AS e
ON CONFLICT (repo_id, name, manifest, target) DO NOTHING;

-- name: OCIExistingItems :many
-- The live files among the paths and their sizes (R-OCI-013 step 4: what a manifest names must be stored under the name, at the size
-- its descriptor declares).
SELECT path::text AS path, size
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'file' AND trashed_at IS NULL;

-- name: OCILockExistingItems :many
-- The same inside the commit transaction, with the rows held against a concurrent removal until the manifest's rows are written.
SELECT path::text AS path, size
FROM items
WHERE repo_id = sqlc.arg(repo_id)::bigint AND path = ANY(sqlc.arg(paths)::text[]) AND kind = 'file' AND trashed_at IS NULL
ORDER BY path
FOR SHARE;

-- name: OCITagViews :many
-- The tags with the given version ids and the rows of the manifests they point at, for the package view (R-OCI-031): the lead item
-- of the version is the tag item, whose blob is the manifest's; the tag of a remote repository (a negative id, R-OCI-036) is its cache
-- entry, whose document is the manifest. An index's children are counted and summed over all of them, as OCITagSizes does, whatever
-- number OCIChildPlatforms lists. Any number of packages in one statement.
WITH tags AS (
  SELECT pv.id, pv.package_id, pv.version, i.blob_sha256 AS manifest_sha256
    FROM package_versions pv JOIN items i ON i.id = pv.lead_item_id
   WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
  UNION ALL
  SELECT -e.id, p.id, e.tag, e.blob_sha256
    FROM remote_cache_entries e
    JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
   WHERE e.id = ANY(SELECT -x FROM unnest(sqlc.arg(version_ids)::bigint[]) AS x)
)
SELECT t.id AS version_id, t.version::text AS tag, m.digest, m.media_type, COALESCE(m.artifact_type, '')::text AS artifact_type,
       COALESCE(m.blobs->'config'->>'mediaType', '')::text AS config_media_type, m.image, m.size, m.content_size,
       k.children, k.children_stored, k.children_size, k.platforms, k.platforms_stored, k.platforms_size
FROM tags t
JOIN packages p ON p.id = t.package_id
JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = t.manifest_sha256
CROSS JOIN LATERAL (
  SELECT count(r.target)::bigint AS children,
         count(c.digest)::bigint AS children_stored,
         LEAST(COALESCE(sum(c.content_size), 0), 9223372036854775807)::bigint AS children_size,
         (count(r.target) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'))::bigint AS platforms,
         (count(c.digest) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'))::bigint AS platforms_stored,
         LEAST(COALESCE(sum(c.content_size) FILTER (WHERE r.platform IS DISTINCT FROM 'unknown/unknown'), 0), 9223372036854775807)::bigint
           AS platforms_size
    FROM oci_references r
    LEFT JOIN oci_manifests c ON c.repo_id = r.repo_id AND c.name = r.name AND c.digest = r.target
   WHERE r.repo_id = m.repo_id AND r.name = m.name AND r.manifest = m.digest AND r.kind = 'manifest'
) k
ORDER BY t.id;

-- name: OCINamedLatest :many
-- The tags named an image's latest in place of the one the order chose (formats/oci.md R-OCI-053, Q-OCI-311, R-OCI-031, Q-OCI-357): for
-- each of the given versions whose manifest is BuildKit's cache (the row's artifact type, both forms) or whose tag is a commit tag
-- (wholly 7 to 64 lowercase hex digits with a digit and a letter, or sha- and 7 to 64 such digits, commitTag of
-- internal/formats/oci/commit_tag.go), the versions of its package row that are neither, in the order the core picks a latest (R-API-029,
-- Q-API-431): releases highest first, then pre-releases highest first, then the tags no order ranks newest first; a cache's commit tags
-- after them, newest first, since a commit tag is still an image. At most per_package each. A version of a local repository is its row, a
-- remote's tag its cache entry (package_version_listing); the version's document is its manifest. The core reads the named rows again
-- with the caller's visibility.
WITH picked AS (
  SELECT l.id, l.package_id, m.artifact_type IS NOT DISTINCT FROM sqlc.arg(cache_type)::text AS cache
    FROM package_version_listing l
    JOIN packages p ON p.id = l.package_id
    JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = l.document_sha256
   WHERE l.id = ANY(sqlc.arg(version_ids)::bigint[])
     AND (m.artifact_type = sqlc.arg(cache_type)::text
          OR l.version ~ '^sha-[0-9a-f]{7,64}$'
          OR (l.version ~ '^[0-9a-f]{7,64}$' AND l.version ~ '[0-9]' AND l.version ~ '[a-f]'))
)
SELECT k.id AS version_id, o.version
  FROM picked k
  CROSS JOIN LATERAL (
    SELECT c.version,
           row_number() OVER (
             ORDER BY CASE WHEN c.commit THEN 0 WHEN c.sort_key < '\x01'::bytea THEN 1 WHEN c.prerelease THEN 2 ELSE 3 END DESC,
                      CASE WHEN c.sort_key >= '\x01'::bytea THEN c.sort_key END DESC NULLS LAST,
                      c.created_at DESC, c.version DESC) AS n
      FROM (SELECT l.version::text AS version, l.sort_key, l.prerelease, l.created_at,
                   (l.version ~ '^sha-[0-9a-f]{7,64}$'
                    OR (l.version ~ '^[0-9a-f]{7,64}$' AND l.version ~ '[0-9]' AND l.version ~ '[a-f]')) AS commit
              FROM package_version_listing l
              JOIN packages p ON p.id = l.package_id
              JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = l.document_sha256
             WHERE l.package_id = k.package_id AND l.trashed_at IS NULL AND m.artifact_type IS DISTINCT FROM sqlc.arg(cache_type)::text) c
     WHERE k.cache OR NOT c.commit
     ORDER BY n
     LIMIT sqlc.arg(per_package)::int
  ) o
 ORDER BY k.id, o.n;

-- name: OCIChildPlatforms :many
-- The children the indexes of the given versions name, with the platform of the edge and, when this repository holds the child's
-- manifest, its own facts (R-OCI-031): a remote repository holds a platform once a client fetched it, and the page lists the others as
-- not fetched (Q-OCI-221). At most max_children of each tag, in platform order, one without a platform after the others and the
-- attestation entries last (Q-OCI-86080).
WITH tags AS (
  SELECT pv.id, pv.package_id, i.blob_sha256 AS manifest_sha256
    FROM package_versions pv JOIN items i ON i.id = pv.lead_item_id
   WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
  UNION ALL
  SELECT -e.id, p.id, e.blob_sha256
    FROM remote_cache_entries e
    JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
   WHERE e.id = ANY(SELECT -x FROM unnest(sqlc.arg(version_ids)::bigint[]) AS x)
)
SELECT t.id AS version_id, COALESCE(r.platform, '')::text AS platform, r.target AS digest, (c.digest IS NOT NULL)::boolean AS stored,
       COALESCE(c.media_type, '')::text AS media_type, COALESCE(c.size, 0)::bigint AS size,
       COALESCE(c.content_size, 0)::bigint AS content_size
FROM tags t
JOIN packages p ON p.id = t.package_id
CROSS JOIN LATERAL (
  SELECT e.platform, e.target
    FROM oci_references e
   WHERE e.repo_id = p.repo_id AND e.name = p.name AND e.manifest = t.manifest_sha256 AND e.kind = 'manifest'
   ORDER BY e.platform IS NOT DISTINCT FROM 'unknown/unknown', e.platform NULLS LAST, e.target
   LIMIT sqlc.arg(max_children)::int
) r
LEFT JOIN oci_manifests c ON c.repo_id = p.repo_id AND c.name = p.name AND c.digest = r.target
ORDER BY t.id, r.platform IS NOT DISTINCT FROM 'unknown/unknown', r.platform NULLS LAST, r.target;

-- name: OCIStoredTags :many
-- The tags a local repository serves of a name, newest push first: its live versions.
SELECT pv.version::text AS tag
FROM package_versions pv
JOIN packages p ON p.id = pv.package_id
JOIN items i ON i.id = pv.lead_item_id
WHERE p.repo_id = sqlc.arg(repo_id)::bigint AND p.name = sqlc.arg(name)::text AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
ORDER BY pv.id DESC
LIMIT sqlc.arg(max_rows)::int;

-- name: OCITagFacts :many
-- The facts of the manifests the tags with the given version ids point at, for the package screens (R-OCI-039, R-OCI-040): the tag's own
-- manifest (child false) and, for an index, children the repository holds, in the order of OCIChildPlatforms: without with_facts the
-- first that is no attestation, whose facts stand for the image, with it those among the first max_children, which are the ones
-- OCIChildPlatforms lists (Q-OCI-86080). The media types (the config's among them, which names a model, R-OCI-047, unless the row says it
-- is an image) and the description are read always (the kind and the description of a package list, R-OCI-041), and the flag `deprecated`
-- of a Helm chart's Chart.yaml, one bit of the configuration that marks the version in every list (R-API-085). Without with_facts the
-- description is its first 4,096 characters and the one annotation of the answer; the other annotations, the blobs and the configuration
-- are read with with_facts, which the version page asks for: a configuration can hold what only a caller who may read its blob may see.
WITH tags AS (
  SELECT pv.id, pv.package_id, i.blob_sha256 AS manifest_sha256
    FROM package_versions pv JOIN items i ON i.id = pv.lead_item_id
   WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
  UNION ALL
  SELECT -e.id, p.id, e.blob_sha256
    FROM remote_cache_entries e
    JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
   WHERE e.id = ANY(SELECT -x FROM unnest(sqlc.arg(version_ids)::bigint[]) AS x)
), facts AS (
  SELECT t.id AS version_id, p.repo_id, false AS child, ''::text AS platform, m.digest, m.media_type, COALESCE(m.artifact_type, '') AS artifact_type,
         COALESCE(m.blobs->'config'->>'mediaType', '') AS config_media_type, m.image,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN m.annotations
              ELSE jsonb_strip_nulls(jsonb_build_object('org.opencontainers.image.description',
                     left(btrim(m.annotations->>'org.opencontainers.image.description', E' \t\r\n'), 4096))) END AS annotations,
         m.config_digest,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN m.blobs END AS blobs,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN m.config_facts END AS config_facts,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN m.chart_files END AS chart_files,
         COALESCE(m.config_facts->'chart'->>'deprecated' = 'true', false) AS chart_deprecated,
         (sqlc.arg(with_facts)::boolean AND m.config_facts IS NULL AND m.config_digest IS NOT NULL
          AND EXISTS (SELECT 1 FROM items ci
                       WHERE ci.repo_id = m.repo_id AND ci.path = m.name || '/_blobs/sha256:' || encode(m.config_digest, 'hex')
                         AND ci.kind = 'file' AND ci.trashed_at IS NULL)) AS config_stored
    FROM tags t
    JOIN packages p ON p.id = t.package_id
    JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = t.manifest_sha256
  UNION ALL
  SELECT t.id, p.repo_id, true, COALESCE(r.platform, ''), c.digest, c.media_type, COALESCE(c.artifact_type, ''),
         COALESCE(c.blobs->'config'->>'mediaType', ''), c.image,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN c.annotations
              ELSE jsonb_strip_nulls(jsonb_build_object('org.opencontainers.image.description',
                     left(btrim(c.annotations->>'org.opencontainers.image.description', E' \t\r\n'), 4096))) END,
         c.config_digest,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN c.blobs END,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN c.config_facts END,
         CASE WHEN sqlc.arg(with_facts)::boolean THEN c.chart_files END,
         false,
         (sqlc.arg(with_facts)::boolean AND c.config_facts IS NULL AND c.config_digest IS NOT NULL
          AND EXISTS (SELECT 1 FROM items ci
                       WHERE ci.repo_id = c.repo_id AND ci.path = c.name || '/_blobs/sha256:' || encode(c.config_digest, 'hex')
                         AND ci.kind = 'file' AND ci.trashed_at IS NULL))
    FROM tags t
    JOIN packages p ON p.id = t.package_id
    CROSS JOIN LATERAL (
      SELECT e.platform, e.target
        FROM (SELECT n.platform, n.target
                FROM oci_references n
               WHERE n.repo_id = p.repo_id AND n.name = p.name AND n.manifest = t.manifest_sha256 AND n.kind = 'manifest'
                 AND (sqlc.arg(with_facts)::boolean OR n.platform IS DISTINCT FROM 'unknown/unknown')
               ORDER BY n.platform IS NOT DISTINCT FROM 'unknown/unknown', n.platform NULLS LAST, n.target
               LIMIT CASE WHEN sqlc.arg(with_facts)::boolean THEN sqlc.arg(max_children)::int END) e
        JOIN oci_manifests h ON h.repo_id = p.repo_id AND h.name = p.name AND h.digest = e.target
       ORDER BY e.platform IS NOT DISTINCT FROM 'unknown/unknown', e.platform NULLS LAST, e.target
       LIMIT CASE WHEN sqlc.arg(with_facts)::boolean THEN sqlc.arg(max_children)::int ELSE 1 END
    ) r
    JOIN oci_manifests c ON c.repo_id = p.repo_id AND c.name = p.name AND c.digest = r.target
)
SELECT version_id::bigint AS version_id, repo_id::bigint AS repo_id, child::boolean AS child, platform::text AS platform, digest,
       media_type::text AS media_type, artifact_type::text AS artifact_type, config_media_type::text AS config_media_type, image, annotations::jsonb AS annotations,
       config_digest, blobs::jsonb AS blobs,
       config_facts::jsonb AS config_facts, chart_files::jsonb AS chart_files, config_stored::boolean AS config_stored,
       chart_deprecated::boolean AS chart_deprecated
FROM facts
ORDER BY version_id, child, platform = 'unknown/unknown', platform = '', platform, digest;

-- name: OCITagFactsBytes :one
-- The bytes of the JSON values OCITagFacts reads with_facts for the same versions and max_children: asked before them, so that the
-- request's memory is charged first.
WITH tags AS (
  SELECT pv.id, pv.package_id, i.blob_sha256 AS manifest_sha256
    FROM package_versions pv JOIN items i ON i.id = pv.lead_item_id
   WHERE pv.id = ANY(sqlc.arg(version_ids)::bigint[]) AND pv.trashed_at IS NULL AND i.trashed_at IS NULL
  UNION ALL
  SELECT -e.id, p.id, e.blob_sha256
    FROM remote_cache_entries e
    JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
   WHERE e.id = ANY(SELECT -x FROM unnest(sqlc.arg(version_ids)::bigint[]) AS x)
)
SELECT COALESCE(sum(octet_length(concat(m.annotations::text, m.blobs::text, m.config_facts::text, m.chart_files::text)) + k.bytes), 0)::bigint AS bytes
  FROM tags t
  JOIN packages p ON p.id = t.package_id
  JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = t.manifest_sha256
  CROSS JOIN LATERAL (
    SELECT COALESCE(sum(octet_length(concat(c.annotations::text, c.blobs::text, c.config_facts::text, c.chart_files::text))), 0)::bigint AS bytes
      FROM (SELECT e.target
              FROM oci_references e
             WHERE e.repo_id = m.repo_id AND e.name = m.name AND e.manifest = m.digest AND e.kind = 'manifest'
             ORDER BY e.platform IS NOT DISTINCT FROM 'unknown/unknown', e.platform NULLS LAST, e.target
             LIMIT sqlc.arg(max_children)::int) r
      JOIN oci_manifests c ON c.repo_id = m.repo_id AND c.name = m.name AND c.digest = r.target
  ) k;

-- name: OCIViewDeprecated :many
-- The tags of the given repositories (qualified names), stored ones and a remote's, whose manifest is a Helm chart's whose Chart.yaml says
-- `deprecated: true` (R-API-085), at most max_rows; the caller intersects them with what the subject may read.
SELECT t.id::bigint AS version_id
  FROM (SELECT pv.id, pv.package_id, i.blob_sha256 AS manifest_sha256
          FROM package_versions pv JOIN items i ON i.id = pv.lead_item_id
         WHERE pv.trashed_at IS NULL AND i.trashed_at IS NULL
        UNION ALL
        SELECT rt.id, rt.package_id, rt.manifest_sha256 FROM oci_remote_tags rt) t
  JOIN packages p ON p.id = t.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
  JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = t.manifest_sha256
 WHERE (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND m.config_facts->'chart'->>'deprecated' = 'true'
 ORDER BY 1
 LIMIT sqlc.arg(max_rows)::int;

-- name: OCIFindVersions :many
-- The tags of the given repositories (qualified names), stored ones and a remote's, whose image description contains the text, whatever
-- the case (R-OCI-039, the package search; needle is textfold.Pattern of the text, Q-HA-511): the annotation org.opencontainers.image.description of the tag's manifest, or, where that is
-- empty, of an index's first platform child the repository holds (the order of OCITagFacts, an attestation's entry skipped), as the
-- screens read it. A description that only a configuration's label carries is not searched (Q-OCI-273). At most max_rows; the caller
-- intersects them with what the subject may read.
SELECT t.id::bigint AS version_id
  FROM (SELECT pv.id, pv.package_id, i.blob_sha256 AS manifest_sha256
          FROM package_versions pv JOIN items i ON i.id = pv.lead_item_id
         WHERE pv.trashed_at IS NULL AND i.trashed_at IS NULL
        UNION ALL
        SELECT rt.id, rt.package_id, rt.manifest_sha256 FROM oci_remote_tags rt) t
  JOIN packages p ON p.id = t.package_id
  JOIN repositories r ON r.id = p.repo_id
  JOIN project rp ON rp.id = r.project_id
  JOIN oci_manifests m ON m.repo_id = p.repo_id AND m.name = p.name AND m.digest = t.manifest_sha256
 WHERE (rp.key || '/' || r.key) = ANY(sqlc.arg(repos)::text[])
   AND COALESCE(
         NULLIF(btrim(m.annotations->>'org.opencontainers.image.description'), ''),
         (SELECT c.annotations->>'org.opencontainers.image.description'
            FROM oci_references ref
            JOIN oci_manifests c ON c.repo_id = ref.repo_id AND c.name = ref.name AND c.digest = ref.target
           WHERE ref.repo_id = m.repo_id AND ref.name = m.name AND ref.manifest = m.digest AND ref.kind = 'manifest'
             AND COALESCE(ref.platform, '') <> 'unknown/unknown'
           ORDER BY COALESCE(ref.platform, '') = '', COALESCE(ref.platform, ''), c.digest
           LIMIT 1),
         '') ~ sqlc.arg(needle)::text
 ORDER BY 1
 LIMIT sqlc.arg(max_rows)::int;

-- name: OCIDownloadVersions :many
-- The version of a client's download of an image (operations-and-observability.md R-OPS-049 "A client's pull of an image"): for each
-- (repository, name, digest of the download's first file), the tag of the remote whose manifest is that digest, names it or names a
-- manifest that names it (an index, its platform manifest, its config and layers), the most recently validated first; a tag of the
-- referrers tag schema (`sha256-<hex>`) and an attachment tag are none. Without such a tag, the digest of the topmost manifest the file
-- belongs to (a pull by digest); "" when the file belongs to no stored manifest. The queries are a JSON array of {ord, repo_id, name,
-- digest (hex)}; the answer has one row per query, in the order of ord. Both tag spellings of the referrers tag schema and of an
-- attachment (`sha256-<hex>`, `sha256-<hex>.sig`) begin with sha256-.
SELECT t.ord::bigint AS ord,
       COALESCE(
         (SELECT substr(e.path, char_length(t.name) + 8)
            FROM (SELECT decode(t.digest, 'hex') AS m
                  UNION ALL
                  SELECT r1.manifest FROM oci_references r1
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')
                  UNION ALL
                  SELECT r2.manifest FROM oci_references r1
                    JOIN oci_references r2 ON r2.repo_id = r1.repo_id AND r2.name = r1.name AND r2.target = r1.manifest
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')) c
            JOIN remote_cache_entries e ON e.repo_id = t.repo_id AND e.blob_sha256 = c.m
           WHERE e.kind = 'metadata' AND e.variant = ''
             AND left(e.path, char_length(t.name) + 7) = t.name || '/_tags/'
             AND position('/' IN substr(e.path, char_length(t.name) + 8)) = 0
             AND substr(e.path, char_length(t.name) + 8) NOT LIKE 'sha256-%'
           ORDER BY e.validated_at DESC, e.path
           LIMIT 1),
         (SELECT 'sha256:' || encode(c.m, 'hex')
            FROM (SELECT decode(t.digest, 'hex') AS m, 0 AS lvl
                  UNION ALL
                  SELECT r1.manifest, 1 FROM oci_references r1
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')
                  UNION ALL
                  SELECT r2.manifest, 2 FROM oci_references r1
                    JOIN oci_references r2 ON r2.repo_id = r1.repo_id AND r2.name = r1.name AND r2.target = r1.manifest
                   WHERE r1.repo_id = t.repo_id AND r1.name = t.name AND r1.target = decode(t.digest, 'hex')) c
            JOIN oci_manifests om ON om.repo_id = t.repo_id AND om.name = t.name AND om.digest = c.m
           ORDER BY c.lvl DESC, c.m
           LIMIT 1),
         '')::text AS version
  FROM jsonb_to_recordset(sqlc.arg(queries)::text::jsonb) AS t(ord bigint, repo_id bigint, name text, digest text)
 ORDER BY t.ord;

-- name: OCICopyManifests :execrows
-- The rows of the manifests a copy linked into another repository or under another name (formats/oci.md R-OCI-059, Q-OCI-337): each row
-- as the source records it, under the target's repository and name. A row is a function of the manifest's bytes and of the config's and
-- the layers' the source read, which are the target's bytes too; a manifest the target records already keeps its row, and the untagged mark is the
-- target's sweep's to set. A chart's README and values go with its row (Q-OCI-348). The mark of Quader's own attestation (receipt) stays
-- behind: it says that Quader wrote the row in the repository that holds it.
INSERT INTO oci_manifests (repo_id, name, digest, media_type, artifact_type, subject, size, content_size, annotations, annotations_cut,
                           attachment, image, layers_unread, cache_config_unread, config_digest, blobs, config_facts, chart_layer, chart_files)
SELECT sqlc.arg(to_repo_id)::bigint, sqlc.arg(to_name)::text, m.digest, m.media_type, m.artifact_type, m.subject, m.size, m.content_size,
       m.annotations, m.annotations_cut, m.attachment, m.image, m.layers_unread, m.cache_config_unread, m.config_digest, m.blobs, m.config_facts,
       m.chart_layer, m.chart_files
  FROM oci_manifests m
 WHERE m.repo_id = sqlc.arg(from_repo_id)::bigint AND m.name = sqlc.arg(from_name)::text AND m.digest = ANY(sqlc.arg(digests)::bytea[])
ON CONFLICT (repo_id, name, digest) DO NOTHING;

-- name: OCIUnreadAmong :many
-- The manifests among the digests of the name whose configuration, chart's README and values, build cache's config or layers are not read yet:
-- those a copy took over unread, for which it queues oci-describe in the target (Q-OCI-348, Q-OCI-5740).
SELECT digest FROM oci_manifests
 WHERE repo_id = sqlc.arg(repo_id)::bigint AND name = sqlc.arg(name)::text AND digest = ANY(sqlc.arg(digests)::bytea[])
   AND ((config_digest IS NOT NULL AND config_facts IS NULL) OR (chart_layer IS NOT NULL AND chart_files IS NULL)
        OR cache_config_unread IS NOT NULL OR layers_unread)
 ORDER BY digest;

-- name: OCICopyReferences :execrows
-- The references of the manifests OCICopyManifests copied, under the target's repository and name.
INSERT INTO oci_references (repo_id, name, manifest, target, kind, platform)
SELECT sqlc.arg(to_repo_id)::bigint, sqlc.arg(to_name)::text, r.manifest, r.target, r.kind, r.platform
  FROM oci_references r
 WHERE r.repo_id = sqlc.arg(from_repo_id)::bigint AND r.name = sqlc.arg(from_name)::text AND r.manifest = ANY(sqlc.arg(digests)::bytea[])
ON CONFLICT (repo_id, name, manifest, target) DO NOTHING;
