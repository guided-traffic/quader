import { APIRequestContext, Browser, Locator, Page, expect } from '@playwright/test';
import { authFile, edge } from './paths';
import { Schema, answer, read } from './answer';
import { Api, expectStatus, kinds, lit, mainProject, otherProject, patient, psql, repoId } from './seed';

/*
 * Share by link (R-UI-278, storage.md R-STOR-112): a file of the generic repository `assets` with a link in each state, which the dialog
 * of its page lists (the power user's active one with its downloads, one revoked, one that ended with the delete of the file before it
 * was uploaded again, the administrator's active one, and one paused because its creator, the auditor, is no longer a developer of the
 * project), and the dialog itself as it opens, with the caller's own link shown again and after Create link. A link is made by a person
 * signed in (Q-STOR-644): every link of the seed is made in its creator's session. The controls are found by their place, never by their
 * words: the German pass walks it. A second file has more links than a page of the dialog's list holds, and so has the repository, whose
 * page lists them all under **Shared links** (Q-UI-104530).
 */

/** The file the links open: its folder, its name and its bytes. */
export const linkedFile = { folder: 'downloads/portal-setup', name: 'portal-setup-2.4.1.msi', content: 'MZ portal setup 2.4.1\n' } as const;
const linkedPath = `${linkedFile.folder}/${linkedFile.name}`;

/** The page of the file. */
export const linkedFilePage = `/ui/projects/${mainProject}/repositories/assets/files/${linkedPath}`;

/** A file of the seed (seed.ts `files`) with a link for every customer over months: more than a page, four of them live. */
const manyLinked = 'releases/design-system/2.5.0/design-system-2.5.0.tar.gz';
export const manyLinksPage = `/ui/projects/${mainProject}/repositories/assets/files/${manyLinked}`;
const manyLive = 4;
const manyEnded = 68;

interface SeededLink {
  readonly id: string;
  readonly state: string;
  /** The link itself, in the answer of a creation only (api-and-ui.md Q-API-576). */
  readonly address?: string;
  readonly downloads: number;
  readonly createdBy: string;
  readonly createdByCaller: boolean;
}

/** The links' operations of the file. */
const linksOf = `/api/v1/projects/${mainProject}/repositories/assets/links`;

/** The file's links as the caller of `api` lists them. */
async function listLinks(api: Api, path: string = linkedPath): Promise<readonly SeededLink[]> {
  const res = await api.get(`${linksOf}?path=${encodeURIComponent(path)}`);
  if (res.status() === 404) return [];
  await expectStatus(res, [200], 'the links of the file');
  return ((await res.json()) as { items: SeededLink[] }).items;
}

/** A new link to the file, made in the session of `api`; `extra` are further headers. */
async function createLink(api: Api, who: string, extra?: Record<string, string>): Promise<SeededLink> {
  const res = await api.post(`${linksOf}?path=${encodeURIComponent(linkedPath)}`, undefined, extra);
  await expectStatus(res, [201], `create a link as ${who}`);
  return (await res.json()) as SeededLink;
}

/**
 * The links of the file with many: the live ones made in the power user's session and set back to different months, the ended ones
 * written as rows, since nothing opens them again and 136 calls would make them. A run that finds them changes nothing.
 */
export async function seedManyFileLinks(power: Api): Promise<void> {
  if ((await listLinks(power, manyLinked)).length > 0) return;
  for (let i = 0; i < manyLive; i++) {
    const res = await power.post(`${linksOf}?path=${encodeURIComponent(manyLinked)}`, undefined);
    await expectStatus(res, [201], `create a link to ${manyLinked}`);
  }
  const repo = repoId(mainProject, 'assets');
  const user = (name: string): string => `(SELECT id FROM principal WHERE kind = 'user' AND name = ${lit(name)})`;
  const by = `CASE WHEN n % 3 = 0 THEN ${user(kinds.admin)} ELSE ${user(kinds.power)} END`;
  psql(`BEGIN;
UPDATE file_link l SET created_at = now() - o.n * interval '37 days', downloads = o.n * 9, last_used_at = now() - o.n * interval '5 hours'
  FROM (SELECT id, row_number() OVER (ORDER BY id) AS n FROM file_link WHERE repository_id = ${repo} AND path = ${lit(manyLinked)}) o
 WHERE l.id = o.id;
INSERT INTO file_link (id, repository_id, item_id, path, secret_sha256, hint, created_at, created_by, revoked_at, revoked_by, revoked_reason, downloads, last_used_at)
SELECT gen_random_uuid(), ${repo}, (SELECT min(item_id) FROM file_link WHERE repository_id = ${repo} AND path = ${lit(manyLinked)}), ${lit(manyLinked)},
       sha256(convert_to('renders ended link ' || n, 'UTF8')), 'qdr_lnk_' || substr(md5('ended ' || n), 1, 4),
       now() - n * interval '3 days', ${by}, now() - n * interval '3 days' + interval '2 days', ${by}, 'revoked',
       n * 7 % 23, CASE WHEN n * 7 % 23 > 0 THEN now() - n * interval '3 days' + interval '1 day' END
  FROM generate_series(1, ${manyEnded}) AS n;
COMMIT;`);
}

/** Waits until the live link's two downloads are counted; `admin` lists every creator's links. */
export type LinkDownloads = (admin: Api) => Promise<void>;

/**
 * Seeds the file and the power user's links (`power`, its session; `token` for the file): the file uploaded, a link created, the file
 * deleted (the link ends with it), the file uploaded again, a link revoked and a live one used twice. A run that finds the three states
 * changes nothing. A replica writes a link's downloads every 30 seconds (R-STOR-113): the wait for the two is returned, for the setup to
 * collect at its end, after the rest of the seed has run meanwhile.
 */
export async function seedFileLinks(ctx: APIRequestContext, token: string, power: Api): Promise<LinkDownloads> {
  const auth = { Authorization: `Bearer ${token}` };
  const file = `/files/${mainProject}/assets/${linkedPath.split('/').map(encodeURIComponent).join('/')}`;
  const listed = async (): Promise<readonly SeededLink[]> => (await listLinks(power)).filter((l) => l.createdByCaller);
  const upload = async (): Promise<void> => {
    const res = await patient(() => ctx.put(file, { data: Buffer.from(linkedFile.content), headers: { ...auth, 'Content-Type': 'application/octet-stream' } }));
    await expectStatus(res, [200, 201], `upload assets/${linkedPath}`);
  };
  const create = (): Promise<SeededLink> => createLink(power, kinds.power);
  if ((await ctx.head(file, { headers: auth })).status() !== 200) await upload();
  const states = new Set((await listed()).map((l) => l.state));
  if (states.has('active') && states.has('revoked') && states.has('fileDeleted')) return async () => {};

  await create();
  await expectStatus(await ctx.delete(file, { headers: auth }), [204], `delete assets/${linkedPath}`);
  await upload();
  const revoked = await create();
  await expectStatus(await power.delete(`${linksOf}/${revoked.id}`), [204], 'revoke a link');
  const live = await create();
  for (let i = 0; i < 2; i++) await expectStatus(await ctx.get(live.address ?? '', { headers: {} }), [200], 'a download through the link');
  // The screens and the manual's shot show the counts once they are written.
  return async (admin) => {
    for (let waited = 0; waited < 90; waited++) {
      if ((await listLinks(admin)).some((l) => l.id === live.id && l.state === 'active' && l.downloads === 2)) return;
      await new Promise((resolve) => setTimeout(resolve, 1000));
    }
    throw new Error('the downloads through the link were not counted within 90 s');
  };
}

/**
 * The links of others beside the power user's (Q-UI-1865, Q-UI-1866): the administrator's live one, which the power user may revoke but is
 * not shown again, and the auditor's, made while a developer of the project and paused since (`admin`, the break-glass session, sets the
 * membership). A run that finds both changes nothing.
 */
export async function seedForeignFileLinks(admin: Api, browser: Browser): Promise<void> {
  const session = async <T>(kind: 'admin' | 'auditor', act: (api: Api) => Promise<T>): Promise<T> => {
    const context = await browser.newContext({ baseURL: edge, ignoreHTTPSErrors: true, storageState: authFile(kind) });
    try {
      return await act(await Api.of(context.request, edge));
    } finally {
      await context.close();
    }
  };
  const seen = await listLinks(admin);
  if (!seen.some((l) => l.createdBy === `user:${kinds.admin}` && l.state === 'active')) {
    await session('admin', (api) => createLink(api, kinds.admin));
  }
  if (seen.some((l) => l.createdBy === `user:${kinds.auditor}` && l.state === 'creatorWithoutAccess')) return;
  const member = `/api/v1/projects/${mainProject}/members/${encodeURIComponent(`user:${kinds.auditor}`)}`;
  const granted = await admin.put(member, { role: 'developer' });
  await expectStatus(granted, [200, 201], `${kinds.auditor} a developer of ${mainProject}`);
  // The membership was granted a moment ago in another session: its epoch (R-AUTHZ-032) makes the replica decide the creation with it.
  const epoch = granted.headers()['quader-authz-epoch'];
  try {
    await session('auditor', (api) => createLink(api, kinds.auditor, epoch ? { 'Quader-Authz-Min-Epoch': epoch } : undefined));
  } finally {
    await expectStatus(await admin.delete(member), [204], `${kinds.auditor} no longer a member of ${mainProject}`);
  }
}

/** The dialog Share by link of the page's file, its list of links shown. */
async function openDialog(page: Page, from: string): Promise<void> {
  await page.locator(from).first().click();
  // The file's links, or the sentence that it has none (a version's file the seed made no link to).
  await expect(page.locator('quader-file-link-dialog').locator('[data-testid="links"], [data-testid="links-none"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/** Waits for the link the dialog shows with its addresses. */
async function linkShown(page: Page): Promise<void> {
  await expect(page.locator('quader-file-link-dialog [data-testid="link-shown"] quader-address-field').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/**
 * The file's page with Share by link among its acts, the dialog with the file's links, a live link shown again, and the dialog after
 * Create link. Create link is answered with the live link the seed made, read again through the API, so that every run renders the same
 * list and no render adds a link to the seed. Last the same link where no host that opens links can be named (endpoints.md Q-EP-65420).
 */
export async function* shareByLink(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main .file-facts')).toBeVisible();
  yield '';
  await openDialog(page, 'main .file-actions [data-testid="share-link"]');
  yield 'dialog';
  await page.locator('quader-file-link-dialog .link-acts .btn-default').first().click();
  await linkShown(page);
  yield 'shown';
  let nowhere = false;
  await page.route((url) => url.pathname === linksOf, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const api = await Api.of(page.context().request, edge);
    const live = (await listLinks(api)).find((l) => l.state === 'active' && l.createdByCaller);
    const shown = await api.post(`${linksOf}/${live?.id ?? ''}/reveal`, undefined);
    const link = await read<'RevealedFileLink'>(shown);
    await answer<'RevealedFileLink'>(route, nowhere ? { ...link, url: null } : link, { status: 201 });
  });
  await page.locator('quader-file-link-dialog [data-testid="link-create"]').click();
  await expect(page.locator('quader-file-link-dialog #link-shown-heading')).not.toContainText('qdr_lnk_');
  await linkShown(page);
  yield 'created';
  nowhere = true;
  await page.locator('quader-file-link-dialog [data-testid="link-create"]').click();
  await expect(page.locator('quader-file-link-dialog [data-testid="link-nowhere"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield 'nowhere';
}

/** A file's row in a folder, or a version's file: Share by link at its end opens the dialog. */
export async function* shareFromRow(page: Page): AsyncGenerator<string> {
  const act = page.locator('main [data-testid="share-link"]').first();
  await expect(act).toBeVisible();
  yield '';
  await openDialog(page, 'main [data-testid="share-link"]');
  yield 'dialog';
}

/**
 * The dialog of a file with more links than a page: its first page with the count of all, the page's end with **Load more**, and the list
 * after it with every link, from its start.
 */
export async function* manyLinks(page: Page): AsyncGenerator<string> {
  await openDialog(page, 'main .file-actions [data-testid="share-link"]');
  yield '';
  const dialog = page.locator('quader-file-link-dialog');
  const more = dialog.locator('[data-testid="links-more"]');
  await more.scrollIntoViewIfNeeded();
  yield 'end';
  await more.click();
  await expect(dialog.locator('.link-row')).toHaveCount(manyLive + manyEnded);
  await expect(more).toHaveCount(0);
  await dialog.locator('.lead').scrollIntoViewIfNeeded();
  await page.waitForLoadState('networkidle');
  yield 'more';
}

/** The section **Shared links** of the repository's page, opened, its links shown. */
async function openShared(page: Page): Promise<Locator> {
  const section = page.locator('main quader-repository-links');
  await section.locator('button[aria-expanded]').click();
  await expect(section.locator('[data-testid="repo-links"]')).toBeVisible();
  await section.scrollIntoViewIfNeeded();
  await page.waitForLoadState('networkidle');
  return section;
}

/**
 * The section **Shared links** of a repository's settings: its first page, which holds a link in each state, the caller's first live
 * one shown again at its row, the page's end with **Load more**, and every link after it.
 */
export async function* repositoryLinks(page: Page): AsyncGenerator<string> {
  const section = await openShared(page);
  yield '';
  await section.locator('.link-acts .btn-default').first().click();
  await expect(section.locator('[data-testid="link-shown"] quader-address-field').first()).toBeVisible();
  yield 'shown';
  const more = section.locator('[data-testid="repo-links-more"]');
  await more.scrollIntoViewIfNeeded();
  yield 'end';
  await more.click();
  await expect(more).toHaveCount(0);
  await page.waitForLoadState('networkidle');
  yield 'more';
}

/** The section under the facts of a caller who may deploy but not read the configuration. */
export async function* consumerLinks(page: Page): AsyncGenerator<string> {
  await openShared(page);
  yield '';
}

/** The links of the project platform's `downloads`, which the seed makes none of: three, two of the power user's. */
export async function answerConsumerLinks(page: Page): Promise<void> {
  const link = (n: number, path: string, over: Partial<Schema<'FileLink'>>): Schema<'FileLink'> => ({
    id: `0193a7c4-5e21-7c3a-9b1e-2f4d6a8c0e0${n}`, path, name: path.slice(path.lastIndexOf('/') + 1), hint: `qdr_lnk_7Hq${n}`, state: 'active',
    createdAt: '2026-12-01T10:14:03Z', createdBy: `user:${kinds.power}`, createdByCaller: true, revokedAt: null, revokedBy: null, downloads: 41,
    lastUsedAt: '2026-12-18T08:02:11Z', ...over,
  });
  await page.route((url) => url.pathname === `/api/v1/projects/${otherProject}/repositories/downloads/links`, (route) =>
    answer<'FileLinkList'>(route, {
      items: [
        link(1, 'edge-gateway/4.2.0/edge-gateway-4.2.0-linux-arm64.tar.gz', {}),
        link(2, 'edge-gateway/4.1.3/edge-gateway-4.1.3-linux-arm64.tar.gz', { createdBy: `user:${kinds.admin}`, createdByCaller: false, downloads: 1 }),
        link(3, 'edge-gateway/checksums.txt', { state: 'revoked', downloads: 0, lastUsedAt: null, revokedAt: '2026-12-03T09:00:00Z', revokedBy: `user:${kinds.power}` }),
      ],
      nextCursor: null,
    }),
  );
}
