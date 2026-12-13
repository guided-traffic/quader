-- quader:phase expand
--
-- What a Go remote knows of its checksum database (formats/go.md R-GO-012, R-GO-014). Neither table carries a blob reference
-- (storage.md R-STOR-003 rule 1).
--
-- gomod_sumdb_records is a row per module version a remote repository stored, written once: verified with the two h1: hashes the
-- database's log proved (of the version's files and of its go.mod) and the name of the database, notInDatabase when the database
-- answered that it does not hold the version, notChecked when no lookup was due (the policy ignore or pass-through, no database, a
-- private path). A version is looked up once; every later fill of it, an evicted zip's refetch among them, is compared with the row.
-- It leaves with the repository and with a purge of the remote caches after a restore, as gomod_versions does.
CREATE TABLE gomod_sumdb_records (
    repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    module      text        COLLATE "C" NOT NULL CHECK (length(module) BETWEEN 1 AND 512),
    version     text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    state       text        NOT NULL CHECK (state IN ('verified', 'notInDatabase', 'notChecked')),
    zip_hash    text        COLLATE "C" NOT NULL DEFAULT '',
    mod_hash    text        COLLATE "C" NOT NULL DEFAULT '',
    database    text        COLLATE "C" NOT NULL DEFAULT '' CHECK (length(database) <= 512),
    recorded_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, module, version),
    CHECK ((state = 'verified') = (zip_hash LIKE 'h1:%' AND mod_hash LIKE 'h1:%')),
    CHECK (state = 'verified' OR (zip_hash = '' AND mod_hash = ''))
);

-- gomod_sumdb_heads is the newest tree head of a checksum database the installation verified (H-3388): one row per verifier key, the
-- signed note as the database served it. A lookup proves every newer head against it before it replaces it, by compare and swap, so a
-- database that forks its log is caught by every replica.
CREATE TABLE gomod_sumdb_heads (
    key        text        COLLATE "C" PRIMARY KEY CHECK (length(key) BETWEEN 1 AND 512),
    note       bytea       NOT NULL CHECK (octet_length(note) BETWEEN 1 AND 65536),
    updated_at timestamptz NOT NULL DEFAULT now()
);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the records with the
-- repository's other rows: the function of 00256 with the delete of gomod_sumdb_records.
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
    DELETE FROM helm_remote_entries WHERE repo_id = rid;
    DELETE FROM helm_versions WHERE repo_id = rid;
    DELETE FROM helm_index_revisions WHERE repo_id = rid;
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
END $$;
