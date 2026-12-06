-- quader:phase expand
--
-- Time-limited dismissals of vulnerability findings (vulnerability-scanning.md R-VULN-031): a dismissal may end at dismissed_until;
-- NULL is a dismissal without an end. The task vuln-dismissal-expiry returns a finding whose time passed to the status it had before
-- it was dismissed (status_before_dismissal, one of the open statuses; NULL returns it to needs_triage), so a block a triager set
-- returns with it. Both columns go when the finding leaves dismissed, as the dismissal's reason does; a finding resolved while
-- dismissed keeps them for its re-detection. The partial index serves the task's read of the dismissals that ended.
ALTER TABLE vuln_finding
    ADD COLUMN dismissed_until         timestamptz,
    ADD COLUMN status_before_dismissal text CHECK (status_before_dismissal IN ('needs_triage', 'confirmed', 'blocked'));

CREATE INDEX vuln_finding_dismissed_until ON vuln_finding (dismissed_until, id) WHERE status = 'dismissed' AND dismissed_until IS NOT NULL;
