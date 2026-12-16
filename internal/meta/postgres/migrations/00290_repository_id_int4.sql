-- quader:phase expand
--
-- The repository lock of R-ARCH-017 (category 5, cluster.LockRepository) takes a repository's id as its second key, an int4, and no
-- category hashes its key: the identity of repositories.id stops at the largest int4, so every id fits the lock (repositories-and-proxy.md
-- Q-REPO-624). The column stays bigint, as every foreign key that references it is; two thousand million repositories are far beyond
-- what an instance holds.
ALTER TABLE repositories
    ALTER COLUMN id SET MAXVALUE 2147483647;
