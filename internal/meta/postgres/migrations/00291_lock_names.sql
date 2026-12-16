-- quader:phase expand
--
-- The identities of the advisory locks of R-ARCH-017 whose subject is a name within a repository: a Debian remote's release directory
-- (category 7, cluster.LockDebRemoteDirectory) and the fold of a Go module path (category 8, cluster.LockGoModuleFold). Such a lock's
-- second key is the id of the name's row here, which its first lock inserts, so no category hashes a name into its key and the lock
-- diagnostics name the lock (architecture.md R-ARCH-017, R-OPS-026). A row is an identity and nothing else: it stays when what it names
-- is gone and goes with its repository; transient, a restore starts empty and the next lock inserts the row again. The identity stops at
-- the largest int4, which the second key is; two thousand million names are far beyond what an instance locks. A name is at most 2 KiB,
-- below the largest key the unique index takes: a module path is at most 512 bytes (R-GO-003), and a release directory a little longer
-- could not be stored either, since deb_remote_releases keys its rows by the directory.
CREATE TABLE lock_names (
    id       integer GENERATED ALWAYS AS IDENTITY (MAXVALUE 2147483647) PRIMARY KEY,
    category integer NOT NULL CHECK (category IN (7, 8)),
    repo_id  bigint  NOT NULL REFERENCES repositories (id) ON DELETE CASCADE,
    name     text    COLLATE "C" NOT NULL CHECK (octet_length(name) <= 2048),
    UNIQUE (repo_id, category, name)
);
