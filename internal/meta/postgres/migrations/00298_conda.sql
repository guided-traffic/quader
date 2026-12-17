-- quader:phase expand
--
-- The tables of the conda format (formats/conda.md R-CONDA-005, R-CONDA-008 to R-CONDA-011, Q-CONDA-34). They carry no blob reference
-- (storage.md R-STOR-003 rule 1); the items do. They are written by the storage hooks in the transaction that writes, trashes or restores
-- the item.
--
-- conda_records is a row per package file a local repository took: its subdir and file name, the name, version, build and build number
-- its index.json names, the file's SHA-256 (a path holds one file, Q-CONDA-6) and its record in the form Stored (R-CONDA-005), compact
-- with its keys sorted, kept as the bytes the format wrote. A row goes to the trash with its file and comes back with it; it goes with its
-- item when the file is removed for good. The repository is reached through the item, which cascades from it: the table needs no
-- statement in the purge of a retired repository.
CREATE TABLE conda_records (
    item_id      bigint      PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    repo_id      bigint      NOT NULL,
    subdir       text        COLLATE "C" NOT NULL CHECK (length(subdir) BETWEEN 1 AND 32),
    file         text        COLLATE "C" NOT NULL CHECK (length(file) BETWEEN 1 AND 211),
    name         text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    version      text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    build        text        COLLATE "C" NOT NULL CHECK (length(build) BETWEEN 1 AND 64),
    build_number bigint      NOT NULL CHECK (build_number >= 0),
    sha256       bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    record       bytea       NOT NULL CHECK (octet_length(record) BETWEEN 2 AND 65536),
    stored_at    timestamptz NOT NULL DEFAULT now(),
    state        text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed')),
    UNIQUE (repo_id, subdir, file)
);

-- The live records of a name in a subdir: what the name's shard lists, and what the caller's filter and the classic index read by
-- subdir (R-CONDA-006, R-CONDA-007, R-CONDA-010).
CREATE INDEX conda_records_name ON conda_records (repo_id, subdir, name) WHERE state = 'live';

-- The files of a package version, live and in the trash (R-CONDA-011), and a package's stored versions, the newest publish first.
CREATE INDEX conda_records_version ON conda_records (repo_id, name, version);
CREATE INDEX conda_records_stored ON conda_records (repo_id, name, stored_at) WHERE state = 'live';

-- conda_shards is a name's shard in a subdir as a commit, a removal or a restore wrote it (R-CONDA-010, Q-CONDA-7): its compressed bytes
-- and their SHA-256, the shard's name. A name has at most one current shard (replaced_at NULL); the one it replaces keeps its row, marked
-- with the time of the revision that replaced it, and stays served by its hash for seven days, as CEP-16 asks, before the commits of the
-- repository remove it (Q-CONDA-36). A shard of the same bytes written again is current again.
CREATE TABLE conda_shards (
    repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    subdir      text        COLLATE "C" NOT NULL CHECK (length(subdir) BETWEEN 1 AND 32),
    sha256      bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    name        text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    body        bytea       NOT NULL,
    written_at  timestamptz NOT NULL,
    replaced_at timestamptz,
    PRIMARY KEY (repo_id, subdir, sha256)
);

-- The current shard of each name: a subdir's shard index (R-CONDA-006).
CREATE UNIQUE INDEX conda_shards_current ON conda_shards (repo_id, subdir, name) WHERE replaced_at IS NULL;

-- The replaced shards of a repository, by the time they were replaced: what a commit removes after seven days.
CREATE INDEX conda_shards_replaced ON conda_shards (repo_id, replaced_at) WHERE replaced_at IS NOT NULL;

-- conda_index_revisions is the index revision of a repository (R-CONDA-010): raised in the transaction of every commit, removal and
-- restore that changes the repository's records, so that a rendering of an index is keyed by it and no replica serves an index older
-- than the last commit. A restore of a backup raises it as every revision column. changed_at is the time of the revision: a shard
-- index's created_at, the time a shard it wrote or replaced carries. Commits to one repository wait on its row in turn (H-4100).
CREATE TABLE conda_index_revisions (
    repo_id    bigint      PRIMARY KEY REFERENCES repositories (id) ON DELETE CASCADE,
    revision   bigint      NOT NULL DEFAULT 1 CHECK (revision >= 1),
    changed_at timestamptz NOT NULL DEFAULT now()
);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the rows with the
-- repository's other rows: the function of 00260 with the deletes of conda_shards and conda_index_revisions.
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
