-- quader:phase expand
--
-- Name reservations (authorization.md R-AUTHZ-018 rule 1, repositories-and-proxy.md R-REPO-023; the owner's #32-D1 of 2026-12-06,
-- "Option A"): a manual namespace claim of a local repository may name owners. Then only they, or a holder of manage or
-- content:bypass, publish a new name under its pattern, and the name is claimed for them (package_owner.reason 'reserved').
--
--   - namespace_claims.reserved: the claim is a reservation. A column of its own and not "has owner rows", because a reservation
--     whose last owner was deleted stays closed (R-AUTHZ-018 rule 6, R-AUTHZ-031): only manage or content:bypass then start a name.
--   - namespace_claim_owners: the owners of a reservation, the owner identities of R-AUTHZ-018's table, as package_owner holds them
--     (a principal, or the repository of a CI issuer). They go with their claim, their principal and their issuer.
--   - package_owner.reason gains 'reserved': the owners a publish under a reservation records.
ALTER TABLE namespace_claims ADD COLUMN reserved boolean NOT NULL DEFAULT false;
ALTER TABLE namespace_claims ADD CONSTRAINT namespace_claims_reserved_manual CHECK (NOT reserved OR source = 'manual');
CREATE INDEX namespace_claims_reserved ON namespace_claims (repo_id) WHERE reserved;

CREATE TABLE namespace_claim_owners (
    id               uuid        PRIMARY KEY,                                   -- UUIDv7 from the application
    repo_id          bigint      NOT NULL,
    pattern          text        NOT NULL,
    owner_kind       text        NOT NULL CHECK (owner_kind IN ('principal', 'ci_repository')),
    principal_id     uuid        NULL REFERENCES principal (id) ON DELETE CASCADE,  -- user, group, service account, CI mapping
    ci_issuer_id     uuid        NULL REFERENCES ci_issuers (id) ON DELETE CASCADE, -- ci_repository only
    ci_repository_id text        NULL CHECK (length(ci_repository_id) <= 256),      -- ci_repository only (R-CI-031)
    display          text        NOT NULL,
    added_by         uuid        NULL REFERENCES principal (id) ON DELETE SET NULL,
    added_at         timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (repo_id, pattern) REFERENCES namespace_claims (repo_id, pattern) ON DELETE CASCADE,
    CONSTRAINT namespace_claim_owners_principal CHECK ((owner_kind = 'principal') = (principal_id IS NOT NULL)),
    CONSTRAINT namespace_claim_owners_ci_repository CHECK (
        (owner_kind = 'ci_repository') = (ci_issuer_id IS NOT NULL AND ci_repository_id IS NOT NULL))
);
CREATE UNIQUE INDEX namespace_claim_owners_unique ON namespace_claim_owners
    (repo_id, pattern, coalesce(principal_id::text, ci_issuer_id::text || ':' || ci_repository_id));
CREATE INDEX namespace_claim_owners_principal ON namespace_claim_owners (principal_id) WHERE principal_id IS NOT NULL;
CREATE INDEX namespace_claim_owners_ci_issuer ON namespace_claim_owners (ci_issuer_id) WHERE ci_issuer_id IS NOT NULL;
CREATE INDEX namespace_claim_owners_added_by ON namespace_claim_owners (added_by) WHERE added_by IS NOT NULL;
CREATE TRIGGER a_not_anonymous BEFORE INSERT OR UPDATE OF principal_id ON namespace_claim_owners
    FOR EACH ROW EXECUTE FUNCTION principal_not_anonymous();

-- The CHECK of 00015, declared inline there, carries the generated name of a column check.
ALTER TABLE package_owner DROP CONSTRAINT package_owner_reason_check;
ALTER TABLE package_owner ADD CONSTRAINT package_owner_reason_check
    CHECK (reason IN ('first-publish', 'added', 'pre-assigned', 'reserved'));
