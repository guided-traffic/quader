import { Api, ciIssuer, expectStatus, kinds, lit, mainProject, projectMapping, projectPolicy, psql, repoId } from './seed';

/**
 * The pipeline that provisions the installation (ci-federation.md R-CI-040) and what its last run wrote through the Terraform provider
 * (terraform-provider.md R-TFP-013): the main project, the plain user's membership, the repository npm-internal, the project's policy and
 * its CI mapping carry its marker, so their views show the notice "Managed by …". The choice is made through the API, as an
 * administrator makes it; the markers are written into the database, since the profile runs no pipeline that could write them.
 */
export const provisioningChoice = 'platform-infrastructure';
/** The GitLab project of the platform team's Terraform code, whose protected main branch the choice admits. */
const provisioningProject = '4790';

export async function seedManagedMarkers(admin: Api): Promise<void> {
  await expectStatus(
    await admin.put(`/api/v1/ci/issuers/${ciIssuer}/provisioning/${provisioningChoice}`, {
      name: provisioningChoice,
      description: 'The Terraform pipeline of the platform team: its protected main branch provisions the projects of the customer portal.',
      priority: 1,
      match: { all: [{ claim: 'project_id', equals: provisioningProject }, { claim: 'ref_protected', equals: true }, { claim: 'ref', equals: 'main' }] },
      grants: { inline: [] },
      provisioning: { projects: [mainProject] },
    }),
    // A second run finds the choice and leaves it (428: replacing it would need its ETag).
    [201, 428],
    `provisioning choice ${provisioningChoice}`,
  );
  psql(managedSql());
}

function managedSql(): string {
  const writer = `(SELECT id FROM principal WHERE kind = 'ci_mapping' AND name = ${lit(`${ciIssuer}/provisioning:${provisioningChoice}`)})`;
  // Three hours ago: the last run of the pipeline, a time the notice shows as such.
  const at = `now() - interval '3 hours'`;
  const project = `(SELECT id FROM project WHERE key = ${lit(mainProject)})`;
  return `
BEGIN;
DELETE FROM managed_marker WHERE writer_id = ${writer};
INSERT INTO managed_marker (project_id, writer_id, written_at) VALUES (${project}, ${writer}, ${at});
INSERT INTO managed_marker (member_project_id, member_principal_id, writer_id, written_at)
SELECT m.project_id, m.principal_id, ${writer}, ${at}
  FROM project_member m JOIN principal u ON u.id = m.principal_id
 WHERE m.project_id = ${project} AND u.kind = 'user' AND u.name = ${lit(kinds.plain)};
INSERT INTO managed_marker (repository_id, writer_id, written_at) VALUES (${repoId(mainProject, 'npm-internal')}, ${writer}, ${at});
INSERT INTO managed_marker (policy_id, writer_id, written_at)
SELECT id, ${writer}, ${at} FROM authz_policy WHERE name = ${lit(`${mainProject}/${projectPolicy}`)};
INSERT INTO managed_marker (ci_mapping_id, writer_id, written_at)
SELECT m.id, ${writer}, ${at} FROM ci_mappings m JOIN ci_issuers i ON i.id = m.issuer_id
 WHERE i.name = ${lit(ciIssuer)} AND m.project_id = ${project} AND m.name = ${lit(projectMapping)};
COMMIT;
`;
}
