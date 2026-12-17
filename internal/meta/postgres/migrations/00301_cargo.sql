-- quader:phase expand
--
-- The table of the Cargo format (formats/cargo.md R-CARGO-004, R-CARGO-006, R-CARGO-010 to R-CARGO-012). It carries no blob reference
-- (storage.md R-STOR-003 rule 1); the items do. It is written by the storage hooks in the transaction that writes or removes the .crate,
-- and by a yank in a transaction of its own.
--
-- cargo_versions is a row per crate version a local repository took, keyed by the crate's canonical name (R-CARGO-004) and the version
-- without its build metadata (R-CARGO-005), so that a second spelling and a second build of one version meet the row they collide with.
-- It holds the spelling and the version as published, the .crate's SHA-256 (cksum, which every Cargo.lock pins), the version's line of
-- the index file as served (rewritten only for its yanked), the yank's reason for the screens, the facts and the README the publish sent
-- for the screens (R-CARGO-007), and seq, the order of the publishes, in which an index file lists its lines. It stays when the version is
-- deleted: a deleted row is the version's tombstone, which keeps the checksum and the spelling, so that only the same .crate takes the
-- version again (R-CARGO-011). state is live, trashed (the .crate is in the trash) or deleted (the tombstone).
CREATE TABLE cargo_versions (
    repo_id       bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name_canon    text        COLLATE "C" NOT NULL CHECK (length(name_canon) BETWEEN 1 AND 64),
    name          text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    version_canon text        COLLATE "C" NOT NULL CHECK (length(version_canon) BETWEEN 1 AND 128),
    version       text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    seq           bigint      GENERATED ALWAYS AS IDENTITY,
    cksum         bytea       NOT NULL CHECK (octet_length(cksum) = 32),
    line          bytea       NOT NULL CHECK (octet_length(line) BETWEEN 2 AND 2097152),
    yanked        boolean     NOT NULL DEFAULT false,
    yank_reason   text        NOT NULL DEFAULT '' CHECK (length(yank_reason) <= 512 AND (yanked OR yank_reason = '')),
    facts         jsonb       NOT NULL,
    readme        bytea       NOT NULL DEFAULT ''::bytea CHECK (octet_length(readme) <= 65536),
    readme_cut    boolean     NOT NULL DEFAULT false,
    published_at  timestamptz NOT NULL DEFAULT now(),
    changed_at    timestamptz NOT NULL DEFAULT now(),
    state         text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed', 'deleted')),
    removed_at    timestamptz,
    PRIMARY KEY (repo_id, name_canon, version_canon),
    CHECK ((state = 'live') = (removed_at IS NULL))
);

-- The live lines of a crate in the order of their publishes: its index file (R-CARGO-006), its stored versions and the search's versions.
CREATE INDEX cargo_versions_live ON cargo_versions (repo_id, name_canon, seq) WHERE state = 'live';

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the rows with the
-- repository's other rows: the function of 00298 with the delete of cargo_versions.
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
