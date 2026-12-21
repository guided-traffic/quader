-- quader:phase expand
--
-- The tables of the Hex format (formats/hex.md R-HEX-010 to R-HEX-017). They carry no blob reference (storage.md R-STOR-003 rule 1); the
-- items do. A local writes them in the transaction that stores a tarball (R-HEX-010, R-HEX-011); a remote from the upstream's verified
-- resources (R-HEX-016, package HEX-8). Every column the later packages of the format use is here (hex-plan.md: no later migration).
--
-- hex_releases is one release of a package: the name and version as Hex writes them, precedence the version's sort key in Elixir's order
-- (hexver.Precedence) by which a Package lists its releases, both checksums (R-HEX-005), the requirements and the metadata the screens
-- show as JSON, the README of contents.tar.gz cut at 64 KiB (Q-HEX-55), the retirement with Hex's reason (0 to 4) and message
-- (R-HEX-014), the upstream's fields Quader does not know (a remote's, Q-HEX-44), published_at (Quader's time of the publish for a local,
-- the upstream's for a remote) and changed_at (the newest change, Names' updated_at). item_id is the tarball, NULL for a remote's release
-- it does not hold and for a local's whose tarball was removed for good (the hooks then delete the row); docs_item_id the documentation
-- (R-HEX-013). A release whose tarball is in the trash keeps its row: its version stays held (Q-HEX-12), and the readers join the item.
CREATE TABLE hex_releases (
    repo_id        bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name           text        COLLATE "C" NOT NULL CHECK (octet_length(name) BETWEEN 2 AND 63),
    version        text        COLLATE "C" NOT NULL CHECK (octet_length(version) BETWEEN 5 AND 128),
    precedence     bytea       NOT NULL CHECK (octet_length(precedence) BETWEEN 1 AND 512),
    item_id        bigint      NULL UNIQUE REFERENCES items (id) ON DELETE SET NULL,
    docs_item_id   bigint      NULL UNIQUE REFERENCES items (id) ON DELETE SET NULL,
    inner_checksum bytea       NOT NULL CHECK (octet_length(inner_checksum) = 32),
    outer_checksum bytea       NOT NULL CHECK (octet_length(outer_checksum) = 32),
    requirements   jsonb       NOT NULL DEFAULT '[]' CHECK (jsonb_typeof(requirements) = 'array'),
    meta           jsonb       NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(meta) = 'object'),
    readme_name    text        NOT NULL DEFAULT '' CHECK (octet_length(readme_name) <= 255),
    readme         bytea       NOT NULL DEFAULT '' CHECK (octet_length(readme) <= 65536),
    readme_cut     boolean     NOT NULL DEFAULT false,
    retired_reason smallint    NULL CHECK (retired_reason BETWEEN 0 AND 4),
    retired_msg    text        NOT NULL DEFAULT '' CHECK (octet_length(retired_msg) <= 512),
    unknown        bytea       NOT NULL DEFAULT '' CHECK (octet_length(unknown) <= 65536),
    published_at   timestamptz NOT NULL DEFAULT now(),
    changed_at     timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name, version),
    CHECK (retired_reason IS NOT NULL OR retired_msg = '')
);

-- A package's releases in Elixir's order (R-HEX-004) and a repository's newest changes (Names).
CREATE INDEX hex_releases_order ON hex_releases (repo_id, name, precedence);

-- hex_packages is what a remote keeps of its upstream's Package besides the releases (R-HEX-016, package HEX-8): read_at, when it was
-- last read and verified, against the metadata period (R-REPO-025), and the message's fields Quader does not know. A local has no row.
CREATE TABLE hex_packages (
    repo_id bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name    text        COLLATE "C" NOT NULL CHECK (octet_length(name) BETWEEN 2 AND 63),
    read_at timestamptz NOT NULL DEFAULT now(),
    unknown bytea       NOT NULL DEFAULT '' CHECK (octet_length(unknown) <= 65536),
    PRIMARY KEY (repo_id, name)
);

-- hex_key_lists are the key lists a remote of hex.pm read and verified through the root keys (keys/intermediate and keys/signing,
-- R-HEX-016, Q-HEX-45, package HEX-8): the file as it came, kept so that the next read is held to it (the rollback check, H-4533).
CREATE TABLE hex_key_lists (
    repo_id bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    list    text        COLLATE "C" NOT NULL CHECK (list IN ('intermediate', 'signing')),
    body    bytea       NOT NULL CHECK (octet_length(body) BETWEEN 1 AND 65536),
    read_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, list)
);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes a remote's releases,
-- packages and key lists with its other rows: the function of 00328 with the deletes of hex_releases, hex_packages and hex_key_lists.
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
    DELETE FROM hex_releases WHERE repo_id = rid;
    DELETE FROM hex_packages WHERE repo_id = rid;
    DELETE FROM hex_key_lists WHERE repo_id = rid;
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
