-- quader:phase expand
--
-- The marker of what a provisioning pipeline writes (terraform-provider.md R-TFP-013, Q-TFP-29): per object, the pipeline whose
-- write marked it last and the time of that write. A row marks one object of the five kinds a pipeline writes through the provider:
-- a project, a project's member, a repository, a policy, a CI mapping. Each kind has a column of its own with a cascading key, so
-- the marker goes with its object without a statement in any delete path, and writer_id cascades from the writer's principal, so
-- deleting a provisioning choice deletes its markers in the transaction that deletes the choice's principal, also when an issuer's
-- deletion takes its choices with it. The marker grants and refuses nothing: no statement of authorization reads this table.
CREATE TABLE managed_marker (
    project_id          uuid        REFERENCES project (id) ON DELETE CASCADE,
    member_project_id   uuid,
    member_principal_id uuid,
    repository_id       bigint      REFERENCES repositories (id) ON DELETE CASCADE,
    policy_id           uuid        REFERENCES authz_policy (id) ON DELETE CASCADE,
    ci_mapping_id       uuid        REFERENCES ci_mappings (id) ON DELETE CASCADE,
    writer_id           uuid        NOT NULL REFERENCES principal (id) ON DELETE CASCADE,
    written_at          timestamptz NOT NULL DEFAULT now(),
    FOREIGN KEY (member_project_id, member_principal_id) REFERENCES project_member (project_id, principal_id) ON DELETE CASCADE,
    CHECK ((member_project_id IS NULL) = (member_principal_id IS NULL)),
    CHECK (num_nonnulls(project_id, member_project_id, repository_id, policy_id, ci_mapping_id) = 1)
);

-- One marker per object; the writes upsert on the index of their kind.
CREATE UNIQUE INDEX managed_marker_project ON managed_marker (project_id) WHERE project_id IS NOT NULL;
CREATE UNIQUE INDEX managed_marker_member ON managed_marker (member_project_id, member_principal_id) WHERE member_project_id IS NOT NULL;
CREATE UNIQUE INDEX managed_marker_repository ON managed_marker (repository_id) WHERE repository_id IS NOT NULL;
CREATE UNIQUE INDEX managed_marker_policy ON managed_marker (policy_id) WHERE policy_id IS NOT NULL;
CREATE UNIQUE INDEX managed_marker_ci_mapping ON managed_marker (ci_mapping_id) WHERE ci_mapping_id IS NOT NULL;
-- The cascade from a deleted choice's principal.
CREATE INDEX managed_marker_writer ON managed_marker (writer_id);
