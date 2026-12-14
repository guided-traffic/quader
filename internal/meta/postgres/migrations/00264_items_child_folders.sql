-- quader:phase expand
-- quader:no-transaction
--
-- The folders of one level alone (storage.md R-STOR-017, `files=false` of the children listing, Q-STOR-780): the copy dialog's browse asks
-- a level's first folders, and items_children (00002) would walk every file of a level that holds thousands of files to find them.
-- Partial to the live folders, a small share of the items, so a file's write pays no entry. Built beside the table without blocking writes.
CREATE INDEX CONCURRENTLY IF NOT EXISTS items_child_folders ON items (repo_id, parent_path, path) WHERE kind = 'folder' AND trashed_at IS NULL;
