-- quader:phase expand
--
-- The tables of the pub format (formats/pub.md R-PUB-003, R-PUB-007, R-PUB-009, R-PUB-010, R-PUB-012, R-PUB-013). They carry no blob
-- reference (storage.md R-STOR-003 rule 1); the items do. They are written by the storage hook in the transaction that writes an archive.
--
-- pub_packages is a package name a repository holds, a local's by a publish and a remote's by its listing's fill (Q-PUB-43), keyed by
-- the name as the format folds it to lower case (name_fold), so that a second spelling of a name meets the row it collides with
-- (Q-PUB-5): name is the spelling the repository holds. discontinued and
-- replaced_by are the package's discontinuation, which its listing carries as isDiscontinued and replacedBy (R-PUB-012); they stay
-- when the package's last version goes, so that a new version keeps the mark (R-PUB-013).
CREATE TABLE pub_packages (
    repo_id         bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name_fold       text        COLLATE "C" NOT NULL CHECK (length(name_fold) BETWEEN 1 AND 64),
    name            text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 1 AND 64),
    discontinued    boolean     NOT NULL DEFAULT false,
    replaced_by     text        COLLATE "C" NOT NULL DEFAULT '' CHECK (length(replaced_by) <= 64 AND (discontinued OR replaced_by = '')),
    discontinued_at timestamptz,
    changed_at      timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name_fold),
    CHECK (discontinued = (discontinued_at IS NOT NULL))
);

-- pub_versions is a version of a package: one archive, keyed by the version's canonical form (version_canon, pub_semver's
-- canonicalizedVersion), so that two texts of one version (1.0.0-01 and 1.0.0-1) meet the row they collide with (R-PUB-003); version
-- is the text as published, sort_key its place in pub's order (pubver.Key). It holds the archive's SHA-256, the listing's
-- archive_sha256, the pubspec as the JSON the listing carries byte for byte, its keys in the document's order (Q-PUB-7, which jsonb would
-- reorder), the Dart SDK's and Flutter's constraints for the screens and the
-- properties, the README, CHANGELOG and license file kept of the archive, each cut at 512 KiB (Q-PUB-34), and the retraction with a
-- reason for the screens (R-PUB-012). It stays when the version is deleted: a deleted row is the version's tombstone, which keeps the
-- SHA-256, so that within 90 days only the same archive takes the version again (R-PUB-010, Q-PUB-9). state is live, trashed (the archive
-- is in the trash) or deleted (the tombstone). The rows of a package go with its package's row.
CREATE TABLE pub_versions (
    repo_id          bigint      NOT NULL,
    name_fold        text        COLLATE "C" NOT NULL,
    version_canon    text        COLLATE "C" NOT NULL CHECK (length(version_canon) BETWEEN 1 AND 256),
    version          text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    sort_key         bytea       NOT NULL,
    sha256           bytea       NOT NULL CHECK (octet_length(sha256) = 32),
    size             bigint      NOT NULL CHECK (size >= 0),
    pubspec          text        NOT NULL CHECK (octet_length(pubspec) BETWEEN 2 AND 1048576),
    sdk              text        NOT NULL DEFAULT '' CHECK (length(sdk) <= 65536),
    flutter          text        NOT NULL DEFAULT '' CHECK (length(flutter) <= 65536),
    readme_name      text        NOT NULL DEFAULT '',
    readme           bytea,
    readme_size      bigint      NOT NULL DEFAULT 0,
    readme_cut       boolean     NOT NULL DEFAULT false,
    changelog_name   text        NOT NULL DEFAULT '',
    changelog        bytea,
    changelog_size   bigint      NOT NULL DEFAULT 0,
    changelog_cut    boolean     NOT NULL DEFAULT false,
    license_name     text        NOT NULL DEFAULT '',
    license          bytea,
    license_size     bigint      NOT NULL DEFAULT 0,
    license_cut      boolean     NOT NULL DEFAULT false,
    retracted        boolean     NOT NULL DEFAULT false,
    retract_reason   text        NOT NULL DEFAULT '' CHECK (length(retract_reason) <= 512 AND (retracted OR retract_reason = '')),
    published_at     timestamptz NOT NULL,
    changed_at       timestamptz NOT NULL DEFAULT now(),
    state            text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed', 'deleted')),
    removed_at       timestamptz,
    PRIMARY KEY (repo_id, name_fold, version_canon),
    FOREIGN KEY (repo_id, name_fold) REFERENCES pub_packages (repo_id, name_fold) ON DELETE CASCADE,
    CHECK ((state = 'live') = (removed_at IS NULL)),
    CHECK (coalesce(octet_length(readme), 0) <= 524288 AND coalesce(octet_length(changelog), 0) <= 524288
           AND coalesce(octet_length(license), 0) <= 524288)
);

-- The live versions of a repository's packages, the newest publish first: the screens' stored versions (R-PUB-026).
CREATE INDEX pub_versions_published ON pub_versions (repo_id, name_fold, published_at DESC) WHERE state = 'live';

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the packages with the
-- repository's other rows, their versions with them: the function of 00317 with the delete of pub_packages.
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
    DELETE FROM pub_packages WHERE repo_id = rid;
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

