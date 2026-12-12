-- quader:phase expand
--
-- A remote Ollama repository's tags are versions of the package screens (formats/ollama.md R-OLL-018, H-3210): a tag a remote fetched is
-- a metadata cache entry `<name>/_tags/<tag>` whose document is the manifest (R-OLL-012), as an OCI remote's is (Q-OCI-215), and owns no
-- version row. The view ollama_remote_tags lists such an entry as oci_remote_tags (00190) lists an OCI one, by the same rules but two:
-- its manifest has its row in ollama_manifests, and its key is the key of a string the format does not rank (Q-OLL-17: every Ollama tag
-- is one, as internal/formats/ollama View().SortKey writes for a local tag: 0x00, the tag's bytes and 0x00 0x01), not the generated
-- tag_sort_key, which is OCI's order. An Ollama remote is never a mirror and has no attachment tags. A tag is listed once a client
-- downloaded its manifest (the GET of a tag counts on the manifest's item under its digest, recordTagFetch) or a probe's background
-- download stored its content (00083), and stays listed when the upstream deletes it (00190). Its id is the negative of the entry's id.
-- package_version_listing gains it as a third branch; package_view.sql and upstream_catalogue.sql restate its rules per entry.
CREATE VIEW ollama_remote_tags AS
SELECT (-e.id)::bigint                                                     AS id,
       p.id                                                                AS package_id,
       e.repo_id                                                           AS repo_id,
       p.name                                                              AS name,
       e.tag::text                                                         AS version,
       e.fetched_at                                                        AS created_at,
       e.blob_sha256                                                       AS manifest_sha256,
       ('\x00'::bytea || convert_to(e.tag, 'UTF8') || '\x0001'::bytea)::bytea AS sort_key,
       false                                                               AS prerelease
  FROM remote_cache_entries e
  JOIN repositories r ON r.id = e.repo_id AND r.class = 'remote' AND r.format = 'ollama'
  JOIN packages p ON p.repo_id = e.repo_id AND p.name = e.tag_name
  JOIN ollama_manifests om ON om.repo_id = e.repo_id AND om.name = e.tag_name AND om.digest = e.blob_sha256
 WHERE e.kind = 'metadata'
   AND e.variant = ''
   AND e.tag_name IS NOT NULL
   AND (e.background_sha256 = e.blob_sha256
        OR EXISTS (SELECT 1
                     FROM items i
                     JOIN item_download_stats s ON s.item_id = i.id
                    WHERE i.repo_id = e.repo_id
                      AND i.path = e.tag_name || '/_manifests/sha256:' || encode(e.blob_sha256, 'hex')
                      AND i.trashed_at IS NULL
                      AND s.downloads > 0));

CREATE OR REPLACE VIEW package_version_listing AS
SELECT pv.id, pv.package_id, pv.version, pv.created_at, pv.lead_item_id, pv.trashed_at, pv.document_sha256,
       pv.sort_key, pv.prerelease
  FROM package_versions pv
UNION ALL
SELECT t.id, t.package_id, t.version, t.created_at, NULL::bigint, NULL::timestamptz, t.manifest_sha256, t.sort_key, t.prerelease
  FROM oci_remote_tags t
UNION ALL
SELECT t.id, t.package_id, t.version, t.created_at, NULL::bigint, NULL::timestamptz, t.manifest_sha256, t.sort_key, t.prerelease
  FROM ollama_remote_tags t;
