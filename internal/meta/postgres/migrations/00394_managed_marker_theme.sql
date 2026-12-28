-- quader:phase expand
--
-- The marker of what a provisioning pipeline writes (00231, terraform-provider.md R-TFP-013) for the installation's theme (api-and-ui.md
-- R-UI-294): the theme is one value of the installation and has no row of its own to reference, so its marker is the one row whose
-- column theme is true. The marker ends with its writer's principal, as every marker does.
ALTER TABLE managed_marker
    ADD COLUMN theme boolean CHECK (theme),
    DROP CONSTRAINT managed_marker_check1,
    ADD CONSTRAINT managed_marker_one_object CHECK (num_nonnulls(project_id, member_project_id, repository_id, policy_id, ci_mapping_id, theme) = 1);

CREATE UNIQUE INDEX managed_marker_theme ON managed_marker (theme) WHERE theme IS NOT NULL;
