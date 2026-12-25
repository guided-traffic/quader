-- quader:phase expand
--
-- What a root of a local rpm repository lists is held to the bounds of Quader's own readers (formats/rpm.md R-RPM-009, Q-RPM-4250).
-- Pre-alpha, no data path (Q-ARCH-340): a package an earlier release stored counts with the size of its frames, since the size of its
-- entries was not recorded.
--
-- rpm_packages keeps the size of each entry, uncompressed, as counted when it was written, and what a reader keeps of the package's row
-- of primary (repodata.Sizes).
ALTER TABLE rpm_packages
    ADD COLUMN primary_bytes   bigint NOT NULL DEFAULT 0,
    ADD COLUMN filelists_bytes bigint NOT NULL DEFAULT 0,
    ADD COLUMN other_bytes     bigint NOT NULL DEFAULT 0,
    ADD COLUMN kept_bytes      bigint NOT NULL DEFAULT 0;

-- kept_bytes is PackageRow.KeptBytes or up to three bytes more: 256 for the row, "sha256" and its 64 digits, the name, the architecture,
-- the epoch, the version and the release, and the location, which is the path below the root.
UPDATE rpm_packages
   SET primary_bytes = octet_length(primary_xml), filelists_bytes = octet_length(filelists_xml), other_bytes = octet_length(other_xml),
       kept_bytes = 326 + octet_length(name) + octet_length(arch) + octet_length(evr) + octet_length(path) - octet_length(root);

ALTER TABLE rpm_packages
    ALTER COLUMN primary_bytes DROP DEFAULT, ALTER COLUMN filelists_bytes DROP DEFAULT,
    ALTER COLUMN other_bytes DROP DEFAULT, ALTER COLUMN kept_bytes DROP DEFAULT,
    ADD CONSTRAINT rpm_packages_primary_bytes_check CHECK (primary_bytes > 0),
    ADD CONSTRAINT rpm_packages_filelists_bytes_check CHECK (filelists_bytes > 0),
    ADD CONSTRAINT rpm_packages_other_bytes_check CHECK (other_bytes > 0),
    ADD CONSTRAINT rpm_packages_kept_bytes_check CHECK (kept_bytes > 0);

-- rpm_roots keeps the sums over the root's live rows: their number, their sizes and the sizes of their frames. A virtual repository's
-- roots, rows of this table too (00306), have no package rows and keep zeros. A backup restores the sums as they are: its load runs with
-- the triggers off.
ALTER TABLE rpm_roots
    ADD COLUMN packages              bigint NOT NULL DEFAULT 0 CHECK (packages >= 0),
    ADD COLUMN primary_bytes         bigint NOT NULL DEFAULT 0 CHECK (primary_bytes >= 0),
    ADD COLUMN filelists_bytes       bigint NOT NULL DEFAULT 0 CHECK (filelists_bytes >= 0),
    ADD COLUMN other_bytes           bigint NOT NULL DEFAULT 0 CHECK (other_bytes >= 0),
    ADD COLUMN kept_bytes            bigint NOT NULL DEFAULT 0 CHECK (kept_bytes >= 0),
    ADD COLUMN primary_frame_bytes   bigint NOT NULL DEFAULT 0 CHECK (primary_frame_bytes >= 0),
    ADD COLUMN filelists_frame_bytes bigint NOT NULL DEFAULT 0 CHECK (filelists_frame_bytes >= 0),
    ADD COLUMN other_frame_bytes     bigint NOT NULL DEFAULT 0 CHECK (other_frame_bytes >= 0);

UPDATE rpm_roots r
   SET packages = s.packages, primary_bytes = s.primary_bytes, filelists_bytes = s.filelists_bytes, other_bytes = s.other_bytes,
       kept_bytes = s.kept_bytes, primary_frame_bytes = s.primary_frame_bytes, filelists_frame_bytes = s.filelists_frame_bytes,
       other_frame_bytes = s.other_frame_bytes
  FROM (SELECT p.repo_id, p.root, count(*) AS packages, sum(p.primary_bytes) AS primary_bytes, sum(p.filelists_bytes) AS filelists_bytes,
               sum(p.other_bytes) AS other_bytes, sum(p.kept_bytes) AS kept_bytes, sum(octet_length(p.primary_xml)) AS primary_frame_bytes,
               sum(octet_length(p.filelists_xml)) AS filelists_frame_bytes, sum(octet_length(p.other_xml)) AS other_frame_bytes
          FROM rpm_packages p WHERE p.state = 'live' GROUP BY p.repo_id, p.root) s
 WHERE r.repo_id = s.repo_id AND r.root = s.root;

-- The three triggers that raise change_seq keep the sums in the same write of the root's row, whose lock makes them exact under every
-- concurrent writer. octet_length of a stored frame reads its length, not the frame.
CREATE OR REPLACE FUNCTION rpm_roots_mark_insert() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    INSERT INTO rpm_roots (repo_id, root, packages, primary_bytes, filelists_bytes, other_bytes, kept_bytes, primary_frame_bytes,
                           filelists_frame_bytes, other_frame_bytes)
    SELECT n.repo_id, n.root, count(*), sum(n.primary_bytes), sum(n.filelists_bytes), sum(n.other_bytes), sum(n.kept_bytes),
           sum(octet_length(n.primary_xml)), sum(octet_length(n.filelists_xml)), sum(octet_length(n.other_xml))
      FROM new_rows n WHERE n.state = 'live' GROUP BY n.repo_id, n.root
    ON CONFLICT (repo_id, root) DO UPDATE
       SET change_seq = rpm_roots.change_seq + 1, dirty_since = COALESCE(rpm_roots.dirty_since, now()),
           packages = rpm_roots.packages + EXCLUDED.packages,
           primary_bytes = rpm_roots.primary_bytes + EXCLUDED.primary_bytes,
           filelists_bytes = rpm_roots.filelists_bytes + EXCLUDED.filelists_bytes,
           other_bytes = rpm_roots.other_bytes + EXCLUDED.other_bytes,
           kept_bytes = rpm_roots.kept_bytes + EXCLUDED.kept_bytes,
           primary_frame_bytes = rpm_roots.primary_frame_bytes + EXCLUDED.primary_frame_bytes,
           filelists_frame_bytes = rpm_roots.filelists_frame_bytes + EXCLUDED.filelists_frame_bytes,
           other_frame_bytes = rpm_roots.other_frame_bytes + EXCLUDED.other_frame_bytes;
    RETURN NULL;
END $$;

-- An update takes the live rows as they were out of their roots and puts the live rows as they are into theirs. The roots that have a row
-- are updated first and only the others inserted: PostgreSQL checks the row an INSERT proposes before it looks for the conflict, and what
-- leaves a root is a negative sum. A root another transaction inserts meanwhile takes the sums at the conflict.
CREATE OR REPLACE FUNCTION rpm_roots_mark_update() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    WITH change AS (
        SELECT o.repo_id, o.root, n.state <> o.state OR n.root <> o.root AS moved, -1 AS sign, o.primary_bytes, o.filelists_bytes,
               o.other_bytes, o.kept_bytes, octet_length(o.primary_xml) AS primary_frame, octet_length(o.filelists_xml) AS filelists_frame,
               octet_length(o.other_xml) AS other_frame
          FROM old_rows o JOIN new_rows n USING (item_id) WHERE o.state = 'live'
        UNION ALL
        SELECT n.repo_id, n.root, n.state <> o.state OR n.root <> o.root, 1, n.primary_bytes, n.filelists_bytes,
               n.other_bytes, n.kept_bytes, octet_length(n.primary_xml), octet_length(n.filelists_xml), octet_length(n.other_xml)
          FROM old_rows o JOIN new_rows n USING (item_id) WHERE n.state = 'live'
    ), delta AS (
        SELECT repo_id, root, bool_or(moved) AS moved, sum(sign) AS packages, sum(sign * primary_bytes) AS primary_bytes,
               sum(sign * filelists_bytes) AS filelists_bytes, sum(sign * other_bytes) AS other_bytes, sum(sign * kept_bytes) AS kept_bytes,
               sum(sign * primary_frame) AS primary_frame_bytes, sum(sign * filelists_frame) AS filelists_frame_bytes,
               sum(sign * other_frame) AS other_frame_bytes
          FROM change GROUP BY repo_id, root
    ), known AS (
        UPDATE rpm_roots r
           SET change_seq = r.change_seq + CASE WHEN d.moved THEN 1 ELSE 0 END,
               dirty_since = CASE WHEN d.moved THEN COALESCE(r.dirty_since, now()) ELSE r.dirty_since END,
               packages = r.packages + d.packages, primary_bytes = r.primary_bytes + d.primary_bytes,
               filelists_bytes = r.filelists_bytes + d.filelists_bytes, other_bytes = r.other_bytes + d.other_bytes,
               kept_bytes = r.kept_bytes + d.kept_bytes, primary_frame_bytes = r.primary_frame_bytes + d.primary_frame_bytes,
               filelists_frame_bytes = r.filelists_frame_bytes + d.filelists_frame_bytes,
               other_frame_bytes = r.other_frame_bytes + d.other_frame_bytes
          FROM delta d WHERE r.repo_id = d.repo_id AND r.root = d.root
        RETURNING r.repo_id, r.root
    )
    INSERT INTO rpm_roots (repo_id, root, packages, primary_bytes, filelists_bytes, other_bytes, kept_bytes, primary_frame_bytes,
                           filelists_frame_bytes, other_frame_bytes)
    SELECT d.repo_id, d.root, d.packages, d.primary_bytes, d.filelists_bytes, d.other_bytes, d.kept_bytes, d.primary_frame_bytes,
           d.filelists_frame_bytes, d.other_frame_bytes
      FROM delta d WHERE NOT EXISTS (SELECT FROM known k WHERE k.repo_id = d.repo_id AND k.root = d.root)
    ON CONFLICT (repo_id, root) DO UPDATE
       SET change_seq = rpm_roots.change_seq + 1, dirty_since = COALESCE(rpm_roots.dirty_since, now()),
           packages = rpm_roots.packages + EXCLUDED.packages,
           primary_bytes = rpm_roots.primary_bytes + EXCLUDED.primary_bytes,
           filelists_bytes = rpm_roots.filelists_bytes + EXCLUDED.filelists_bytes,
           other_bytes = rpm_roots.other_bytes + EXCLUDED.other_bytes,
           kept_bytes = rpm_roots.kept_bytes + EXCLUDED.kept_bytes,
           primary_frame_bytes = rpm_roots.primary_frame_bytes + EXCLUDED.primary_frame_bytes,
           filelists_frame_bytes = rpm_roots.filelists_frame_bytes + EXCLUDED.filelists_frame_bytes,
           other_frame_bytes = rpm_roots.other_frame_bytes + EXCLUDED.other_frame_bytes;
    RETURN NULL;
END $$;

-- A removal raises the root it leaves and creates none: the deletion of a repository removes its items before its row.
CREATE OR REPLACE FUNCTION rpm_roots_mark_delete() RETURNS trigger LANGUAGE plpgsql AS $$
BEGIN
    UPDATE rpm_roots r
       SET change_seq = r.change_seq + 1, dirty_since = COALESCE(r.dirty_since, now()),
           packages = r.packages - d.packages, primary_bytes = r.primary_bytes - d.primary_bytes,
           filelists_bytes = r.filelists_bytes - d.filelists_bytes, other_bytes = r.other_bytes - d.other_bytes,
           kept_bytes = r.kept_bytes - d.kept_bytes, primary_frame_bytes = r.primary_frame_bytes - d.primary_frame_bytes,
           filelists_frame_bytes = r.filelists_frame_bytes - d.filelists_frame_bytes,
           other_frame_bytes = r.other_frame_bytes - d.other_frame_bytes
      FROM (SELECT o.repo_id, o.root, count(*) AS packages, sum(o.primary_bytes) AS primary_bytes,
                   sum(o.filelists_bytes) AS filelists_bytes, sum(o.other_bytes) AS other_bytes, sum(o.kept_bytes) AS kept_bytes,
                   sum(octet_length(o.primary_xml)) AS primary_frame_bytes, sum(octet_length(o.filelists_xml)) AS filelists_frame_bytes,
                   sum(octet_length(o.other_xml)) AS other_frame_bytes
              FROM old_rows o WHERE o.state = 'live' GROUP BY o.repo_id, o.root) d
     WHERE r.repo_id = d.repo_id AND r.root = d.root;
    RETURN NULL;
END $$;
