-- quader:phase expand
--
-- A project's provisioning choices (ci-federation.md R-CI-041, Q-CI-141 to Q-CI-143): an Owner chooses a pipeline that
-- administers the project. A choice is a mapping of the tier 'project:<key>' whose options.provisioning names exactly that
-- project; its principal is the project mapping's '<issuer>/<key>/<name>'. The check keeps a choice of the installation in the
-- tier 'provisioning' and lets a project's mapping carry options.provisioning only as its own project; the key never changes
-- (00019's trigger), so a stored choice keeps naming its project. Replacing the check is a drop, an expand step as 00229 is
-- (Q-ARCH-340).

ALTER TABLE ci_mappings
    DROP CONSTRAINT ci_mappings_provisioning_options,
    ADD CONSTRAINT ci_mappings_provisioning_options CHECK (CASE
        WHEN tier = 'provisioning' THEN COALESCE(jsonb_typeof(options -> 'provisioning') = 'object', false)
        WHEN tier LIKE 'project:%' THEN options -> 'provisioning' IS NULL
            OR options -> 'provisioning' = jsonb_build_object('projects', jsonb_build_array(substr(tier, 9)))
        ELSE options -> 'provisioning' IS NULL
    END);
