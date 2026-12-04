-- quader:phase expand
--
-- Whether projects may use a CI issuer (ci-federation.md R-CI-035, Q-CI-74, Q-CI-79): an administrator's approval per issuer, off
-- by default. Only an available, enabled issuer is offered to a project's Owner and accepts a project-tier mapping; while it is not
-- available its project-tier mappings stay stored and contribute nothing (suspended), and switching it on again restores them. An
-- issuer that exists before this step is not available until an administrator or the values file says so.
ALTER TABLE ci_issuers
    ADD COLUMN available_to_projects boolean NOT NULL DEFAULT false;
