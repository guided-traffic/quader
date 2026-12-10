-- quader:phase expand
--
-- The tables of the Terraform format's local repositories (formats/terraform.md R-TF-003, R-TF-004, R-TF-011): a row per stored
-- version, a row per stored file of a version (a module's one archive), and the tombstones of deleted versions. The rows carry no blob
-- reference (no blob_sha256 column, storage.md R-STOR-003 rule 1), so they never hold a blob against garbage collection; the item of a
-- file does, and the file's row is deleted with it. They are written by the storage hooks in the transaction that writes the item.
--
-- name is the normalized package name, "<ns>/<name>/<system>" of a module in lower case; version is the version as stored (semantic
-- versioning 2.0.0 without build metadata, no leading v). sort_key is the memcmp-ordered precedence of
-- internal/formats/terraform/version, so a version list is one index scan in descending order. A version in the trash keeps its rows,
-- so that a restore brings it back as it was; its tombstone is written when it leaves the repository.
CREATE TABLE tf_versions (
    repo_id      bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name         text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 5 AND 194),
    version      text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 5 AND 128),
    kind         text        NOT NULL CHECK (kind IN ('module', 'provider')),
    sort_key     bytea       NOT NULL,
    published_by text        NOT NULL,
    published_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name, version)
);

-- The version list of a package, newest first.
CREATE INDEX tf_versions_by_precedence ON tf_versions (repo_id, name, sort_key DESC);

-- A stored file of a version: its last path segment, its item, digest and size.
CREATE TABLE tf_files (
    repo_id bigint NOT NULL,
    name    text   COLLATE "C" NOT NULL,
    version text   COLLATE "C" NOT NULL,
    file    text   COLLATE "C" NOT NULL CHECK (length(file) BETWEEN 1 AND 255),
    item_id bigint NOT NULL REFERENCES items (id) ON DELETE CASCADE,
    sha256  bytea  NOT NULL CHECK (length(sha256) = 32),
    size    bigint NOT NULL CHECK (size >= 0),
    PRIMARY KEY (repo_id, name, version, file),
    FOREIGN KEY (repo_id, name, version) REFERENCES tf_versions (repo_id, name, version) ON DELETE CASCADE
);

-- The row of an item, for the reindex.
CREATE UNIQUE INDEX tf_files_by_item ON tf_files (item_id);

-- A deleted version: its number is never accepted again, whatever the bytes (R-TF-003). sha256 is the digest of its lead file.
CREATE TABLE tf_tombstones (
    repo_id    bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name       text        COLLATE "C" NOT NULL,
    version    text        COLLATE "C" NOT NULL,
    kind       text        NOT NULL CHECK (kind IN ('module', 'provider')),
    sha256     bytea       NOT NULL CHECK (length(sha256) = 32),
    deleted_at timestamptz NOT NULL DEFAULT now(),
    deleted_by text        NOT NULL,
    PRIMARY KEY (repo_id, name, version)
);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067, Q-REPO-376) removes the
-- rows of the Terraform tables with the content they describe (tf_files goes with tf_versions). The function below is the one of 00185
-- with the deletes of tf_tombstones and tf_versions.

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
    DELETE FROM oci_manifests WHERE repo_id = rid;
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
