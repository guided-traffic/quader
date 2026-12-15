-- quader:phase expand
--
-- How a version came to be in its repository is stored on its row (storage.md Q-STOR-797, R-API-029): upload (a client's push or
-- publish to a local repository), copy (a copy, a promotion or a move into a local repository, Q-STOR-810) or fetch (a remote's fetch
-- from its upstream). The read had derived it from the repository's class and the lead item's upstream address, so a copy between two
-- local repositories read as an upload. InsertPackageVersion writes it on every row; the default is the arrival of a row an insert of
-- SQL alone writes, a fixture's. The rows stored before are filled as the derived read named them: nothing stored tells a copy from a
-- local repository apart from an upload.
ALTER TABLE package_versions ADD COLUMN arrived_by text NOT NULL DEFAULT 'upload'
    CONSTRAINT package_versions_arrived_by_check CHECK (arrived_by IN ('upload', 'copy', 'fetch'));

UPDATE package_versions pv
   SET arrived_by = CASE WHEN r.class = 'remote' THEN 'fetch' ELSE 'copy' END
  FROM packages p
  JOIN repositories r ON r.id = p.repo_id
 WHERE p.id = pv.package_id
   AND (r.class = 'remote' OR EXISTS (SELECT 1 FROM items l WHERE l.id = pv.lead_item_id AND l.upstream_url IS NOT NULL));

-- A remote's tag that owns no version row (oci_remote_tags, ollama_remote_tags) is fetched by definition.
CREATE OR REPLACE VIEW package_version_listing AS
SELECT pv.id, pv.package_id, pv.version, pv.created_at, pv.lead_item_id, pv.trashed_at, pv.document_sha256,
       pv.sort_key, pv.prerelease, pv.arrived_by
  FROM package_versions pv
UNION ALL
SELECT t.id, t.package_id, t.version, t.created_at, NULL::bigint, NULL::timestamptz, t.manifest_sha256, t.sort_key, t.prerelease,
       'fetch'::text
  FROM oci_remote_tags t
UNION ALL
SELECT t.id, t.package_id, t.version, t.created_at, NULL::bigint, NULL::timestamptz, t.manifest_sha256, t.sort_key, t.prerelease,
       'fetch'::text
  FROM ollama_remote_tags t;
