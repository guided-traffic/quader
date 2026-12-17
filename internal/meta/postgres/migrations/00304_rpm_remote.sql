-- quader:phase expand
--
-- The remote class of the rpm format (formats/rpm.md R-RPM-015 to R-RPM-017). Pre-alpha, no data path (Q-ARCH-340).
--
-- rpm_remote_roots is a row per root of an upstream tree whose repomd.xml a remote served: the snapshot it serves, repomd.xml and its
-- repomd.xml.asc as the upstream sent them (Q-RPM-55), with the SHA-256 of each, the SHA-256 of the rpm.upstreamKeys that verified the
-- pair and the fingerprint that signed it, the revision and when the pair was fetched. A pair the keys do not verify never replaces the
-- stored one; refused_at and refusal say why the last fetched pair was refused, naming the key its signature names (R-RPM-017).
-- parsed_sha256 is the repomd.xml whose primary the rows of rpm_remote_packages were read from: a root whose repomd_sha256 differs waits
-- for the job rpm-remote-parse (R-RPM-016, Q-RPM-21).
CREATE TABLE rpm_remote_roots (
    repo_id          bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    root             text        COLLATE "C" NOT NULL CHECK (length(root) <= 1024),
    repomd           bytea       NOT NULL CHECK (octet_length(repomd) BETWEEN 1 AND 16777216),
    repomd_sha256    bytea       NOT NULL CHECK (octet_length(repomd_sha256) = 32),
    signature        bytea       CHECK (signature IS NULL OR octet_length(signature) BETWEEN 1 AND 1048576),
    signature_sha256 bytea       CHECK (signature_sha256 IS NULL OR octet_length(signature_sha256) = 32),
    keys_sha256      bytea       NOT NULL CHECK (octet_length(keys_sha256) = 32),
    signed_by        text        NOT NULL DEFAULT '' CHECK (length(signed_by) <= 128),
    revision         text        NOT NULL DEFAULT '' CHECK (length(revision) <= 1024),
    fetched_at       timestamptz NOT NULL,
    parsed_sha256    bytea       CHECK (parsed_sha256 IS NULL OR octet_length(parsed_sha256) = 32),
    packages         integer     NOT NULL DEFAULT 0 CHECK (packages >= 0),
    refused_at       timestamptz,
    refusal          text        NOT NULL DEFAULT '' CHECK (length(refusal) <= 2048),
    PRIMARY KEY (repo_id, root),
    CHECK ((signature IS NULL) = (signature_sha256 IS NULL))
);

-- The roots whose rows wait for their parse (R-RPM-016).
CREATE INDEX rpm_remote_roots_unparsed ON rpm_remote_roots (repo_id) WHERE parsed_sha256 IS DISTINCT FROM repomd_sha256;

-- rpm_remote_packages is a row per package the primary of a root's stored repomd.xml lists (R-RPM-016): its path below the repository
-- (the root and the location href), name, <EVR>, architecture, size and checksum. The rows hold a fetched package to its checksum, list
-- the remote's packages before any is fetched and serve the shadowing lookup (R-RPM-018). A parse replaces the rows of its root; the
-- root's row takes them along.
CREATE TABLE rpm_remote_packages (
    repo_id       bigint NOT NULL,
    root          text   COLLATE "C" NOT NULL,
    path          text   COLLATE "C" NOT NULL CHECK (length(path) BETWEEN 1 AND 1024),
    name          text   COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 255),
    evr           text   COLLATE "C" NOT NULL CHECK (length(evr) BETWEEN 1 AND 1024),
    arch          text   COLLATE "C" NOT NULL CHECK (length(arch) BETWEEN 1 AND 255),
    size          bigint NOT NULL CHECK (size >= 0),
    checksum_type text   NOT NULL CHECK (checksum_type IN ('sha1', 'sha256', 'sha512')),
    checksum      bytea  NOT NULL CHECK (octet_length(checksum) IN (20, 32, 64)),
    PRIMARY KEY (repo_id, root, path),
    FOREIGN KEY (repo_id, root) REFERENCES rpm_remote_roots (repo_id, root) ON DELETE CASCADE
);

-- The checksum of a fetched package (R-RPM-016) and the remote's packages by name: its catalogue and the shadowing lookup (R-RPM-018).
CREATE INDEX rpm_remote_packages_path ON rpm_remote_packages (repo_id, path);
CREATE INDEX rpm_remote_packages_name ON rpm_remote_packages (repo_id, name);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the remote's roots
-- with the repository's other rows, their packages with them: the function of 00303 with the delete of rpm_remote_roots.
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
