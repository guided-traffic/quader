-- quader:phase expand
--
-- What a directory of a local apk repository lists is held to the bounds of Quader's own readers (formats/alpine.md R-APK-009,
-- Q-APK-1590). Pre-alpha, no data path (Q-ARCH-340): a package an earlier release stored counts with the lengths of its columns, less than
-- its entries take, since their size was not recorded.
--
-- apk_packages keeps what a package takes of its directory's two indexes (rows.Entries): the bytes of its entry in each and what reading
-- each builds beside them. A v3 package has no entry in the v2 index, a package a remote fetched none in any index Quader builds: 0.
ALTER TABLE apk_packages
    ADD COLUMN v2_bytes   bigint NOT NULL DEFAULT 0 CHECK (v2_bytes >= 0),
    ADD COLUMN v2_decoded bigint NOT NULL DEFAULT 0 CHECK (v2_decoded >= 0),
    ADD COLUMN v3_bytes   bigint NOT NULL DEFAULT 0 CHECK (v3_bytes >= 0),
    ADD COLUMN v3_decoded bigint NOT NULL DEFAULT 0 CHECK (v3_decoded >= 0);

UPDATE apk_packages p
   SET v2_bytes = CASE WHEN p.format = 'v2' THEN s.bytes ELSE 0 END, v2_decoded = CASE WHEN p.format = 'v2' THEN s.bytes ELSE 0 END,
       v3_bytes = s.bytes
  FROM (SELECT a.item_id, octet_length(a.name) + octet_length(a.version) + octet_length(a.package_arch) + octet_length(a.description)
               + octet_length(a.url) + octet_length(a.license) + octet_length(a.origin) + octet_length(a.maintainer)
               + octet_length(array_to_string(a.depends || a.provides || a.install_if, ' ')) AS bytes
          FROM apk_packages a JOIN repositories r ON r.id = a.repo_id
         WHERE r.class = 'local') s
 WHERE s.item_id = p.item_id;

-- The recount of a directory that packages left reads the index alone.
DROP INDEX apk_packages_dir;
CREATE INDEX apk_packages_dir ON apk_packages (repo_id, dir) INCLUDE (v2_bytes, v2_decoded, v3_bytes, v3_decoded) WHERE state = 'live';

-- apk_index_dirs keeps the number of the directory's live packages and the sums of theirs, written in the pre-commit step that raises
-- change_seq. A backup restores the sums as they are.
ALTER TABLE apk_index_dirs
    ADD COLUMN packages   bigint NOT NULL DEFAULT 0 CHECK (packages >= 0),
    ADD COLUMN v2_bytes   bigint NOT NULL DEFAULT 0 CHECK (v2_bytes >= 0),
    ADD COLUMN v2_decoded bigint NOT NULL DEFAULT 0 CHECK (v2_decoded >= 0),
    ADD COLUMN v3_bytes   bigint NOT NULL DEFAULT 0 CHECK (v3_bytes >= 0),
    ADD COLUMN v3_decoded bigint NOT NULL DEFAULT 0 CHECK (v3_decoded >= 0);

UPDATE apk_index_dirs d
   SET packages = s.packages, v2_bytes = s.v2_bytes, v2_decoded = s.v2_decoded, v3_bytes = s.v3_bytes, v3_decoded = s.v3_decoded
  FROM (SELECT p.repo_id, p.dir, count(*) AS packages, sum(p.v2_bytes) AS v2_bytes, sum(p.v2_decoded) AS v2_decoded,
               sum(p.v3_bytes) AS v3_bytes, sum(p.v3_decoded) AS v3_decoded
          FROM apk_packages p WHERE p.state = 'live' GROUP BY p.repo_id, p.dir) s
 WHERE d.repo_id = s.repo_id AND d.dir = s.dir;
