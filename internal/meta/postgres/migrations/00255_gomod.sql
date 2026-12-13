-- quader:phase expand
--
-- The table of the Go format (formats/go.md R-GO-005, R-GO-007, Q-GO-2). It carries no blob reference (storage.md R-STOR-003 rule 1);
-- the items do. It is written by the storage hooks in the transaction that writes or removes the items.
--
-- gomod_versions is a row per module version a local repository took, keyed by the module path as written (R-GO-003) and the canonical
-- version (R-GO-004). It holds the two h1: hashes of the version, of its files and of its .mod, which go.sum pins in every consumer; the
-- facts of its go.mod (facts, the JSON the version's attributes hold too); the module's README, cut at 64 KiB (readme_cut); and the time
-- of the publish. It stays when the version is deleted: a deleted row is the version's tombstone, which keeps both hashes, so that only
-- the same files take the version again (R-GO-007). module_folded is the path folded by the format (modpath.Fold), the key a path that
-- differs only by case is looked up by (Q-GO-2); state is live, trashed (the zip is in the trash) or deleted (the tombstone).
CREATE TABLE gomod_versions (
    repo_id       bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    module        text        COLLATE "C" NOT NULL CHECK (length(module) BETWEEN 1 AND 512),
    module_folded text        COLLATE "C" NOT NULL CHECK (length(module_folded) BETWEEN 1 AND 512),
    version       text        COLLATE "C" NOT NULL CHECK (length(version) BETWEEN 1 AND 128),
    zip_hash      text        COLLATE "C" NOT NULL CHECK (zip_hash LIKE 'h1:%'),
    mod_hash      text        COLLATE "C" NOT NULL CHECK (mod_hash LIKE 'h1:%'),
    facts         jsonb       NOT NULL,
    readme_name   text        COLLATE "C" NOT NULL DEFAULT '' CHECK (readme_name IN ('', 'README.md', 'README')),
    readme        bytea       NOT NULL DEFAULT ''::bytea CHECK (octet_length(readme) <= 65536),
    readme_cut    boolean     NOT NULL DEFAULT false,
    published_at  timestamptz NOT NULL DEFAULT now(),
    state         text        NOT NULL DEFAULT 'live' CHECK (state IN ('live', 'trashed', 'deleted')),
    removed_at    timestamptz,
    PRIMARY KEY (repo_id, module, version),
    CHECK ((state = 'live') = (removed_at IS NULL))
);

-- The live versions of a module: its stored versions, the newest publish first.
CREATE INDEX gomod_versions_live ON gomod_versions (repo_id, module, published_at) WHERE state = 'live';

-- A live module whose path differs from a publish's only by case (Q-GO-2).
CREATE INDEX gomod_versions_folded ON gomod_versions (repo_id, module_folded) WHERE state = 'live';

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the rows with the
-- repository's other rows: the function of 00251 with the delete of gomod_versions.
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
