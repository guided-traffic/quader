import { emptyProject, lit, longDebKey, longNpmKey, longProject, mainProject, otherProject, psql, repoId } from './seed';

const KiB = 1024;
const MiB = 1024 * KiB;
const GiB = 1024 * MiB;
const TiB = 1024 * GiB;

/**
 * The gross sizes of the renders' repositories (R-STOR-049, R-OPS-004), from KiB to TiB: what years of pushes and cached fills hold, which
 * the seed's few kilobytes of content cannot show in the columns Size and on the dashboard's card Artifacts. Written into the folded
 * counters through the profile's database, where the next fold adds its deltas to them; the empty repositories keep 0, and the store's
 * deduplicated figure is set below the sum, as content shared between repositories makes it.
 */
const sizes: readonly (readonly [string, string, number])[] = [
  [mainProject, 'npm-internal', 12.4 * GiB],
  [mainProject, 'npmjs', 38.7 * GiB],
  [mainProject, longNpmKey, 912 * MiB],
  [mainProject, 'assets', 384.5 * MiB],
  [mainProject, 'images', 1.82 * TiB],
  [mainProject, 'npm-vendor', 2.3 * GiB],
  [otherProject, 'base-images', 640.2 * GiB],
  [otherProject, 'docker-hub-remote', 4.61 * TiB],
  [otherProject, longDebKey, 18.1 * GiB],
  [otherProject, 'debian', 212.6 * GiB],
  [otherProject, 'nuget-internal', 74.3 * MiB],
  [otherProject, 'downloads', 3.1 * GiB],
  [otherProject, 'partner-drops', 4.2 * KiB],
  // Together over their project's storage quota of 50 GiB (quotas.ts), the local part under it: the remote's cache takes the project
  // over, which a quota never refuses (R-STOR-029).
  [longProject, 'signed-release-artifacts', 38.6 * GiB],
  [longProject, 'npm-cache', 23.8 * GiB],
];

export function seedSizes(): void {
  const rows = sizes.map(
    ([project, key, bytes]) =>
      `INSERT INTO repository_usage (repo_id, logical_bytes) SELECT ${repoId(project, key)}, ${Math.round(bytes)} WHERE ${repoId(project, key)} IS NOT NULL
ON CONFLICT (repo_id) DO UPDATE SET logical_bytes = EXCLUDED.logical_bytes, updated_at = now();`,
  );
  // The store keeps about three fifths of the gross: the layers the images share and the files two repositories hold (Q-STOR-154).
  const stored = `UPDATE storage_usage_totals SET physical_bytes = (SELECT (sum(logical_bytes) * 0.58)::bigint FROM repository_usage) WHERE id = 1;`;
  const empty = `UPDATE repository_usage u SET logical_bytes = 0 FROM repositories r JOIN project p ON p.id = r.project_id
WHERE u.repo_id = r.id AND p.key = ${lit(emptyProject)};`;
  psql(['BEGIN;', ...rows, empty, stored, 'COMMIT;'].join('\n'));
}
