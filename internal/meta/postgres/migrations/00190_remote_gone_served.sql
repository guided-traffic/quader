-- quader:phase expand
--
-- What a remote repository's cache holds stays served and listed when the upstream deletes it (repositories-and-proxy.md R-REPO-029,
-- Q-REPO-494, the owner's decision of 2026-12-02): a document marked upstream_gone_at is served as stored, so a tag whose document the
-- upstream deleted stays one of the image's versions (formats/oci.md R-OCI-036). The view of a remote's tags and the indexes of its tag
-- entries no longer leave such an entry out; every other rule of the view (00126) stays as it was.

-- 1. The indexes of the tag entries (00113, 00116, 00123, 00124, 00126) without the gone predicate.
DROP INDEX remote_cache_entries_tag_time;
CREATE INDEX remote_cache_entries_tag_time ON remote_cache_entries (repo_id, tag_name, fetched_at, tag)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '';
DROP INDEX remote_cache_entries_tag;
CREATE INDEX remote_cache_entries_tag ON remote_cache_entries (repo_id, tag_name, tag)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '';
DROP INDEX remote_cache_entries_tag_key;
CREATE INDEX remote_cache_entries_tag_key ON remote_cache_entries (repo_id, tag_name, tag_sort_key)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '';
DROP INDEX remote_cache_entries_tag_unranked;
CREATE INDEX remote_cache_entries_tag_unranked ON remote_cache_entries (repo_id, tag_name, fetched_at, tag)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '' AND tag_sort_key < '\x01'::bytea;
DROP INDEX remote_cache_entries_tag_digest;
CREATE INDEX remote_cache_entries_tag_digest ON remote_cache_entries (repo_id, tag_name, blob_sha256, tag_sort_key)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '';
DROP INDEX remote_cache_entries_tag_digest_unranked;
CREATE INDEX remote_cache_entries_tag_digest_unranked ON remote_cache_entries (repo_id, tag_name, blob_sha256, fetched_at, tag)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '' AND tag_sort_key < '\x01'::bytea;
DROP INDEX remote_cache_entries_tag_latest_release;
CREATE INDEX remote_cache_entries_tag_latest_release ON remote_cache_entries (repo_id, tag_name, tag_sort_key)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '' AND NOT tag_prerelease;
DROP INDEX remote_cache_entries_tag_latest_prerelease;
CREATE INDEX remote_cache_entries_tag_latest_prerelease ON remote_cache_entries (repo_id, tag_name, tag_sort_key)
    WHERE tag_name IS NOT NULL AND kind = 'metadata' AND variant = '' AND tag_prerelease;

-- 2. The view of 00126 without the gone predicate: the same columns, every other rule unchanged.
CREATE OR REPLACE VIEW oci_remote_tags AS
SELECT (-e.id)::bigint            AS id,
       p.id                     AS package_id,
       e.repo_id                AS repo_id,
       p.name                   AS name,
       e.tag::text              AS version,
       e.fetched_at             AS created_at,
       e.blob_sha256            AS manifest_sha256,
       e.tag_sort_key           AS sort_key,
       e.tag_prerelease         AS prerelease
  FROM remote_cache_entries e
  JOIN repositories r ON r.id = e.repo_id AND r.class = 'remote' AND r.format = 'oci'
  JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
  JOIN oci_manifests om ON om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256
 WHERE e.kind = 'metadata'
   AND e.variant = ''
   AND e.tag_name IS NOT NULL
   AND e.tag !~ '^sha256-[0-9a-f]{64}(\.(sig|att|sbom))?$'
   AND (EXISTS (SELECT 1 FROM mirror_state ms WHERE ms.repo_id = e.repo_id)
        OR e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1
                     FROM items i
                     JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id
                      AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL
                      AND s.downloads > 0));

-- 3. A version the upstream's document no longer lists stays in the document an npm remote serves while the repository holds it
--    (formats/npm.md R-NPM-026): every request for the document reads the unlisted versions of its package (NPMRemoteHeldRemoved).
--    They are few, so the index holds them alone.
CREATE INDEX npm_remote_versions_unlisted ON npm_remote_versions (repo_id, name) WHERE NOT listed;
