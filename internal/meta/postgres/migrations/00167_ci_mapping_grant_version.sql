-- quader:phase expand
--
-- Issued CI tokens follow a narrowing of their mapping (R-CI-013, R-CI-017; the owner's choice of 2026-11-30): every edit of a
-- mapping that is not a pure widening moves its grant_version, and a contribution of a token counts only while the grant index holds
-- its mapping at the version the token carries. A mapping stores its groups by principal ID in grants.groups from now on.
-- Pre-alpha, so no stored value is carried over: a group name left in grants.groups names no group and drops out at the next read.

ALTER TABLE ci_mappings ADD COLUMN grant_version bigint NOT NULL DEFAULT 1 CHECK (grant_version >= 1);
