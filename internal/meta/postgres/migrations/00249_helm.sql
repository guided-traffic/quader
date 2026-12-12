-- quader:phase expand
--
-- The tables of the Helm format (formats/helm.md R-HELM-005, R-HELM-006, R-HELM-010). They carry no blob reference (storage.md R-STOR-003
-- rule 1); the items do. They are written by the storage hooks in the transaction that writes or removes the items.
--
-- helm_versions is a row per chart version a local repository took, keyed by the chart's name as written (R-HELM-003) and the version's
-- canonical form (R-HELM-004). It holds what an index entry says of a version besides its item: the version as its Chart.yaml writes it,
-- the archive's digest and size, the time of the upload and the facts of Chart.yaml the index writes (chart, the JSON of Helm's field
-- names, the same the version's attributes hold for the screens), so that an index is rendered from this table alone. It stays when the
-- archive is deleted: a deleted row is the version's tombstone, which keeps the archive's digest, so that only the same bytes take the
-- version again (R-HELM-010). name_folded is the name folded by the format (names.Fold), the key a name that differs only by case is
-- looked up by (Q-HELM-3); state is live, trashed (the archive is in the trash) or deleted (the tombstone).
CREATE TABLE helm_versions (
    repo_id         bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name            text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 250),
    name_folded     text        COLLATE "C" NOT NULL CHECK (length(name_folded) BETWEEN 1 AND 250),
    version         text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 255),
    display_version text        COLLATE "C" NOT NULL CHECK (length(display_version) BETWEEN 1 AND 128),
    sha256          bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    size            bigint      NOT NULL CHECK (size >= 0),
    chart           jsonb       NOT NULL,
    uploaded_at     timestamptz NOT NULL DEFAULT now(),
    state           text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed', 'deleted')),
    removed_at      timestamptz,
    PRIMARY KEY (repo_id, name, version),
    CHECK ((state = 'live') = (removed_at IS NULL))
);

-- The live versions of a repository by chart: the index's rows (R-HELM-006) and a chart's stored versions.
CREATE INDEX helm_versions_live ON helm_versions (repo_id, name, uploaded_at) WHERE state = 'live';

-- A live chart whose name differs from an upload's only by case (Q-HELM-3).
CREATE INDEX helm_versions_folded ON helm_versions (repo_id, name_folded) WHERE state = 'live';

-- helm_index_revisions is the index revision of a repository (R-HELM-006, Q-HELM-5): raised in the transaction of every commit, removal
-- and restore that changes the repository's versions, so that a rendering of the index is keyed by it and no replica serves an index
-- older than the last commit. A restore of a backup raises it as every revision column. changed_at is the time of the revision, the
-- index's `generated`. Commits to one repository wait on its row in turn (H-3307).
CREATE TABLE helm_index_revisions (
    repo_id    bigint      PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    revision   bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    changed_at timestamptz NOT NULL DEFAULT now()
);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the rows with the
-- repository's other rows: the function of 00246 with the deletes of helm_versions and helm_index_revisions.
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
    DELETE FROM helm_versions WHERE repo_id = rid;
    DELETE FROM helm_index_revisions WHERE repo_id = rid;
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
