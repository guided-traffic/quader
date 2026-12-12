-- quader:phase expand
--
-- The tables of the Ollama format (formats/ollama.md R-OLL-005): a row per stored model or model list of a name, and a row per thing a
-- manifest names, a model's config and layers as blob and a list's children as child with the runner and the format the list names. A
-- child is a model the client fetches as a blob of the name (Q-OLL-8): it has a row of its own, written when the list is committed, whose
-- references hold its blobs. The rows carry no blob reference (storage.md R-STOR-003 rule 1), so they never hold a blob against garbage
-- collection; the items do. They are written by the storage hooks in the transaction that writes the items, stay while an item is in the
-- trash, and go with the removal of the manifest's item or of a child's blob.
--
-- name is the folded "<namespace>/<model>" (R-OLL-002); digest the SHA-256 of the manifest's item; content_size the sum of a model's
-- config and layers, 0 for a list.
CREATE TABLE ollama_manifests (
    repo_id      bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name         text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 3 AND 161),
    digest       bytea       NOT NULL CHECK (octet_length(digest) = 32),
    media_type   text        NOT NULL CHECK (length(media_type) <= 255),
    size         bigint      NOT NULL CHECK (size >= 0),
    content_size bigint      NOT NULL DEFAULT 0 CHECK (content_size >= 0),
    created_at   timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, name, digest)
);

CREATE TABLE ollama_references (
    repo_id  bigint NOT NULL,
    name     text   COLLATE "C" NOT NULL,
    manifest bytea  NOT NULL,
    target   bytea  NOT NULL CHECK (octet_length(target) = 32),
    kind     text   NOT NULL CHECK (kind IN ('blob', 'child')),
    runner   text   CHECK (length(runner) <= 64),
    format   text   CHECK (length(format) <= 64),
    PRIMARY KEY (repo_id, name, manifest, target),
    CHECK (kind = 'child' OR (runner IS NULL AND format IS NULL)),
    FOREIGN KEY (repo_id, name, manifest) REFERENCES ollama_manifests (repo_id, name, digest) ON DELETE CASCADE
);

-- The manifests that name a target: the question of every removal of a blob or a manifest.
CREATE INDEX ollama_references_target ON ollama_references (repo_id, name, target);

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067, Q-REPO-376) removes the
-- rows of the Ollama tables with the content they describe (ollama_references goes with ollama_manifests). The function below is the one
-- of 00228 with the delete of ollama_manifests.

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
    DELETE FROM oci_manifests WHERE repo_id = rid;
    DELETE FROM ollama_manifests WHERE repo_id = rid;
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
