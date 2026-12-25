-- quader:phase expand
--
-- A path in a repository has at most 2,048 bytes, and every key holds it (generic.md R-GENERIC-002, storage.md R-STOR-003, Q-GENERIC-53,
-- Q-STOR-870). An index row holds 2,704 bytes: the two children indexes stored the folder's path twice, as parent_path and at the head of
-- path, so an upload at a path of 1,341 bytes that does not compress failed. They hold the name now, and a key is never longer than the
-- path itself.

-- The last segment of a path whose folder is parent. Within one folder the byte order of the names is the byte order of the paths. The
-- three statements that page through one folder spell the expression as the indexes do.
CREATE FUNCTION item_name(path text, parent text) RETURNS text LANGUAGE sql IMMUTABLE PARALLEL SAFE AS $$
    SELECT CASE WHEN parent = '' THEN path ELSE substr(path, length(parent) + 2) END COLLATE "C"
$$;

-- A row over the bound goes, live or in the trash can, with the links to its path: no request can address it, and an update of a kept one
-- would fail the check below. One exists only where the text compressed or a copy joined two long paths. The triggers of items count the
-- usage and queue the blobs as for any delete; a folder above that is empty now stays and is deleted as any other.
DELETE FROM items WHERE octet_length(path) > 2048;
DELETE FROM file_link WHERE octet_length(path) > 2048;
DELETE FROM index_holds WHERE octet_length(unit) > 2048;
-- A badge's subject is a slash and a path. Its row is kept for the next reader, who writes it again.
DELETE FROM status_badge WHERE octet_length(subject) > 2049;

DROP INDEX items_children;
CREATE INDEX items_children ON items (repo_id, parent_path, item_name(path, parent_path)) WHERE trashed_at IS NULL;
DROP INDEX items_child_folders;
CREATE INDEX items_child_folders ON items (repo_id, parent_path, item_name(path, parent_path)) WHERE kind = 'folder' AND trashed_at IS NULL;

-- Built again as the newest of the three: on a table without statistics (a new database, a restore) two indexes that begin with the
-- repository cost the lookup of one path the same, the planner takes the newest, and items_children no longer holds the path.
DROP INDEX items_live_path;
CREATE UNIQUE INDEX items_live_path ON items (repo_id, path) WHERE trashed_at IS NULL;

-- repository.MaxPathBytes. The item store refuses a longer path before it writes one; the checks stand behind it.
ALTER TABLE items ADD CONSTRAINT items_path_check CHECK (octet_length(path) <= 2048);
ALTER TABLE file_link
    DROP CONSTRAINT file_link_path_check,
    ADD CONSTRAINT file_link_path_check CHECK (path <> '' AND octet_length(path) <= 2048);
ALTER TABLE index_holds
    DROP CONSTRAINT index_holds_unit_check,
    ADD CONSTRAINT index_holds_unit_check CHECK (octet_length(unit) <= 2048);
ALTER TABLE status_badge
    DROP CONSTRAINT status_badge_subject_check,
    ADD CONSTRAINT status_badge_subject_check CHECK (subject <> '' AND octet_length(subject) <= 2049);
