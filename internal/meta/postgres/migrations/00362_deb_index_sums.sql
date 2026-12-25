-- quader:phase expand
--
-- What an index of a local Debian repository lists is held to the bounds of Quader's own readers (formats/debian.md R-DEB-009).
--
-- deb_binaries keeps the length of the file's paragraph as an index writes it: the stored paragraph, the four fields the index adds
-- (index.Paragraph) and the line that separates it from the next. A remote's cached file stands in no index of Quader's and keeps 0.
ALTER TABLE deb_binaries ADD COLUMN index_bytes bigint NOT NULL DEFAULT 0 CHECK (index_bytes >= 0);

UPDATE deb_binaries b
   SET index_bytes = octet_length(b.control) + octet_length('Filename: ' || i.path || E'\n') + octet_length('Size: ' || i.size || E'\n')
                   + octet_length('MD5sum: ') + 32 + 1 + octet_length('SHA256: ') + 64 + 1 + 1
  FROM items i, repositories r
 WHERE i.id = b.item_id AND r.id = b.repo_id AND r.class = 'local';

-- deb_index_sums keeps what the files of an architecture add to the indexes of a suite's component: their number and their bytes, over
-- the rows of deb_coordinates, a file in the trash can included. The index of an architecture lists its own files and those of the
-- architecture all.
CREATE TABLE deb_index_sums (
  repo_id       bigint NOT NULL,
  suite         text COLLATE "C" NOT NULL,
  component     text COLLATE "C" NOT NULL,
  architecture  text COLLATE "C" NOT NULL,
  paragraphs    bigint NOT NULL CHECK (paragraphs >= 0),
  bytes         bigint NOT NULL CHECK (bytes >= 0),
  PRIMARY KEY (repo_id, suite, component, architecture),
  FOREIGN KEY (repo_id, suite) REFERENCES deb_suites (repo_id, suite) ON DELETE CASCADE
);

INSERT INTO deb_index_sums (repo_id, suite, component, architecture, paragraphs, bytes)
SELECT c.repo_id, c.suite, c.component, b.architecture, count(*), sum(b.index_bytes)
  FROM deb_coordinates c
  JOIN deb_binaries b ON b.item_id = c.item_id
 GROUP BY c.repo_id, c.suite, c.component, b.architecture;
