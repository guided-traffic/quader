-- quader:phase expand
--
-- The names groups_from_claim rendered that gave the token no group (ci-federation.md R-CI-024, Q-CI-107): the issuance
-- record lists them beside the frozen bundle, which holds only the groups that count. NULL when the exchange ignored no name;
-- otherwise {"names": [{"name", "reason"}], "count"}: at most 100 names, each cut to 256 bytes, and the count of all of them.
-- The reasons are not_allowed, invalid_name, no_such_group, over_limit and public_issuer.

ALTER TABLE ci_token_issuances ADD COLUMN claim_groups_ignored jsonb;
