import { APIRequestContext, Browser, Page, expect } from '@playwright/test';
import { authFile, edge } from './paths';
import { answer, read } from './answer';
import { Api, expectStatus, kinds, mainProject, patient } from './seed';

/*
 * Share by link (R-UI-278, storage.md R-STOR-112): a file of the generic repository `assets` with a link in each state, which the dialog
 * of its page lists (the power user's active one with its downloads, one revoked, one that ended with the delete of the file before it
 * was uploaded again, the administrator's active one, and one paused because its creator, the auditor, is no longer a developer of the
 * project), and the dialog itself as it opens, with the caller's own link shown again and after Create link. A link is made by a person
 * signed in (Q-STOR-644): every link of the seed is made in its creator's session. The controls are found by their place, never by their
 * words: the German pass walks it.
 */

/** The file the links open: its folder, its name and its bytes. */
export const linkedFile = { folder: 'downloads/portal-setup', name: 'portal-setup-2.4.1.msi', content: 'MZ portal setup 2.4.1\n' } as const;
const linkedPath = `${linkedFile.folder}/${linkedFile.name}`;

/** The page of the file. */
export const linkedFilePage = `/ui/projects/${mainProject}/repositories/assets/files/${linkedPath}`;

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
async function listLinks(api: Api): Promise<readonly SeededLink[]> {
  const res = await api.get(`${linksOf}?path=${encodeURIComponent(linkedPath)}`);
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
 * list and no render adds a link to the seed.
 */
export async function* shareByLink(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main .file-facts')).toBeVisible();
  yield '';
  await openDialog(page, 'main .file-actions [data-testid="share-link"]');
  yield 'dialog';
  await page.locator('quader-file-link-dialog .link-acts .btn-default').first().click();
  await linkShown(page);
  yield 'shown';
  await page.route((url) => url.pathname === linksOf, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const api = await Api.of(page.context().request, edge);
    const live = (await listLinks(api)).find((l) => l.state === 'active' && l.createdByCaller);
    const shown = await api.post(`${linksOf}/${live?.id ?? ''}/reveal`, undefined);
    await answer<'RevealedFileLink'>(route, await read<'RevealedFileLink'>(shown), { status: 201 });
  });
  await page.locator('quader-file-link-dialog [data-testid="link-create"]').click();
  await expect(page.locator('quader-file-link-dialog #link-shown-heading')).not.toContainText('qdr_lnk_');
  await linkShown(page);
  yield 'created';
}

/** A file's row in a folder, or a version's file: Share by link at its end opens the dialog. */
export async function* shareFromRow(page: Page): AsyncGenerator<string> {
  const act = page.locator('main [data-testid="share-link"]').first();
  await expect(act).toBeVisible();
  yield '';
  await openDialog(page, 'main [data-testid="share-link"]');
  yield 'dialog';
}
