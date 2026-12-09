-- No fork pipeline gets a token (ci-federation.md R-CI-012, Q-CI-9 as the owner decided it on 2026-12-09): the exchange refuses
-- a fork's token before any mapping is evaluated, so no mapping has an opt-in and no issuance records a cross-project token.
-- Pre-alpha, no data path (Q-ARCH-340): the column goes, and the option leaves every stored mapping's options.

ALTER TABLE ci_token_issuances DROP COLUMN cross_project;
UPDATE ci_mappings SET options = options - 'crossProjectSource' WHERE options ? 'crossProjectSource';
