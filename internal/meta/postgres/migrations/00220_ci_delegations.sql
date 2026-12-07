-- quader:phase expand
--
-- Delegated mapping management (ci-federation.md R-CI-023, Q-CI-94 to Q-CI-96): a system administrator delegates the mappings of
-- some CI repositories or tenants of one issuer to a user or a group, bounded by the repositories the delegate may grant on, the
-- actions and a lifetime. The delegate manages the mappings of the tier 'delegation:<id>' through the issuer's mapping routes.
--
-- ci_mappings.delegation_id gets the foreign key 00026 left out: a delegation with mappings cannot be deleted by a statement (the
-- service deletes its mappings first, each with its event and the revocation of its tokens); the issuer's cascade deletes the
-- mappings through the service before the issuer row, whose delete then removes its delegations. The tier and the column agree.
--
-- A delegated mapping's principal is '<issuer>/delegation:<id>/<mapping>' (Q-CI-94): the segment is no project key, so the name
-- never meets a project's mapping, and the check of a principal's name learns it. It admits every name the check of 00080
-- admitted. Replacing it is a drop, which the phase rules of R-HA-018 would hold for a contract step; they are off until the
-- first stable release (Q-ARCH-340), and the step is an expand step as 00080 is.

CREATE TABLE ci_delegations (
    id                     uuid        PRIMARY KEY,
    issuer_id              uuid        NOT NULL REFERENCES ci_issuers (id) ON DELETE CASCADE,
    principal_kind         text        NOT NULL CHECK (principal_kind IN ('user', 'group')),
    -- The delegate; NULL once the user or group was deleted: the delegation and its mappings stay, and nobody manages them until
    -- an administrator names a delegate again or deletes the delegation.
    principal_id           uuid        REFERENCES principal (id) ON DELETE SET NULL,
    allowed_repository_ids text[]      NOT NULL DEFAULT '{}',
    allowed_tenant_ids     text[]      NOT NULL DEFAULT '{}',
    allowed_repositories   text[]      NOT NULL,
    allowed_actions        text[]      NOT NULL,
    max_ttl                interval    CHECK (max_ttl > interval '0 seconds'),
    description            text        NOT NULL DEFAULT '' CHECK (char_length(description) <= 1024),
    version                bigint      NOT NULL DEFAULT 1,
    created_by             text        NOT NULL,
    created_at             timestamptz NOT NULL DEFAULT now(),
    updated_at             timestamptz NOT NULL DEFAULT now(),
    CHECK (cardinality(allowed_repository_ids) + cardinality(allowed_tenant_ids) >= 1),
    CHECK (cardinality(allowed_repositories) >= 1 AND cardinality(allowed_actions) >= 1),
    CHECK (allowed_actions <@ ARRAY['read', 'annotate', 'deploy', 'overwrite', 'delete']::text[])
);
CREATE INDEX ci_delegations_issuer ON ci_delegations (issuer_id);
CREATE INDEX ci_delegations_principal ON ci_delegations (principal_id);

ALTER TABLE ci_mappings
    ADD CONSTRAINT ci_mappings_delegation_fk FOREIGN KEY (delegation_id) REFERENCES ci_delegations (id) ON DELETE RESTRICT,
    ADD CONSTRAINT ci_mappings_delegation_tier CHECK (
        (tier LIKE 'delegation:%') = (delegation_id IS NOT NULL)
        AND (delegation_id IS NULL OR tier = 'delegation:' || delegation_id::text));
CREATE INDEX ci_mappings_delegation ON ci_mappings (delegation_id) WHERE delegation_id IS NOT NULL;

ALTER TABLE principal
    DROP CONSTRAINT principal_check,
    ADD CONSTRAINT principal_check CHECK (CASE kind
        WHEN 'user'            THEN name ~ '^[a-z0-9][a-z0-9._@+-]{0,127}$' AND name NOT IN ('anonymous', 'authenticated', 'system', 'me')
        WHEN 'group'           THEN name ~ '^[a-z0-9][a-z0-9._-]{0,127}$'
        WHEN 'service_account' THEN name ~ '^((?=[a-z0-9-]{2,32}/)[a-z][a-z0-9]*(?:-+[a-z0-9]+)*/((?=[a-z0-9._-]{2,64}/)[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*/)?)?[a-z0-9][a-z0-9-]{1,62}$'
        WHEN 'anonymous'       THEN name = 'anonymous'
        WHEN 'ci_mapping'      THEN name ~ '^[a-z0-9][a-z0-9._-]{1,63}/(((?=[a-z0-9-]{2,32}/)[a-z][a-z0-9]*(?:-+[a-z0-9]+)*|delegation:[0-9a-f-]{36})/)?[a-z0-9][a-z0-9._-]{1,63}$'
    END);
