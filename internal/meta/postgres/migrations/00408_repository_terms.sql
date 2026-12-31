-- quader:phase expand
--
-- The latest confirmation of the terms a remote's provider attaches to its upstream (repositories-and-proxy.md R-REPO-062, Q-REPO-121420):
-- who confirmed which version of which terms, and when. Written with the repository's own write, replaced by a later confirmation, gone
-- with the repository. It decides nothing: a write asks for the terms by the document alone. confirmed_by has no foreign key, so a
-- deleted account's confirmation keeps its time and version and loses its name; it is NULL for an actor that is no principal.
CREATE TABLE repository_terms (
    repo_id      bigint      PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    preset       text        NOT NULL CHECK (length(preset) BETWEEN 1 AND 128),
    version      text        NOT NULL CHECK (length(version) BETWEEN 1 AND 64),
    url          text        NOT NULL CHECK (length(url) <= 2048),
    confirmed_at timestamptz NOT NULL DEFAULT now(),
    confirmed_by uuid        NULL
);

-- The purge of a retired repository of the built-in project upstream: the function of 00398 with the new table.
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
    DELETE FROM repository_terms WHERE repo_id = rid;
    DELETE FROM mirror_pending WHERE repo_id = rid;
    DELETE FROM mirror_skipped WHERE repo_id = rid;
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
    DELETE FROM deb_remote_floors WHERE repo_id = rid;
    DELETE FROM deb_binaries WHERE repo_id = rid;
    DELETE FROM deb_suites WHERE repo_id = rid;
    DELETE FROM oci_manifests WHERE repo_id = rid;
    DELETE FROM ollama_manifests WHERE repo_id = rid;
    DELETE FROM ollama_listed_tags WHERE repo_id = rid;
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
    DELETE FROM pub_packages WHERE repo_id = rid;
    DELETE FROM conan_revisions WHERE repo_id = rid;
    DELETE FROM vsx_files WHERE repo_id = rid;
    DELETE FROM vsx_extensions WHERE repo_id = rid;
    DELETE FROM hex_releases WHERE repo_id = rid;
    DELETE FROM hex_packages WHERE repo_id = rid;
    DELETE FROM hex_key_lists WHERE repo_id = rid;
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
