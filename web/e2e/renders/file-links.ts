import { APIRequestContext, Page, expect } from '@playwright/test';
import { expectStatus, mainProject, patient } from './seed';

/*
 * Share by link (R-UI-278, storage.md R-STOR-112): a file of the generic repository `assets` with a link in each state, which the dialog
 * of its page lists (an active one with its downloads, one revoked, one that ended with the delete of the file before it was uploaded
 * again), and the dialog itself as it opens and after Create link. The controls are found by their place, never by their words: the
 * German pass walks it.
 */

/** The file the links open: its folder, its name and its bytes. */
export const linkedFile = { folder: 'downloads/portal-setup', name: 'portal-setup-2.4.1.msi', content: 'MZ portal setup 2.4.1\n' } as const;
const linkedPath = `${linkedFile.folder}/${linkedFile.name}`;

/** The page of the file. */
export const linkedFilePage = `/ui/projects/${mainProject}/repositories/assets/files/${linkedPath}`;

interface SeededLink {
  readonly id: string;
  readonly state: string;
  readonly address: string | null;
  readonly downloads: number;
}

/**
 * Seeds the file and its links as the power user (`token`): the file uploaded, a link created, the file deleted (the link ends with it),
 * the file uploaded again, a link revoked and a live one used twice. A run that finds the three states changes nothing.
 */
export async function seedFileLinks(ctx: APIRequestContext, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const links = `/api/v1/projects/${mainProject}/repositories/assets/links`;
  const file = `/files/${mainProject}/assets/${linkedPath.split('/').map(encodeURIComponent).join('/')}`;
  const listed = async (): Promise<readonly SeededLink[]> => {
    const res = await ctx.get(`${links}?path=${encodeURIComponent(linkedPath)}`, { headers: auth });
    if (res.status() === 404) return [];
    await expectStatus(res, [200], 'the links of the file');
    return ((await res.json()) as { items: SeededLink[] }).items;
  };
  const upload = async (): Promise<void> => {
    const res = await patient(() => ctx.put(file, { data: Buffer.from(linkedFile.content), headers: { ...auth, 'Content-Type': 'application/octet-stream' } }));
    await expectStatus(res, [200, 201], `upload assets/${linkedPath}`);
  };
  const create = async (): Promise<SeededLink> => {
    const res = await ctx.post(`${links}?path=${encodeURIComponent(linkedPath)}`, { headers: auth });
    await expectStatus(res, [201], 'create a link');
    return (await res.json()) as SeededLink;
  };
  if ((await ctx.head(file, { headers: auth })).status() !== 200) await upload();
  const states = new Set((await listed()).map((l) => l.state));
  if (states.has('active') && states.has('revoked') && states.has('fileDeleted')) return;

  await create();
  await expectStatus(await ctx.delete(file, { headers: auth }), [204], `delete assets/${linkedPath}`);
  await upload();
  const revoked = await create();
  await expectStatus(await ctx.delete(`${links}/${revoked.id}`, { headers: auth }), [204], 'revoke a link');
  const live = await create();
  // Two downloads through the live link, which its row counts once a replica has written them (every 30 seconds).
  for (let i = 0; i < 2; i++) await expectStatus(await ctx.get(live.address ?? '', { headers: {} }), [200], 'a download through the link');
  // The replica writes the counts every 30 seconds: the screens and the manual's shot show them once they are written.
  for (let waited = 0; waited < 90; waited++) {
    if ((await listed()).some((l) => l.state === 'active' && l.downloads === 2)) return;
    await new Promise((resolve) => setTimeout(resolve, 1000));
  }
  throw new Error('the downloads through the link were not counted within 90 s');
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
  const links = `/api/v1/projects/${mainProject}/repositories/assets/links`;
  await page.route((url) => url.pathname === links, async (route) => {
    if (route.request().method() !== 'POST') return route.fallback();
    const list = await page.request.get(`${links}?path=${encodeURIComponent(linkedPath)}`);
    const live = ((await list.json()) as { items: SeededLink[] }).items.find((l) => l.state === 'active');
    const shown = await page.request.get(`${links}/${live?.id ?? ''}`);
    await route.fulfill({ status: 201, contentType: 'application/json', body: await shown.text() });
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
