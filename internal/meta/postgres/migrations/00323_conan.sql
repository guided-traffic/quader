-- quader:phase expand
--
-- The tables of the Conan format (formats/conan.md R-CONAN-005, R-CONAN-011 to R-CONAN-014). They carry no blob reference (storage.md
-- R-STOR-003 rule 1); the items do. The storage hook writes them in the transaction that writes a file of a revision.
--
-- conan_revisions is a revision of a reference (Q-CONAN-44): a recipe revision with package_id and prev '', a package revision of the
-- binary package_id of that recipe revision otherwise. A binary has no row of its own: it is the package revisions that share its package
-- ID, whose conaninfo.txt is one text, because the package ID is its SHA-1. version is the reference without its name, as Quader names the
-- version of a package (1.3.1, 1.3.1@acme/stable). state is pending until the revision's manifest is accepted (R-CONAN-014) and complete
-- from then on, with revised_at, the time of the revision every answer gives (Q-CONAN-19), and for a package revision its conaninfo.txt
-- as the bytes the client sent. last_file_at is when the last file arrived.
CREATE TABLE conan_revisions (
    id           bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    repo_id      bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name         text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 2 AND 101),
    version      text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 2 AND 200),
    rrev         text        COLLATE "C" NOT NULL CHECK (length(rrev) IN (32, 40)),
    package_id   text        COLLATE "C" NOT NULL DEFAULT '' CHECK (length(package_id) IN (0, 40)),
    prev         text        COLLATE "C" NOT NULL DEFAULT '' CHECK (length(prev) IN (0, 32)),
    state        text        NOT NULL DEFAULT 'pending' CHECK (state IN ('pending', 'complete')),
    revised_at   timestamptz,
    conaninfo    bytea       CHECK (octet_length(conaninfo) <= 1048576),
    last_file_at timestamptz NOT NULL DEFAULT now(),
    UNIQUE (repo_id, name, version, rrev, package_id, prev),
    CHECK ((package_id = '') = (prev = '')),
    CHECK ((state = 'complete') = (revised_at IS NOT NULL)),
    CHECK ((conaninfo IS NOT NULL) = (state = 'complete' AND package_id <> ''))
);

-- conan_files is a file of a revision: path is the file's path within the revision (conanfile.py, metadata/logs/build.log). The row goes
-- with its item, and an item in the trash keeps it, so a file restored from the trash is the revision's again. A revision uploaded again
-- while its files are in the trash has the rows of both: the files it holds are those of live items.
CREATE TABLE conan_files (
    item_id     bigint PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    revision_id bigint NOT NULL REFERENCES conan_revisions (id) ON DELETE CASCADE,
    path        text   COLLATE "C" NOT NULL CHECK (octet_length(path) BETWEEN 1 AND 1024)
);

CREATE INDEX conan_files_revision ON conan_files (revision_id, path);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the revisions with the
-- repository's other rows, their files with them: the function of 00319 with the delete of conan_revisions.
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
    DELETE FROM conan_revisions WHERE repo_id = rid;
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

