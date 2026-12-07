-- quader:phase expand
--
-- Checksum files beside a stored file (storage.md R-STOR-010, the development agent's decision of 2026-12-06 in the storage plan):
-- a read of <file>.sha256, .sha512, .sha1 or .md5 is answered from the digests of the file's blob, and an uploaded one is checked
-- against them. There is no per-repository policy; a declaration that differs is refused with 409 and never stored.
--
-- pending_sidecars: transient, a checksum file uploaded before its file. The commit of the file reads the rows of its path that
-- the same uploader left, in its transaction, refuses the file with 409 when one differs, and deletes them; whichever replica
-- takes the file reads the same rows (INV-18). A row older than storage.sidecars.pending_ttl is removed by the task
-- sidecar-sweep. uploader is the uploader key of the caller (authz.Subject.UploaderKey, the anonymous callers sharing one), so
-- a declaration constrains only its uploader's own upload of the file (Q-STOR-641); at most sidecar.MaxPending rows per
-- uploader and repository. path is the file's canonical path. A restore brings none back: a client uploads its checksum files
-- again with its next deploy.
--
-- repo_id has no foreign key: the rows of a deleted repository expire with the sweep like any other, so the table is no part of what a
-- repository's deletion or the purge of a retired repository has to name (upstream_repository_purge, Q-REPO-376); an id is never
-- given to another repository.
CREATE TABLE pending_sidecars (
    repo_id    bigint      NOT NULL,
    path       text        COLLATE "C" NOT NULL,
    uploader   text        NOT NULL,
    algorithm  text        NOT NULL CHECK (algorithm IN ('sha256', 'sha512', 'sha1', 'md5')),
    digest     bytea       NOT NULL,
    created_at timestamptz NOT NULL DEFAULT now(),
    PRIMARY KEY (repo_id, path, uploader, algorithm),
    CHECK (octet_length(digest) = CASE algorithm WHEN 'sha256' THEN 32 WHEN 'sha512' THEN 64 WHEN 'sha1' THEN 20 ELSE 16 END)
);
-- The bound per uploader and repository counts here; the sweep reads by age.
CREATE INDEX pending_sidecars_uploader ON pending_sidecars (repo_id, uploader);
CREATE INDEX pending_sidecars_created ON pending_sidecars (created_at);

-- No declaration that differs from the content is ever stored any more (R-STOR-002): the flag that recorded one goes.
ALTER TABLE items DROP COLUMN declared_mismatch;
