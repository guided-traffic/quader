-- quader:phase expand
--
-- The second counter of a repository's row (repositories-and-proxy.md R-REPO-011, Q-REPO-45790): config_version rises with every stored
-- change and is the ETag; serving_version rises with every one that can alter what the repository serves, which is every change but one of
-- its description and its administrator's notes alone. A built index names its state by it. It is registered with
-- meta.RegisterRevisionColumn: a restore raises it, so that no stored build is taken for current after one (R-BAK-022).
ALTER TABLE repositories ADD COLUMN serving_version bigint NOT NULL DEFAULT 1 CHECK (serving_version >= 1);
