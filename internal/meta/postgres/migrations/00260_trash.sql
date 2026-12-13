-- quader:phase expand
--
-- The trash can (storage.md R-STOR-022, Q-STOR-748, Q-STOR-749). A person's delete, a person's overwrite and a cleanup rule's removal
-- in a local repository set items.trashed_at, trashed_by and trash_operation instead of removing the rows (00002 holds the columns and
-- the partial indexes); the purge of the collection run removes them once the retention has passed.
--
-- trash_operations: data, one row per deletion: the repository, the path the person named (a folder, a file, or the first path a
-- format's delete named), the cause (a person's delete, an overwrite's replaced content, a cleanup rule's removal), the package and the
-- version where every item is one version's, the count and the bytes of its files, when and by whom. A cascade of a storage hook joins
-- the operation of the removal it follows (Q-STOR-744). The row goes with its repository; the purge removes it with its last item.
CREATE TABLE trash_operations (
    id          uuid             PRIMARY KEY,
    repo_id     bigint           NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    path        text COLLATE "C" NOT NULL,
    cause       text             NOT NULL CHECK (cause IN ('delete', 'overwrite', 'cleanup')),
    package     text             NOT NULL DEFAULT '',
    version     text             NOT NULL DEFAULT '',
    items       bigint           NOT NULL DEFAULT 0 CHECK (items >= 0),
    bytes       bigint           NOT NULL DEFAULT 0 CHECK (bytes >= 0),
    trashed_at  timestamptz      NOT NULL DEFAULT now(),
    trashed_by  uuid
);
CREATE INDEX trash_operations_repo ON trash_operations (repo_id, trashed_at, id);
CREATE INDEX trash_operations_expiry ON trash_operations (trashed_at, id);

-- An item names its operation; an operation is removed only once no item names it. The column is NULL on every row stored before this
-- step, so the check reads nothing but the index it builds.
ALTER TABLE items ADD CONSTRAINT items_trash_operation_fkey FOREIGN KEY (trash_operation) REFERENCES trash_operations (id);
CREATE INDEX items_trash_operation ON items (trash_operation) WHERE trash_operation IS NOT NULL;

-- storage_settings: data, the one row of the runtime storage settings with the revision of the whole document (R-API-012, Q-STOR-749):
-- the trash can's switch and retention here, the capacity guard's levels in system_state (storage_capacity), both written by one PUT
-- in one transaction that raises the revision. version is the ETag.
CREATE TABLE storage_settings (
    id                    smallint    PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    version               bigint      NOT NULL DEFAULT 1 CHECK (version >= 1),
    trash_enabled         boolean     NOT NULL DEFAULT true,
    trash_retention_days  integer     NOT NULL DEFAULT 14 CHECK (trash_retention_days BETWEEN 0 AND 365),
    updated_at            timestamptz NOT NULL DEFAULT now(),
    updated_by            uuid        NULL REFERENCES principal (id) ON DELETE SET NULL
);
INSERT INTO storage_settings (id) VALUES (1);

-- Trashed bytes in the folded counters (Q-STOR-158 revisited): the deltas and repository_usage carry the size of the trashed files beside
-- the untrashed figures, which the quotas keep reading (R-STOR-029). The triggers of 00003 are replaced by the same ones that count both.
ALTER TABLE storage_usage_deltas ADD COLUMN trashed_bytes bigint NOT NULL DEFAULT 0;
ALTER TABLE repository_usage ADD COLUMN trashed_bytes bigint NOT NULL DEFAULT 0;

CREATE OR REPLACE FUNCTION items_usage_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO storage_usage_deltas (repo_id, logical_bytes, files, folders, trashed_bytes)
    SELECT n.repo_id,
           coalesce(sum(n.size) FILTER (WHERE n.kind = 'file' AND n.trashed_at IS NULL), 0),
           count(*) FILTER (WHERE n.kind = 'file' AND n.trashed_at IS NULL),
           count(*) FILTER (WHERE n.kind = 'folder' AND n.trashed_at IS NULL),
           coalesce(sum(n.size) FILTER (WHERE n.kind = 'file' AND n.trashed_at IS NOT NULL), 0)
      FROM new_rows n
     GROUP BY n.repo_id;
    RETURN NULL;
END $$;

CREATE OR REPLACE FUNCTION items_usage_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO storage_usage_deltas (repo_id, logical_bytes, files, folders, trashed_bytes)
    SELECT o.repo_id,
           -coalesce(sum(o.size) FILTER (WHERE o.kind = 'file' AND o.trashed_at IS NULL), 0),
           -count(*) FILTER (WHERE o.kind = 'file' AND o.trashed_at IS NULL),
           -count(*) FILTER (WHERE o.kind = 'folder' AND o.trashed_at IS NULL),
           -coalesce(sum(o.size) FILTER (WHERE o.kind = 'file' AND o.trashed_at IS NOT NULL), 0)
      FROM old_rows o
     GROUP BY o.repo_id;
    RETURN NULL;
END $$;

-- A move to the trash subtracts a file from the untrashed figures and adds its size to the trashed bytes; an update that changes nothing
-- the counters see nets to zero and appends no row.
CREATE OR REPLACE FUNCTION items_usage_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO storage_usage_deltas (repo_id, logical_bytes, files, folders, trashed_bytes)
    SELECT d.repo_id, sum(d.logical_bytes), sum(d.files), sum(d.folders), sum(d.trashed_bytes)
      FROM (
            SELECT o.repo_id,
                   -(CASE WHEN o.kind = 'file' AND o.trashed_at IS NULL THEN o.size ELSE 0 END)     AS logical_bytes,
                   -(CASE WHEN o.kind = 'file' AND o.trashed_at IS NULL THEN 1 ELSE 0 END)          AS files,
                   -(CASE WHEN o.kind = 'folder' AND o.trashed_at IS NULL THEN 1 ELSE 0 END)        AS folders,
                   -(CASE WHEN o.kind = 'file' AND o.trashed_at IS NOT NULL THEN o.size ELSE 0 END) AS trashed_bytes
              FROM old_rows o
            UNION ALL
            SELECT n.repo_id,
                   (CASE WHEN n.kind = 'file' AND n.trashed_at IS NULL THEN n.size ELSE 0 END),
                   (CASE WHEN n.kind = 'file' AND n.trashed_at IS NULL THEN 1 ELSE 0 END),
                   (CASE WHEN n.kind = 'folder' AND n.trashed_at IS NULL THEN 1 ELSE 0 END),
                   (CASE WHEN n.kind = 'file' AND n.trashed_at IS NOT NULL THEN n.size ELSE 0 END)
              FROM new_rows n
           ) d
     GROUP BY d.repo_id
    HAVING sum(d.logical_bytes) <> 0 OR sum(d.files) <> 0 OR sum(d.folders) <> 0 OR sum(d.trashed_bytes) <> 0;
    RETURN NULL;
END $$;

-- The recount of a backup restore (R-STOR-047) counts the trashed bytes as well, beside the pages of a Terraform provider's documentation
-- (00259).
CREATE OR REPLACE FUNCTION storage_usage_recount() RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM storage_usage_deltas;
    DELETE FROM repository_usage;
    INSERT INTO repository_usage (repo_id, logical_bytes, files, folders, trashed_bytes)
    SELECT u.repo_id, sum(u.logical_bytes), sum(u.files), sum(u.folders), sum(u.trashed_bytes)
      FROM (SELECT i.repo_id,
                   coalesce(sum(i.size) FILTER (WHERE i.kind = 'file' AND i.trashed_at IS NULL), 0) AS logical_bytes,
                   count(*) FILTER (WHERE i.kind = 'file' AND i.trashed_at IS NULL) AS files,
                   count(*) FILTER (WHERE i.kind = 'folder' AND i.trashed_at IS NULL) AS folders,
                   coalesce(sum(i.size) FILTER (WHERE i.kind = 'file' AND i.trashed_at IS NOT NULL), 0) AS trashed_bytes
              FROM items i
             GROUP BY i.repo_id
            UNION ALL
            SELECT p.repo_id, sum(octet_length(p.body)), 0, 0, 0
              FROM tf_doc_pages p
             GROUP BY p.repo_id) u
     GROUP BY u.repo_id;
    UPDATE storage_usage_totals
       SET physical_bytes = (SELECT coalesce(sum(b.size), 0) FROM blobs b WHERE b.state = 'live'),
           blobs          = (SELECT count(*) FROM blobs b WHERE b.state = 'live'),
           updated_at     = now()
     WHERE id = 1;
END $$;

-- upstream_repository_purge (00258) also deletes the repository's trash operations: content goes with a retired well-known
-- repository (Q-REPO-376). A retired well-known repository is a remote and trashes nothing, so the statement only keeps the purge
-- complete; it runs after items, whose trash_operation references the rows.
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
