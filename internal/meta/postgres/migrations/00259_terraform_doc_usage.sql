-- quader:phase expand
--
-- The pages of a Terraform provider's documentation count into the repository's usage (formats/terraform.md R-TF-023, storage.md
-- R-STOR-049): a page's Markdown is a database row that the stored archive's bytes do not measure, up to 64 MiB per version. The
-- statement-level triggers on tf_doc_pages append octet_length(body) to storage_usage_deltas as the triggers on items append a file's
-- size (00003), so the fold, the quota's admission and every figure read it with the files; a page adds no file. A publish and, once
-- built, a remote's set (R-TF-024) write the same rows, so both are counted. Pages written before this step are not counted.
CREATE FUNCTION tf_doc_pages_usage_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO storage_usage_deltas (repo_id, logical_bytes)
    SELECT n.repo_id, sum(octet_length(n.body)) FROM new_rows n GROUP BY n.repo_id;
    RETURN NULL;
END $$;

CREATE FUNCTION tf_doc_pages_usage_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO storage_usage_deltas (repo_id, logical_bytes)
    SELECT o.repo_id, -sum(octet_length(o.body)) FROM old_rows o GROUP BY o.repo_id;
    RETURN NULL;
END $$;

-- An update that leaves every body's length as it was appends no row.
CREATE FUNCTION tf_doc_pages_usage_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO storage_usage_deltas (repo_id, logical_bytes)
    SELECT d.repo_id, sum(d.bytes)
      FROM (SELECT o.repo_id, -octet_length(o.body)::bigint AS bytes FROM old_rows o
            UNION ALL
            SELECT n.repo_id, octet_length(n.body)::bigint FROM new_rows n) d
     GROUP BY d.repo_id
    HAVING sum(d.bytes) <> 0;
    RETURN NULL;
END $$;

CREATE TRIGGER tf_doc_pages_usage_ins AFTER INSERT ON tf_doc_pages
    REFERENCING NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION tf_doc_pages_usage_insert();
CREATE TRIGGER tf_doc_pages_usage_del AFTER DELETE ON tf_doc_pages
    REFERENCING OLD TABLE AS old_rows FOR EACH STATEMENT EXECUTE FUNCTION tf_doc_pages_usage_delete();
CREATE TRIGGER tf_doc_pages_usage_upd AFTER UPDATE ON tf_doc_pages
    REFERENCING OLD TABLE AS old_rows NEW TABLE AS new_rows FOR EACH STATEMENT EXECUTE FUNCTION tf_doc_pages_usage_update();

-- The recount after a restore (00046) counts the pages too, so a restored installation's figures are the ones its writers keep.
CREATE OR REPLACE FUNCTION storage_usage_recount() RETURNS void LANGUAGE plpgsql AS $$
BEGIN
    DELETE FROM storage_usage_deltas;
    DELETE FROM repository_usage;
    INSERT INTO repository_usage (repo_id, logical_bytes, files, folders)
    SELECT u.repo_id, sum(u.logical_bytes), sum(u.files), sum(u.folders)
      FROM (SELECT i.repo_id,
                   coalesce(sum(CASE WHEN i.kind = 'file' THEN i.size ELSE 0 END), 0) AS logical_bytes,
                   count(*) FILTER (WHERE i.kind = 'file') AS files,
                   count(*) FILTER (WHERE i.kind = 'folder') AS folders
              FROM items i
             WHERE i.trashed_at IS NULL
             GROUP BY i.repo_id
            UNION ALL
            SELECT p.repo_id, sum(octet_length(p.body)), 0, 0
              FROM tf_doc_pages p
             GROUP BY p.repo_id) u
     GROUP BY u.repo_id;
    UPDATE storage_usage_totals
       SET physical_bytes = (SELECT coalesce(sum(b.size), 0) FROM blobs b WHERE b.state = 'live'),
           blobs          = (SELECT count(*) FROM blobs b WHERE b.state = 'live'),
           updated_at     = now()
     WHERE id = 1;
END $$;
