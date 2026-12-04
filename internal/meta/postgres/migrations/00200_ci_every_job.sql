-- The every-job mapping of a CI issuer (ci-federation.md R-CI-039, Q-CI-87, the owner's "weiter gefasste Freigaben" of
-- 2026-12-04): a tier 'every-job' beside 'system', 'delegation:<id>' and 'project:<key>', holding at most one mapping per
-- issuer, named 'every-job', whose condition {"everyJob": true} matches every job of the issuer. Tiers combine by union
-- (R-CI-009), so it shadows no system mapping. That it reads only and exists only on an issuer that is not public are save
-- rules of the service (claims.Check); the schema holds the shape: the tier, its one name, one per issuer.

ALTER TABLE ci_mappings
    DROP CONSTRAINT ci_mappings_tier_check,
    ADD CONSTRAINT ci_mappings_tier_check CHECK (
        tier = 'system' OR tier = 'every-job' OR tier ~ '^delegation:[0-9a-f-]{36}$'
        OR (tier ~ '^project:[a-z][a-z0-9]*(?:-+[a-z0-9]+)*$' AND char_length(tier) BETWEEN 10 AND 40));

ALTER TABLE ci_mappings ADD CONSTRAINT ci_mappings_every_job_name CHECK (tier <> 'every-job' OR name = 'every-job');

CREATE UNIQUE INDEX ci_mappings_every_job ON ci_mappings (issuer_id) WHERE tier = 'every-job';
