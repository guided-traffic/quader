-- quader:phase expand
--
-- The built index of a virtual RubyGems repository and of a remote with delivery rules (formats/rubygems.md R-GEMS-020, Q-GEMS-24).
--
-- rubygems_builds is a row per repository whose index the job rubygems-index built or failed to build: the state it was built from
-- (fingerprint: the members' settings, rules and claims and the members' stored states; config: the settings, rules and claims alone),
-- the members in the resolution order, the versions file's created_at (its month, Q-GEMS-24), the place up to which each remote member's
-- stored versions was read (cursors), and when. A row without built_at is a repository whose first build failed. failed_fingerprint is
-- the state the last failed build was asked for: a request for the same state answers at once instead of waiting for a build that fails
-- again. rubygems_build_files are the files of a build, one blob each: versions, names, the three specs files and the build's own state,
-- the served lines per name the next run appends to. Both tables are transient (R-BAK-004): a restore brings back none and the next
-- request builds again.
CREATE TABLE rubygems_builds (
    repo_id            bigint      PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    fingerprint        text        NOT NULL DEFAULT '',
    config             text        NOT NULL DEFAULT '',
    members            bigint[]    NOT NULL DEFAULT '{}',
    created_at         timestamptz,
    cursors            jsonb       NOT NULL DEFAULT '[]',
    built_at           timestamptz,
    failed_fingerprint text        NOT NULL DEFAULT '',
    failure            text        NOT NULL DEFAULT '' CHECK (length(failure) <= 1024),
    CHECK ((created_at IS NULL) = (built_at IS NULL))
);

CREATE TABLE rubygems_build_files (
    -- id is the row's identity, which blob_ref_release_update joins the old and the new rows by.
    id          bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    repo_id     bigint NOT NULL REFERENCES rubygems_builds (repo_id) ON DELETE CASCADE,
    file        text   COLLATE "C" NOT NULL CHECK (file IN ('versions', 'names', 'specs.4.8.gz', 'latest_specs.4.8.gz',
                                                           'prerelease_specs.4.8.gz', 'state')),
    blob_sha256 bytea  NOT NULL REFERENCES blobs (sha256),
    size        bigint NOT NULL CHECK (size >= 0),
    PRIMARY KEY (repo_id, file)
);
CREATE INDEX rubygems_build_files_blob ON rubygems_build_files (blob_sha256);

CREATE TRIGGER rubygems_build_files_blob_guard BEFORE INSERT OR UPDATE OF blob_sha256 ON rubygems_build_files
    FOR EACH ROW EXECUTE FUNCTION blob_ref_guard();
CREATE TRIGGER rubygems_build_files_blob_release_del AFTER DELETE ON rubygems_build_files
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION blob_ref_release();
CREATE TRIGGER rubygems_build_files_blob_release_upd AFTER UPDATE ON rubygems_build_files
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION blob_ref_release_update();

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the build of a remote
-- with rules with the repository's other rows, its files with it: the function of 00316 with the delete of rubygems_builds.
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
    DELETE FROM rpm_remote_roots WHERE repo_id = rid;
    DELETE FROM rpm_remote_absent_roots WHERE repo_id = rid;
    DELETE FROM helm_remote_entries WHERE repo_id = rid;
    DELETE FROM helm_versions WHERE repo_id = rid;
    DELETE FROM helm_index_revisions WHERE repo_id = rid;
    DELETE FROM cargo_versions WHERE repo_id = rid;
    DELETE FROM composer_abandoned WHERE repo_id = rid;
    DELETE FROM composer_versions WHERE repo_id = rid;
    DELETE FROM rubygems_gems WHERE repo_id = rid;
    DELETE FROM rubygems_builds WHERE repo_id = rid;
    DELETE FROM conda_shards WHERE repo_id = rid;
    DELETE FROM conda_index_revisions WHERE repo_id = rid;
    DELETE FROM conda_builds WHERE repo_id = rid;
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
