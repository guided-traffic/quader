-- quader:phase expand
--
-- The links of a file and of a repository are read page by page (api-and-ui.md R-API-088): those nobody revoked first, each half newest
-- first. Each list walks its own index backwards from its cursor; the first one also counts a file's links.
DROP INDEX file_link_repository;
CREATE INDEX file_link_repository ON file_link (repository_id, path, (revoked_at IS NULL), created_at, id);
CREATE INDEX file_link_repository_order ON file_link (repository_id, (revoked_at IS NULL), created_at, id);
