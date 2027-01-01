-- quader:phase expand
--
-- The repository of a CI identity has one bound wherever a row names it (ci-federation.md R-CI-004, storage.md Q-STOR-207270): the
-- 1,024 bytes of the claim the exchange takes. Both checks count bytes, and every row they held passes.
ALTER TABLE package_owner
    DROP CONSTRAINT package_owner_ci_repository_id_check,
    ADD CONSTRAINT package_owner_ci_repository_id_check CHECK (octet_length(ci_repository_id) <= 1024);
ALTER TABLE namespace_claim_owners
    DROP CONSTRAINT namespace_claim_owners_ci_repository_id_check,
    ADD CONSTRAINT namespace_claim_owners_ci_repository_id_check CHECK (octet_length(ci_repository_id) <= 1024);
