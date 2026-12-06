import { Api, expectStatus, longProject, mainProject, otherProject } from './seed';

const GiB = 1024 ** 3;
const TiB = 1024 * GiB;

/**
 * The storage quotas of the renders (storage.md R-STOR-029), against the gross sizes of sizes.ts: the main project near its quota (85 %,
 * the warning tone), the long project over it (125 %, 23.8 GiB of it a remote's cache; uploads refused, and no walk uploads there), the other project at about a quarter, the
 * empty project without one, and the main project's local npm repository with a quota of its own near it (89 %), whose line its page shows.
 */
const projectQuotas: readonly (readonly [string, number])[] = [
  [mainProject, 2.2 * TiB],
  [otherProject, 20 * TiB],
  [longProject, 50 * GiB],
];
const repositoryQuotas: readonly (readonly [string, string, number])[] = [[mainProject, 'npm-internal', 14 * GiB]];

/**
 * Removes them first, so that the seed's own uploads of a run on a seeded instance meet no quota the run before reached (a quota below
 * what a project holds refuses every upload to it). Called before the content.
 */
export async function clearStorageQuotas(admin: Api): Promise<void> {
  for (const [project] of projectQuotas) {
    await expectStatus(await admin.delete(`/api/v1/projects/${project}/storage-quota`), [204, 404], `remove the storage quota of ${project}`);
  }
  for (const [project, key] of repositoryQuotas) await setRepositoryQuota(admin, project, key, null);
}

/** Sets them, after the sizes; a first quota takes no If-Match, a replace the loaded ETag. */
export async function seedStorageQuotas(admin: Api): Promise<void> {
  for (const [project, bytes] of projectQuotas) {
    const url = `/api/v1/projects/${project}/storage-quota`;
    const read = await admin.get(url);
    await expectStatus(read, [200], `storage quota of ${project}`);
    const etag = read.headers()['etag'];
    const quotaBytes = Math.round(bytes);
    await expectStatus(await admin.put(url, { quotaBytes }, etag ? { 'If-Match': etag } : {}), [200, 201], `storage quota of ${project}`);
  }
  for (const [project, key, bytes] of repositoryQuotas) await setRepositoryQuota(admin, project, key, Math.round(bytes));
}

async function setRepositoryQuota(admin: Api, project: string, key: string, quota: number | null): Promise<void> {
  const url = `/api/v1/projects/${project}/repositories/${key}`;
  const read = await admin.get(url);
  await expectStatus(read, [200], `repository ${project}/${key}`);
  const etag = read.headers()['etag'] ?? '*';
  await expectStatus(await admin.patch(url, { storage: { quota } }, { 'If-Match': etag }), [200], `storage quota of ${project}/${key}`);
}
