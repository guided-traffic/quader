-- CI issuers of every provider (ci-federation.md R-CI-031 to R-CI-034, the owner's D1 to D4 of 2026-12-04). Pre-alpha, no data
-- migration (Q-ARCH-340): rows keep their values under the new names.
--
--   - ci_issuers: the kind bitbucket beside gitlab, github and generic. A generic issuer records the recipe it was made from and
--     the claims of its protection, repository, ref and environment roles, each a claim path (text[], one member for a top-level
--     claim); the profile of a named kind fixes them, so they are null there. tolerated_audiences are the audiences that may stand
--     beside Quader's own in aud (Bitbucket's workspace audience). job_token_fallback goes with R-CI-022's withdrawal (Q-CI-71).
--   - ci_mappings.subject_kinds goes: only ID tokens exist.
--   - ci_token_issuances: the issuance record stores the normalised identity (R-CI-020): the GitLab-shaped columns take the names of
--     the roles, workflow is added, subject_kind goes, and the repository may be absent (a Kubernetes or Entra token names none but
--     its owner identity). The two indexes on the renamed columns are rebuilt under their new names.
--   - package_owner: a CI owner is a repository of an issuer (R-CI-015, R-AUTHZ-018): owner_kind ci_repository, ci_repository_id.

ALTER TABLE ci_issuers DROP CONSTRAINT ci_issuers_kind_check;
ALTER TABLE ci_issuers ADD CONSTRAINT ci_issuers_kind_check CHECK (kind IN ('gitlab', 'github', 'bitbucket', 'generic'));
ALTER TABLE ci_issuers DROP COLUMN job_token_fallback;
ALTER TABLE ci_issuers ADD COLUMN recipe text CHECK (recipe ~ '^[a-z][a-z0-9-]{1,31}$');
ALTER TABLE ci_issuers ADD COLUMN protection_claim text[] CHECK (cardinality(protection_claim) <= 16);
ALTER TABLE ci_issuers ADD COLUMN repository_claim text[] CHECK (cardinality(repository_claim) <= 16);
ALTER TABLE ci_issuers ADD COLUMN ref_claim text[] CHECK (cardinality(ref_claim) <= 16);
ALTER TABLE ci_issuers ADD COLUMN environment_claim text[] CHECK (cardinality(environment_claim) <= 16);
ALTER TABLE ci_issuers ADD COLUMN tolerated_audiences text[] NOT NULL DEFAULT '{}';
ALTER TABLE ci_issuers ADD CONSTRAINT ci_issuers_generic_roles CHECK (
    kind = 'generic' OR (recipe IS NULL AND protection_claim IS NULL AND repository_claim IS NULL AND ref_claim IS NULL
                         AND environment_claim IS NULL));

ALTER TABLE ci_mappings DROP COLUMN subject_kinds;

DROP INDEX ci_issuances_project;
DROP INDEX ci_issuances_job;
ALTER TABLE ci_token_issuances DROP COLUMN subject_kind;
ALTER TABLE ci_token_issuances RENAME COLUMN project_id TO repository_id;
ALTER TABLE ci_token_issuances ALTER COLUMN repository_id DROP NOT NULL;
ALTER TABLE ci_token_issuances ALTER COLUMN job_id DROP NOT NULL;
ALTER TABLE ci_token_issuances RENAME COLUMN project_path TO repository_path;
ALTER TABLE ci_token_issuances RENAME COLUMN namespace_id TO tenant_id;
ALTER TABLE ci_token_issuances RENAME COLUMN pipeline_id TO run_id;
ALTER TABLE ci_token_issuances RENAME COLUMN pipeline_source TO event;
ALTER TABLE ci_token_issuances RENAME COLUMN user_id TO actor_id;
ALTER TABLE ci_token_issuances RENAME COLUMN user_login TO actor_login;
ALTER TABLE ci_token_issuances ADD COLUMN workflow text;
CREATE INDEX ci_issuances_repository ON ci_token_issuances (issuer_id, repository_id, issued_at DESC);
CREATE INDEX ci_issuances_job ON ci_token_issuances (issuer_id, job_id);

DROP INDEX package_owner_unique;
ALTER TABLE package_owner DROP CONSTRAINT package_owner_check1;
ALTER TABLE package_owner DROP CONSTRAINT package_owner_ci_project_id_check;
ALTER TABLE package_owner DROP CONSTRAINT package_owner_owner_kind_check;
UPDATE package_owner SET owner_kind = 'ci_repository' WHERE owner_kind = 'ci_project';
ALTER TABLE package_owner RENAME COLUMN ci_project_id TO ci_repository_id;
ALTER TABLE package_owner ADD CONSTRAINT package_owner_ci_repository_id_check CHECK (length(ci_repository_id) <= 256);
ALTER TABLE package_owner ADD CONSTRAINT package_owner_owner_kind_check CHECK (owner_kind IN ('principal', 'ci_repository'));
ALTER TABLE package_owner ADD CONSTRAINT package_owner_ci_repository CHECK (
    (owner_kind = 'ci_repository') = (ci_issuer_id IS NOT NULL AND ci_repository_id IS NOT NULL));
CREATE UNIQUE INDEX package_owner_unique ON package_owner
    (domain, format, package_name, coalesce(principal_id::text, ci_issuer_id::text || ':' || ci_repository_id));
