-- quader:phase expand
--
-- A manifest under BuildKit's cache config is left out of the image scanning by the config's bytes, not by its media type (formats/oci.md
-- R-OCI-053, Q-OCI-5740). A remote stores the manifest before the config: the row is then an image's (oci_manifests.image) and
-- cache_config_unread names the config it waits for, until the job oci-describe read it. NULL for every other manifest. The flag then
-- only ever goes from true to false: the digest names bytes that cannot change.
ALTER TABLE oci_manifests
    ADD COLUMN cache_config_unread bytea CHECK (cache_config_unread IS NULL OR (octet_length(cache_config_unread) = 32 AND image));

-- The manifests that wait: the commit of a blob asks whether one waits for it, and the task describe walks them. Once the config is read,
-- a row leaves the index.
CREATE INDEX oci_manifests_cache_config_unread ON oci_manifests (repo_id, name, cache_config_unread)
    WHERE cache_config_unread IS NOT NULL;
