-- quader:phase expand
--
-- The tables of the VS Code extension format (formats/vsx.md R-VSX-013 to R-VSX-015). They carry no blob reference (storage.md
-- R-STOR-003 rule 1); the items do. A remote writes them from the upstream's documents it fetched (vsx_extensions, vsx_versions) and from
-- the commit of a .vsix it filled (vsx_files).
--
-- vsx_extensions is an extension a repository knows, by its ID folded (namespace.name in lower case, the identity Open VSX compares), with
-- the spelling, the display name and the facts of the upstream's document (R-VSX-025) as the upstream wrote them.
CREATE TABLE vsx_extensions (
    repo_id      bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    folded       text   COLLATE "C" NOT NULL CHECK (octet_length(folded) BETWEEN 3 AND 512),
    namespace    text   COLLATE "C" NOT NULL CHECK (octet_length(namespace) BETWEEN 1 AND 255),
    name         text   COLLATE "C" NOT NULL CHECK (octet_length(name) BETWEEN 1 AND 255),
    display_name text   NOT NULL DEFAULT '' CHECK (octet_length(display_name) <= 1024),
    facts        jsonb  NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(facts) = 'object' AND octet_length(facts::text) <= 262144),
    PRIMARY KEY (repo_id, folded)
);

-- vsx_versions is one version of an extension for one target platform as a page of the upstream's version list names it: page is the
-- stored path of that page, '' for a version the upstream no longer lists whose .vsix the remote holds (repositories-and-proxy.md
-- R-REPO-079). published_at is the upstream's timestamp, NULL where it names none; never Quader's clock. key_id names the key of the
-- version's signature, '' for none.
CREATE TABLE vsx_versions (
    repo_id          bigint      NOT NULL,
    folded           text        COLLATE "C" NOT NULL,
    version          text        COLLATE "C" NOT NULL CHECK (octet_length(version) BETWEEN 1 AND 255),
    platform         text        COLLATE "C" NOT NULL CHECK (octet_length(platform) BETWEEN 3 AND 32),
    sort_key         bytea       NOT NULL CHECK (octet_length(sort_key) <= 1024),
    published_at     timestamptz,
    pre_release      boolean     NOT NULL DEFAULT false,
    engine           text        NOT NULL DEFAULT '' CHECK (octet_length(engine) <= 255),
    dependencies     text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(dependencies) <= 1000),
    pack             text[]      NOT NULL DEFAULT '{}' CHECK (cardinality(pack) <= 1000),
    web              boolean     NOT NULL DEFAULT false,
    signature_listed boolean     NOT NULL DEFAULT false,
    sha256_listed    boolean     NOT NULL DEFAULT false,
    key_id           text        COLLATE "C" NOT NULL DEFAULT '' CHECK (octet_length(key_id) <= 64),
    page             text        COLLATE "C" NOT NULL DEFAULT '' CHECK (octet_length(page) <= 1024),
    PRIMARY KEY (repo_id, folded, version, platform),
    FOREIGN KEY (repo_id, folded) REFERENCES vsx_extensions (repo_id, folded) ON DELETE CASCADE
);

CREATE INDEX vsx_versions_page ON vsx_versions (repo_id, page) WHERE page <> '';

-- vsx_files is a stored .vsix: its version and platform, and its signature's check at the fill (R-VSX-015): verified, not_signed where
-- the upstream lists no signature, key_unavailable where the key could not be read. The row goes with its item, and an item in the trash
-- keeps it.
CREATE TABLE vsx_files (
    item_id   bigint PRIMARY KEY REFERENCES items (id) ON DELETE CASCADE,
    repo_id   bigint NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    folded    text   COLLATE "C" NOT NULL CHECK (octet_length(folded) BETWEEN 3 AND 512),
    version   text   COLLATE "C" NOT NULL CHECK (octet_length(version) BETWEEN 1 AND 255),
    platform  text   COLLATE "C" NOT NULL CHECK (octet_length(platform) BETWEEN 3 AND 32),
    signature text   NOT NULL CHECK (signature IN ('verified', 'not_signed', 'key_unavailable')),
    key_id    text   COLLATE "C" NOT NULL DEFAULT '' CHECK (octet_length(key_id) <= 64)
);

CREATE INDEX vsx_files_version ON vsx_files (repo_id, folded, version, platform);

-- The scheme openvsx-ed25519 (signatures.md R-SIG-006, formats/vsx.md R-VSX-015): Open VSX's registry signature of a .vsix, the .sigzip
-- beside it, by the key the registry names. A remote stores the .sigzip, and its row names this scheme.
ALTER TABLE signature_objects DROP CONSTRAINT signature_objects_scheme_check;
ALTER TABLE signature_objects ADD CONSTRAINT signature_objects_scheme_check
    CHECK (scheme IN ('sigstore-bundle', 'cosign-legacy', 'notation-jws', 'notation-cose', 'nuget-cms', 'openpgp', 'npm-registry',
                      'public-key', 'pep740', 'apk-rsa', 'gem-x509', 'openvsx-ed25519', 'unknown'));

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the extensions with
-- the repository's other rows, their versions with them, and the files' rows: the function of 00326 with the deletes of vsx_files and
-- vsx_extensions.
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
