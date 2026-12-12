-- quader:phase expand
--
-- Deletion and restore of the Ollama format (formats/ollama.md R-OLL-020, Q-OLL-35): R-OCI-033 with the format's names.
--
-- ollama_tombstones holds the manifests of a name that a restore's journal replay withheld: the replay of ollama.manifest.deleted writes
-- the mark and deletes nothing; the serve check refuses the manifest, its tags and the blobs no kept manifest of the name references; a
-- push of the digest is refused; `quader admin ollama reinstate` removes the mark. The table is data (R-BAK-004).
CREATE TABLE ollama_tombstones (
    repo_id     bigint      NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name        text        COLLATE "C" NOT NULL CHECK (length(name) BETWEEN 3 AND 161),
    digest      bytea       NOT NULL CHECK (octet_length(digest) = 32),
    withheld_at timestamptz NOT NULL DEFAULT now(),
    deleted_by  uuid,
    PRIMARY KEY (repo_id, name, digest)
);

-- The change area ollama_tombstones: the replay and the reinstate notify it, and every replica reads its set of names with a mark again.
-- A blob, a manifest or a tag of a name without a mark is served without a lookup.
INSERT INTO cluster_epoch (area) VALUES ('ollama_tombstones');

-- The audit log joins ollama.manifest.deleted into the row of the delete it belongs to, as it joins oci.manifest.deleted (R-OPS-056):
-- audit_row_key and its index of 00196 again, with the action among those of a delete.
DROP INDEX audit_event_row_idx;
DROP FUNCTION audit_row_key(text, text, jsonb, text, uuid, text, uuid, inet);

CREATE FUNCTION audit_row_key(action text, repository text, details jsonb, actor_type text, actor_id uuid, actor_name text,
                              token_id uuid, source_ip inet)
    RETURNS uuid
    LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
  SELECT md5(CASE
               WHEN action IN ('artifact.deployed', 'package.published', 'npm.publish') THEN 'upload'
               WHEN action IN ('artifact.deleted', 'oci.manifest.deleted', 'deb.package.deleted', 'npm.unpublish', 'package.deleted',
                               'ansible.version.deleted', 'ollama.manifest.deleted') THEN 'delete'
               ELSE action
             END
             || E'\x1f' || COALESCE(repository, '') || E'\x1f' || COALESCE(details ->> 'job', details ->> 'unit') || E'\x1f' || actor_type
             || E'\x1f' || COALESCE(actor_id::text, '') || E'\x1f' || COALESCE(actor_name, '') || E'\x1f'
             || COALESCE(token_id::text, '') || E'\x1f' || COALESCE(host(source_ip), ''))::uuid
$$;

CREATE INDEX audit_event_row_idx ON audit_event
    (audit_row_key(action, repository, details, actor_type, actor_id, actor_name, token_id, source_ip), occurred_at, id)
    WHERE action IN ('artifact.downloaded', 'bastion.data_key.handed', 'artifact.deployed', 'package.published', 'npm.publish',
                     'artifact.deleted', 'oci.manifest.deleted', 'deb.package.deleted', 'npm.unpublish', 'package.deleted',
                     'ansible.version.deleted', 'ollama.manifest.deleted', 'authz.write.allowed', 'authz.read.allowed')
      AND (details ->> 'unit') IS NOT NULL;

-- The purge of a retired repository of the built-in project upstream (repositories-and-proxy.md R-REPO-067) removes the marks with the
-- repository's other rows: the function of 00240 with the delete of ollama_tombstones.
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
