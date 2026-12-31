import { Page, expect } from '@playwright/test';
import { problem } from './answer';
import { Api, ansiblePackage, expectStatus, mainProject, npmPackage, otherProject, remoteCache, remoteImage } from './seed';

/*
 * The properties of files and folders and the administrator's property sets (storage.md R-STOR-020, R-STOR-021; api-and-ui.md
 * Q-UI-1840 to Q-UI-1843), through the API as the break-glass account: two sets offered in the repositories the screens show, a
 * collection's archive with keys of its own beside the keys Ansible Galaxy writes below `ansible.` (the same file is the lead file of the
 * version 1.2.0), a folder of the generic repository changed with everything below it, and an npm tarball. A run of the seed that finds a
 * set leaves it as it is; the properties are set again, which changes nothing that is set.
 */

/** The archive of the collection's version 1.2.0: its own keys beside Ansible Galaxy's, two of their values with direction marks. */
export const propertiesFile = {
  repository: `${otherProject}/${ansiblePackage.repo}`,
  path: `collections/${ansiblePackage.namespace}/${ansiblePackage.name}/${ansiblePackage.namespace}-${ansiblePackage.name}-${ansiblePackage.versions[1]}.tar.gz`,
} as const;

/** A folder of the generic repository whose files all carry the release's keys. */
export const propertiesFolder = { repository: `${mainProject}/assets`, path: 'releases/design-system' } as const;

/** The npm tarball of the version whose properties the virtual repository's view reads (Q-STOR-626). */
export const propertiesTarball = { repository: `${mainProject}/npm-internal`, path: `${npmPackage.name}/-/ui-kit-1.1.0.tgz`, version: '1.1.0' } as const;

/** A remote image's cached tag, whose properties are those of the manifest it names (storage.md Q-STOR-799); the cleanup seed marks it. */
export const propertiesCachedTag = { repository: `${otherProject}/${remoteCache.key}`, name: remoteImage.name, tag: remoteImage.single } as const;

/** The set the editor's renders open. */
export const buildSet = 'build';

const sets = [
  {
    name: buildSet,
    description: 'What the CI records about a build.',
    properties: [
      { property: 'build.number', valueType: 'any', defaultValue: null, allowedValues: [] },
      { property: 'build.pipeline', valueType: 'any', defaultValue: null, allowedValues: [] },
      { property: 'qa.status', valueType: 'single', defaultValue: 'pending', allowedValues: ['pending', 'passed', 'failed'] },
      { property: 'targets', valueType: 'multi', defaultValue: null, allowedValues: ['linux', 'darwin', 'windows'] },
    ],
    repositories: [propertiesFile.repository, propertiesFolder.repository, propertiesTarball.repository],
  },
  {
    name: 'release-review',
    description: 'What the release review records before a delivery to customers.',
    properties: [
      { property: 'release.channel', valueType: 'single', defaultValue: 'stable', allowedValues: ['stable', 'beta', 'nightly'] },
      { property: 'compliance.reviewed-by', valueType: 'any', defaultValue: null, allowedValues: [] },
      { property: 'compliance.export-control', valueType: 'single', defaultValue: 'not-restricted', allowedValues: ['not-restricted', 'restricted'] },
    ],
    repositories: [propertiesFile.repository, propertiesFolder.repository],
  },
  {
    name: 'support-window',
    description: '',
    properties: [{ property: 'support.until', valueType: 'any', defaultValue: null, allowedValues: [] }],
    repositories: [],
  },
] as const;

const propertiesUrl = (repository: string, path: string, recursive = false): string => {
  const slash = repository.indexOf('/');
  const q = new URLSearchParams({ path, ...(recursive ? { recursive: 'true' } : {}) });
  return `/api/v1/projects/${repository.slice(0, slash)}/repositories/${repository.slice(slash + 1)}/properties?${q}`;
};

export async function seedProperties(admin: Api): Promise<void> {
  for (const s of sets) await expectStatus(await admin.post('/api/v1/property-sets', s), [201, 409], `property set ${s.name}`);
  const change = async (where: { repository: string; path: string }, patch: Record<string, unknown>, recursive = false): Promise<void> =>
    expectStatus(await admin.patch(propertiesUrl(where.repository, where.path, recursive), patch), [204], `properties of ${where.path}`);
  // Two values hold direction marks (storage.md Q-STOR-80000): a date of a build machine in an Arabic locale, and a title that turns a part.
  await change(propertiesFile, {
    'build.date': '\u0663\u0661\u200f/\u0661\u0662\u200f/\u0662\u0660\u0662\u0666',
    'build.number': '4711',
    'build.pipeline': 'https://git.example.invalid/acme/platform/-/pipelines/88213',
    'qa.status': 'passed',
    'release.title': 'Platform 1.2.0 \u202e(beta)\u202c',
    targets: ['linux', 'darwin'],
  });
  await change(propertiesFolder, { 'release.channel': 'stable', team: 'design-system' }, true);
  await change(propertiesTarball, { 'build.number': '2311', 'qa.status': 'passed' });
  // The cached tag's lead file is its manifest's item, whose path names the digest: read from the version's files.
  const t = propertiesCachedTag;
  const lookup = await admin.get(`/api/v1/packages/lookup?format=oci&name=${encodeURIComponent(t.name)}`);
  await expectStatus(lookup, [200], `look up ${t.name}`);
  const id = ((await lookup.json()) as { id: string }).id;
  const version = await admin.get(`/api/v1/packages/${id}/versions/${t.tag}?repository=${encodeURIComponent(t.repository)}`);
  await expectStatus(version, [200], `${t.repository} ${t.name}:${t.tag}`);
  const lead = ((await version.json()) as { files?: { path: string; lead: boolean }[] }).files?.find((f) => f.lead);
  if (!lead) throw new Error(`${t.repository} ${t.name}:${t.tag} has no lead file`);
  await change({ repository: t.repository, path: lead.path }, { 'approved-by': 'platform-security', 'review.ticket': 'SEC-2291' });
}

/** The section Details of a file or a folder, opened by its place (the German pass has no English word to look for). */
async function openDetails(page: Page): Promise<void> {
  const toggle = page.locator('main quader-disclosure.details > .disclosure button[aria-expanded]').last();
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  await expect(page.locator('main [data-testid="props-own"], main [data-testid="props-none"]').first()).toBeVisible();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** The editor of the block, opened by its test ID. */
async function openEditor(page: Page): Promise<void> {
  await page.locator('main [data-testid="props-edit"]').click();
  await expect(page.locator('quader-properties-dialog .props-row').first()).toBeVisible();
  await expect(page.locator('quader-properties-dialog [data-testid="props-suggest"]')).toBeVisible();
}

/** A file's page with its Details open (its keys, Ansible Galaxy's below `ansible.`), then the editor with a set's key taken. */
export async function* fileProperties(page: Page): AsyncGenerator<string> {
  await openDetails(page);
  await page.locator('main [data-testid="props-own"]').scrollIntoViewIfNeeded();
  yield 'details';
  await openEditor(page);
  await page.locator('quader-properties-dialog .props-suggest-key').filter({ hasText: 'release.channel' }).click();
  await expect(page.locator('quader-properties-dialog [data-key="release.channel"] select')).toBeVisible();
  yield 'editor';
}

/** A folder's Details with the keys every file below it carries, then the editor with the box for everything below ticked and its count. */
export async function* folderProperties(page: Page): AsyncGenerator<string> {
  await openDetails(page);
  await page.locator('main [data-testid="props-own"]').scrollIntoViewIfNeeded();
  yield 'details';
  await openEditor(page);
  await page.locator('quader-properties-dialog .props-recursive input[type="checkbox"]').check();
  // The number of files and folders the change reaches, read once the box is ticked (Q-UI-51531).
  await expect(page.locator('quader-properties-dialog [data-testid="props-reach"] p')).toBeVisible();
  yield 'editor';
}

/** A version's tab Details with the properties of its lead file. */
export async function* versionProperties(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="props-own"]')).toBeVisible();
  await page.locator('main quader-item-properties').scrollIntoViewIfNeeded().catch(() => undefined);
  await page.locator('main [data-testid="props-own"]').scrollIntoViewIfNeeded();
  yield '';
}

/**
 * A version as a reader who reads only the virtual repository sees it (Q-STOR-626): the holder answers its properties 404, which the walk
 * answers in the browser, and the block reads them through `web-frontend/npm`, whose answer is the server's, named by its member.
 */
export async function* virtualProperties(page: Page): AsyncGenerator<string> {
  const holder = `**/api/v1/projects/${mainProject}/repositories/npm-internal/properties?**`;
  await page.route(holder, (r) =>
    problem(r, { type: 'about:blank', title: 'Not Found', status: 404, code: 'not_found', detail: 'The resource does not exist.' }),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="props-from"]')).toBeVisible();
  await page.locator('main [data-testid="props-from"]').scrollIntoViewIfNeeded();
  yield '';
  await page.unroute(holder);
}

/** A set's editor; nothing is changed. */
export async function* setEditor(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main .def').first()).toBeVisible();
  yield '';
}

/** A repository's settings with its section Property sets open. */
export async function* repositorySets(page: Page): AsyncGenerator<string> {
  const toggle = page.locator('main quader-repository-property-sets quader-disclosure button[aria-expanded]').first();
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main quader-repository-property-sets input[type="checkbox"]').first()).toBeVisible();
  await page.locator('main quader-repository-property-sets').scrollIntoViewIfNeeded();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield '';
}
