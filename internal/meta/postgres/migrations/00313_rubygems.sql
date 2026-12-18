-- quader:phase expand
--
-- The tables of the RubyGems format (formats/rubygems.md R-GEMS-003, R-GEMS-005, R-GEMS-006, R-GEMS-009, R-GEMS-010, R-GEMS-012). They
-- carry no blob reference (storage.md R-STOR-003 rule 1); the items do. They are written by the storage hook in the transaction that
-- writes the .gem, and by a yank in a transaction of its own.
--
-- rubygems_gems is a gem name a local repository took, keyed by the name as the format folds it to lower case (name_fold), so that a
-- second spelling of a name meets the row it collides with (Q-GEMS-6): name is the spelling the repository holds. info_md5 is the MD5 of the gem's info file as
-- served to a caller who reads every file of it, '' while none is listed: the last field of the gem's line in versions, kept when the
-- gem's files change so that versions is rendered without rendering any info (R-GEMS-005).
CREATE TABLE rubygems_gems (
    repo_id    bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name_fold  text        COLLATE "C" NOT NULL CHECK (length(name_fold) BETWEEN 1 AND 128),
    name       text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 128),
    info_md5   text        COLLATE "C" NOT NULL DEFAULT '' CHECK (info_md5 = '' OR info_md5 ~ '^[0-9a-f]{32}$'),
    changed_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name_fold)
);

-- rubygems_files is a file of a gem version: one platform's .gem, keyed by the version as RubyGems writes it and the platform of the file
-- name (ruby for a pure gem). original_platform is the platform as the specification names it, which the specs files list (mswin32
-- beside x86-mswin32). It holds the .gem's SHA-256, the specification as JSON, from which the .rz is written (R-GEMS-006), the file's line
-- of the info file as served (R-GEMS-005), whether the push kept Sigstore bundles beside it (R-GEMS-009) and the version's yank with the
-- reason for the screens (R-GEMS-012). It stays when the file is deleted: a deleted row is the file's tombstone, which keeps the
-- checksum, so that within 90 days only the same .gem takes the name, version and platform again (R-GEMS-010). state is live, trashed
-- (the .gem is in the trash) or deleted (the tombstone). The rows of a gem go with its gem's row.
CREATE TABLE rubygems_files (
    repo_id           bigint      NOT NULL,
    name_fold         text        COLLATE "C" NOT NULL,
    version           text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    platform          text        COLLATE "C" NOT NULL CHECK (length(platform) BETWEEN 1 AND 64),
    original_platform text        COLLATE "C" NOT NULL CHECK (length(original_platform) BETWEEN 1 AND 64),
    sha256            bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    size              bigint      NOT NULL CHECK (size >= 0),
    prerelease        boolean     NOT NULL,
    spec              jsonb       NOT NULL,
    info_line         text        COLLATE "C" NOT NULL CHECK (length(info_line) BETWEEN 1 AND 1048576),
    attestations      boolean     NOT NULL DEFAULT false,
    yanked            boolean     NOT NULL DEFAULT false,
    yank_reason       text        NOT NULL DEFAULT '' CHECK (length(yank_reason) <= 512 AND (yanked OR yank_reason = '')),
    published_at      timestamptz NOT NULL,
    changed_at        timestamptz NOT NULL DEFAULT now(),
    state             text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed', 'deleted')),
    removed_at        timestamptz,
    PRIMARY KEY (repo_id, name_fold, version, platform),
    FOREIGN KEY (repo_id, name_fold) REFERENCES rubygems_gems (repo_id, name_fold) ON DELETE CASCADE,
    CHECK ((state = 'live') = (removed_at IS NULL))
);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the gems with the
-- repository's other rows, their files with them: the function of 00306 with the delete of rubygems_gems.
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
    DELETE FROM rubygems_gems WHERE repo_id = rid;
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
