-- quader:phase expand
--
-- The tables of the Maven format (formats/maven.md R-MVN-006, R-MVN-008, R-MVN-012). They carry no blob reference (storage.md
-- R-STOR-003 rule 1); the items do. They are written by the storage hooks in the transaction that writes the items. A version and its
-- POM's facts are the platform's version row and its attributes; these tables hold what Maven has beyond them.
--
-- maven_files is a row per file a local repository took at a path of the Maven 2 layout (R-MVN-003): a release's file, a snapshot
-- build's, a signature beside one. It holds the coordinates of its version folder, the build's stamp (build_number 0 for a release's
-- file), the classifier and the extension (jar.asc for a signature) and the SHA-256 of its bytes. It stays when the file is removed:
-- the row is the tombstone of its bytes, so that the path takes the same bytes again and no others (Q-MVN-6); removed_at marks it.
CREATE TABLE maven_files (
    repo_id      bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    path         text        COLLATE "C" NOT NULL CHECK (length(path) BETWEEN 1 AND 2048),
    group_id     text        COLLATE "C" NOT NULL CHECK (length(group_id) BETWEEN 1 AND 1024),
    artifact_id  text        COLLATE "C" NOT NULL CHECK (length(artifact_id) BETWEEN 1 AND 255),
    version      text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    build_number integer     NOT NULL DEFAULT 0 CHECK (build_number >= 0),
    build_time   timestamptz,
    classifier   text        COLLATE "C" NOT NULL DEFAULT '',
    extension    text        COLLATE "C" NOT NULL CHECK (length(extension) BETWEEN 1 AND 255),
    sha256       bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    stored_at    timestamptz NOT NULL DEFAULT now(),
    removed_at   timestamptz,
    PRIMARY KEY (repo_id, path),
    CHECK ((build_number = 0) = (build_time IS NULL))
);

-- The files of a version: the documents and the view read them by the version folder.
CREATE INDEX maven_files_version ON maven_files (repo_id, group_id, artifact_id, version) WHERE removed_at IS NULL;

-- maven_builds is a row per build of a snapshot version (R-MVN-008): the files that share one stamp, the client's time and number. It
-- is written with the build's first file and names who stored it; the newest build is the one with the highest number, then stamp.
CREATE TABLE maven_builds (
    repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    group_id    text        COLLATE "C" NOT NULL CHECK (length(group_id) BETWEEN 1 AND 1024),
    artifact_id text        COLLATE "C" NOT NULL CHECK (length(artifact_id) BETWEEN 1 AND 255),
    version     text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    number      integer     NOT NULL CHECK (number >= 1),
    built_at    timestamptz NOT NULL,
    stored_at   timestamptz NOT NULL DEFAULT now(),
    uploader    text        NOT NULL DEFAULT '',
    PRIMARY KEY (repo_id, group_id, artifact_id, version, number, built_at)
);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the rows with the
-- repository's other rows: the function of 00255 with the deletes of maven_builds and maven_files.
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
