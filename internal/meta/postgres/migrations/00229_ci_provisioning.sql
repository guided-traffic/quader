-- quader:phase expand
--
-- The provisioning choices (ci-federation.md R-CI-040, Q-CI-120 to Q-CI-124): an administrator chooses the pipelines that may
-- provision the installation. A choice is a mapping of the tier 'provisioning', named per issuer, whose principal is
-- '<issuer>/provisioning:<name>'. What it administers is options.provisioning (Q-CI-127): kept in the mapping's options, the audit
-- record and the journal replay of a mapping carry it as they carry every other option, and the check below keeps it in the tier.
--
-- audit_event.actor_ci is the job of a CI token's event (authorization.md Q-AUTHZ-447, Q-AUTHZ-449): the issuer, the repository,
-- the ref, the environment, the pipeline and job IDs and the triggering user's login, as the token's frozen bundle names them; NULL
-- for every other actor. Replacing the checks is a drop, which the phase rules of R-HA-018 would hold for a contract step; they are
-- off until the first stable release (Q-ARCH-340), and the step is an expand step as 00200 and 00220 are.

ALTER TABLE ci_mappings
    DROP CONSTRAINT ci_mappings_tier_check,
    ADD CONSTRAINT ci_mappings_tier_check CHECK (
        tier = 'system' OR tier = 'every-job' OR tier = 'provisioning' OR tier ~ '^delegation:[0-9a-f-]{36}$'
        OR (tier ~ '^project:[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$' AND char_length(tier) BETWEEN 10 AND 40)),
    ADD CONSTRAINT ci_mappings_provisioning_options CHECK (
        (tier = 'provisioning') = COALESCE(jsonb_typeof(options -> 'provisioning') = 'object', false));

ALTER TABLE principal
    DROP CONSTRAINT principal_check,
    ADD CONSTRAINT principal_check CHECK (CASE kind
        WHEN 'user'            THEN name ~ '^[a-z0-9][a-z0-9._@+-]{0,127}$' AND name NOT IN ('anonymous', 'authenticated', 'system', 'me')
        WHEN 'group'           THEN name ~ '^[a-z0-9][a-z0-9._-]{0,127}$'
        WHEN 'service_account' THEN name ~ '^((?=[a-z0-9-]{2,32}/)[a-z][a-z0-9]*(?:-+[a-z0-9]+)*/((?=[a-z0-9._-]{2,64}/)[a-z0-9]+(?:(?:[._]|__|-+)[a-z0-9]+)*/)?)?[a-z0-9][a-z0-9-]{1,62}$'
        WHEN 'anonymous'       THEN name = 'anonymous'
        WHEN 'ci_mapping'      THEN name ~ '^[a-z0-9][a-z0-9._-]{1,63}/((((?=[a-z0-9-]{2,32}/)[a-z][a-z0-9]*(?:-+[a-z0-9]+)*|delegation:[0-9a-f-]{36})/)?|provisioning:)[a-z0-9][a-z0-9._-]{1,63}$'
    END);

ALTER TABLE audit_event ADD COLUMN actor_ci jsonb CHECK (actor_ci IS NULL OR jsonb_typeof(actor_ci) = 'object');
