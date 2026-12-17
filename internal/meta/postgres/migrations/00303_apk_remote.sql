-- quader:phase expand
--
-- The remote class of the apk format (formats/alpine.md R-APK-015, R-APK-016). Pre-alpha, no data path (Q-ARCH-340).
--
-- apk_remote_indexes is a row per upstream index a remote stored (APKINDEX.tar.gz, Packages.adb): its path, its architecture directory,
-- the SHA-256 of the stored bytes and the SHA-256 of the apk.upstreamKeys that verified them (Q-APK-37). A key change is found by the
-- second sum: the stored bytes are verified again with the new keys before they are served (R-APK-016). apk_remote_entries is a row per
-- package the index lists, what the check of a fetched package reads (its identity) and what the mirror plans (R-APK-015, R-APK-017).
-- A fill replaces the rows of its index; the cache cleanup drops them with the index's last stored copy (R-STOR-045).
CREATE TABLE apk_remote_indexes (
    repo_id     bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    path        text   COLLATE "C" NOT NULL CHECK (length(path) BETWEEN 1 AND 1024),
    dir         text   COLLATE "C" NOT NULL CHECK (length(dir) BETWEEN 1 AND 1024),
    doc_sha256  bytea  NOT NULL CHECK (octet_length(doc_sha256) = 32),
    keys_sha256 bytea  NOT NULL CHECK (octet_length(keys_sha256) = 32),
    PRIMARY KEY (repo_id, path)
);

CREATE TABLE apk_remote_entries (
    repo_id      bigint NOT NULL,
    index_path   text   COLLATE "C" NOT NULL,
    dir          text   COLLATE "C" NOT NULL CHECK (length(dir) BETWEEN 1 AND 1024),
    name         text   COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 128),
    version      text   COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    package_arch text   COLLATE "C" NOT NULL CHECK (length(package_arch) BETWEEN 1 AND 64),
    identity     bytea  NOT NULL CHECK (octet_length(identity) IN (20, 32)),
    size         bigint NOT NULL DEFAULT 0 CHECK (size >= 0),
    PRIMARY KEY (repo_id, index_path, name, version),
    FOREIGN KEY (repo_id, index_path) REFERENCES apk_remote_indexes (repo_id, path) ON DELETE CASCADE
);

-- The check of a fetched package: the rows of a directory that name its file (R-APK-015).
CREATE INDEX apk_remote_entries_file ON apk_remote_entries (repo_id, dir, name, version);
-- The mirror's names and plans (R-APK-017).
CREATE INDEX apk_remote_entries_name ON apk_remote_entries (repo_id, name);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the rows with the
-- repository's other rows: the function of 00301 with the delete of apk_remote_indexes, whose entries go with it.
CREATE OR REPLACE FUNCTION upstream_repository_purge(rid bigint) RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM upstream_repository WHERE repository_id = rid AND retired_at IS NOT NULL) THEN
        RAISE EXCEPTION 'repository % is no retired repository of the built-in project upstream', rid USING ERRCODE = 'AI010';
    END IF;
    DELETE FROM usage_limit_event WHERE repository_id = rid;
    DELETE FROM usage_daily_summary WHERE repository_id = rid;
    DELETE FROM usage_bucket WHERE repository_id = rid;
    DELETE FROM repository_usage WHERE repo_id = rid;
    DELETE FROM vuln_finding WHERE repo_id = rid;
    DELETE FROM status_badge WHERE repository_id = rid;
    DELETE FROM file_link WHERE repository_id = rid;
    DELETE FROM signature_attachments WHERE repo_id = rid;
    DELETE FROM signature_fetches WHERE repo_id = rid;
    DELETE FROM signature_refusals WHERE repo_id = rid;
    DELETE FROM remote_download_limits WHERE repo_id = rid;
    DELETE FROM remote_download WHERE repo_id = rid;
    DELETE FROM remote_download_bulks WHERE repo_id = rid;
    DELETE FROM remote_examinations WHERE repo_id = rid;
    DELETE FROM upstream_download_finished WHERE repo_id = rid;
    DELETE FROM remote_cache_invalidations WHERE repo_id = rid;
    DELETE FROM remote_url_map WHERE repo_id = rid;
    DELETE FROM remote_cache_entries WHERE repo_id = rid;
    DELETE FROM remote_upstream_state WHERE repo_id = rid;
    DELETE FROM mirror_pending WHERE repo_id = rid;
    DELETE FROM mirror_state WHERE repo_id = rid;
    DELETE FROM upload_sessions WHERE repo_id = rid OR addressed_repo_id = rid;
    DELETE FROM ansible_collection_deprecations WHERE repo_id = rid;
    DELETE FROM ansible_roles WHERE repo_id = rid;
    DELETE FROM ansible_doc_fetches WHERE repo_id = rid;
    DELETE FROM ansible_version_docs WHERE repo_id = rid;
    DELETE FROM ansible_upstream_versions WHERE repo_id = rid;
    DELETE FROM ansible_import_tasks WHERE repo_id = rid;
    DELETE FROM ansible_tombstones WHERE repo_id = rid;
    DELETE FROM ansible_collection_versions WHERE repo_id = rid;
    DELETE FROM deb_remote_signature_events WHERE repo_id = rid;
    DELETE FROM deb_remote_files WHERE repo_id = rid;
    DELETE FROM deb_remote_indexes WHERE repo_id = rid;
    DELETE FROM deb_remote_releases WHERE repo_id = rid;
    DELETE FROM deb_binaries WHERE repo_id = rid;
    DELETE FROM deb_suites WHERE repo_id = rid;
    DELETE FROM deb_tombstones WHERE repo_id = rid;
    DELETE FROM oci_tombstones WHERE repo_id = rid;
    DELETE FROM ollama_tombstones WHERE repo_id = rid;
    DELETE FROM oci_manifests WHERE repo_id = rid;
    DELETE FROM ollama_manifests WHERE repo_id = rid;
    DELETE FROM pypi_files WHERE repo_id = rid;
    DELETE FROM apk_remote_indexes WHERE repo_id = rid;
    DELETE FROM helm_remote_entries WHERE repo_id = rid;
    DELETE FROM helm_versions WHERE repo_id = rid;
    DELETE FROM helm_index_revisions WHERE repo_id = rid;
    DELETE FROM cargo_versions WHERE repo_id = rid;
    DELETE FROM conda_shards WHERE repo_id = rid;
    DELETE FROM conda_index_revisions WHERE repo_id = rid;
    DELETE FROM gomod_sumdb_records WHERE repo_id = rid;
    DELETE FROM gomod_versions WHERE repo_id = rid;
    DELETE FROM maven_builds WHERE repo_id = rid;
    DELETE FROM maven_files WHERE repo_id = rid;
    DELETE FROM nuget_symbol_file WHERE repository_id = rid;
    DELETE FROM nuget_tombstone WHERE repository_id = rid;
    DELETE FROM nuget_version WHERE repository_id = rid;
    DELETE FROM npm_tombstones WHERE repo_id = rid;
    DELETE FROM npm_remote_packages WHERE repo_id = rid;
    DELETE FROM npm_packages WHERE repo_id = rid;
    DELETE FROM tf_tombstones WHERE repo_id = rid;
    DELETE FROM tf_versions WHERE repo_id = rid;
    DELETE FROM packages WHERE repo_id = rid;
    DELETE FROM items WHERE repo_id = rid;
    DELETE FROM trash_operations WHERE repo_id = rid;
END $$;
