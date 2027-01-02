import { createHash } from 'node:crypto';
import { APIRequestContext, Page, expect } from '@playwright/test';
import { Schema, answer, problem, read } from './answer';
import { expectStatus, mainProject, patient, pushImage } from './seed';
import { settleAct } from './settle';

/*
 * The trash can (api-and-ui.md R-UI-014, Q-UI-2076): three deletions of the power user in the main project, made through the API with
 * the seed's token. In `assets`, a folder of ten files (`archive/2.3`: more than a row's details show, so that the count links to the
 * deletion's page, Q-UI-2091) and a file whose path another file holds now
 * (`guides/brand-guide.pdf`: uploaded, deleted, uploaded again with other bytes), so that its restore meets the taken path; in `images`,
 * an image deleted with its tag (`portal/legacy:0.9.0`), named by its tag (Q-API-540). A few dozen bytes each. A run of the seed that
 * finds a deletion in the trash can leaves it as it is; one that finds it gone (restored, or purged after 14 days) makes it again.
 * The walk that restores answers the restore in the browser, so the trash can stays as it is.
 */

export const trashSeed = {
  generic: 'assets',
  folder: 'archive/2.3',
  folderFiles: [
    'CHANGELOG-2.3.0.md',
    'colors-2.3.0.json',
    'components-2.3.0.zip',
    'fonts-2.3.0.zip',
    'icons-2.3.0.zip',
    'illustrations-2.3.0.zip',
    'logos-2.3.0.zip',
    'motion-2.3.0.json',
    'spacing-2.3.0.json',
    'typography-2.3.0.json',
  ],
  taken: 'guides/brand-guide.pdf',
  images: 'images',
  image: 'portal/legacy',
  tag: '0.9.0',
} as const;

const filePath = (repo: string, path: string): string => `/files/${mainProject}/${repo}/${path.split('/').map(encodeURIComponent).join('/')}`;

interface Deletion {
  readonly path: string;
  readonly package: string | null;
  readonly version: string | null;
}

/** Whether the trash can holds a deletion at the path in the repository that `is` takes for the seed's. */
async function inTrash(ctx: APIRequestContext, auth: Record<string, string>, repo: string, path: string, is: (d: Deletion) => boolean): Promise<boolean> {
  const q = new URLSearchParams({ repository: `${mainProject}/${repo}`, path });
  const res = await patient(() => ctx.get(`/api/v1/trash-can/operations?${q}`, { headers: auth }));
  await expectStatus(res, [200], `trash can of ${repo} at ${path}`);
  return ((await res.json()) as { items: Deletion[] }).items.some(is);
}

async function upload(ctx: APIRequestContext, auth: Record<string, string>, repo: string, path: string, content: string): Promise<void> {
  const res = await patient(() =>
    ctx.put(filePath(repo, path), { data: Buffer.from(content), headers: { ...auth, 'Content-Type': 'application/octet-stream' } }),
  );
  await expectStatus(res, [200, 201], `upload ${repo}/${path}`);
}

async function remove(ctx: APIRequestContext, auth: Record<string, string>, repo: string, path: string): Promise<void> {
  await expectStatus(await patient(() => ctx.delete(filePath(repo, path), { headers: auth })), [204], `delete ${repo}/${path}`);
}

export async function seedTrash(ctx: APIRequestContext, edge: string, token: string): Promise<void> {
  const auth = { Authorization: `Bearer ${token}` };
  const s = trashSeed;
  if (!(await inTrash(ctx, auth, s.generic, s.folder, (d) => d.path === s.folder))) {
    for (const f of s.folderFiles) await upload(ctx, auth, s.generic, `${s.folder}/${f}`, `${f} of the design system 2.3\n`);
    await remove(ctx, auth, s.generic, `${s.folder}/`);
  }
  if (!(await inTrash(ctx, auth, s.generic, s.taken, (d) => d.path === s.taken))) {
    const live = await patient(() => ctx.head(filePath(s.generic, s.taken), { headers: auth }));
    if (live.status() !== 200) await upload(ctx, auth, s.generic, s.taken, 'Brand guide, first edition\n');
    await remove(ctx, auth, s.generic, s.taken);
    await upload(ctx, auth, s.generic, s.taken, 'Brand guide, second edition\n');
  }
  // The image's deletion named its manifest's path; it is known by the package and the version it names (Q-API-540).
  if (!(await inTrash(ctx, auth, s.images, s.image, (d) => d.package === s.image && d.version === s.tag))) {
    await pushImage(ctx, edge, token, { project: mainProject, repo: s.images, name: s.image, images: [[s.tag]] });
    const tags = await patient(() => ctx.get(filePath(s.images, `${s.image}/_tags/${s.tag}`), { headers: auth }));
    await expectStatus(tags, [200], `the tag ${s.image}:${s.tag}`);
    // A tag's item holds the bytes of the manifest it points at (formats/oci paths.go TagPath).
    const digest = `sha256:${createHash('sha256').update(await tags.body()).digest('hex')}`;
    // The manifest's deletion takes its tag into the same deletion (formats/oci.md, storage.md Q-STOR-744).
    await remove(ctx, auth, s.images, `${s.image}/_manifests/${digest}`);
  }
}

const row = (page: Page, name: string) =>
  page
    .locator('main [data-testid="trash-row"]')
    .filter({ has: page.locator('.name', { hasText: new RegExp(`^${name}$`) }) })
    .first();

/** The rows of the list as they open. */
async function listed(page: Page, name: string): Promise<void> {
  await expect(row(page, name)).toBeVisible();
  await page.waitForLoadState('networkidle');
}

/**
 * A row's details opened, with its files read, and the screen standing still: an act inside them waits for the opening to end
 * (Q-UI-2519). The details unfold over 200 ms, and the link to the deletion's files moves with them; a click pressed on it before and
 * released after a move lands beside the link, and the page stays (CI run 50792866080, part 6).
 */
async function details(page: Page, name: string): Promise<void> {
  await row(page, name).locator('[data-testid="trash-row-toggle"]').click();
  await expect(page.locator('main [data-testid="trash-details"] ul.files li').first()).toBeVisible();
  await settleAct(page);
}

/**
 * The repository's trash can with the folder and the taken path; the folder's details; the restore of the taken path, refused: the walk
 * answers it as the server answers a path another file holds. The folder then as packages of several owners: what a restore leaves, and
 * the refused removal for good. Last the restore that says where it stands in front, whose status closes by itself.
 */
export async function* repositoryTrash(page: Page): AsyncGenerator<string> {
  await listed(page, trashSeed.folder);
  await expect(row(page, trashSeed.taken)).toBeVisible();
  yield '';
  await details(page, trashSeed.folder);
  yield 'details';
  const restores = '**/api/v1/trash-can/restorations';
  await page.route(restores, (r) =>
    answer<'TrashRestoreResult'>(r, {
      restored: 0,
      skipped: 1,
      messages: [{ level: 'error', path: trashSeed.taken, code: 'exists', text: 'Another file holds the path and overwrite is false.' }],
    }),
  );
  await row(page, trashSeed.taken).locator('[data-testid="trash-restore"]').click();
  await expect(page.locator('main [data-testid="trash-answer"] [data-testid="trash-replace"]')).toBeVisible();
  yield 'restore-taken';
  await page.unroute(restores);
  // A folder of packages of several owners (R-AUTHZ-018): the caller's own came back, the other's stays; the same folder is then refused
  // for good. The seed's repository holds files of no package, so both answers are the walk's.
  const owned = 'package_owned_by_other_owner';
  await page.route(restores, (r) =>
    answer<'TrashRestoreResult'>(r, {
      restored: 8,
      skipped: 2,
      messages: trashSeed.folderFiles.slice(0, 2).map((f, i) => ({
        level: 'error' as const,
        path: `${trashSeed.folder}/${f}`,
        code: owned,
        text: i === 0 ? 'The package is owned by another owner.' : 'Not restored: another file of the same unit was skipped.',
      })),
    }),
  );
  await row(page, trashSeed.folder).locator('[data-testid="trash-restore"]').click();
  await expect(page.locator('main [data-testid="trash-answer"] ul.reasons li').first()).toBeVisible();
  yield 'restore-owned';
  await page.unroute(restores);
  const removals = '**/api/v1/trash-can/items*';
  await page.route(removals, (r) =>
    r.request().method() === 'DELETE'
      ? problem(r, { type: 'about:blank', title: 'Forbidden', status: 403, code: owned, detail: 'The package is owned by another owner.', requestId: 'render' })
      : r.fallback(),
  );
  await row(page, trashSeed.folder).locator('[data-testid="trash-acts"]').click();
  await page.locator('.cdk-overlay-container [data-testid="trash-remove"]').click();
  await page.locator('.quader-dialog .btn-confirm').click();
  await expect(page.locator('main [data-testid="trash-answer"] quader-error-notice')).toBeVisible();
  await settleAct(page);
  yield 'remove-owned';
  await page.unroute(removals);
  // A version that came back in front of a remote repository's package (Q-REPO-219780): the answer alone is the walk's.
  await page.route(restores, (r) =>
    answer<'TrashRestoreResult'>(r, {
      restored: 1,
      skipped: 0,
      messages: [],
      inFront: [{ repository: 'web-frontend/assets', claimed: true, pairs: [{ virtual: 'web-frontend/all-assets', remote: 'web-frontend/partner-assets' }], more: false }],
    }),
  );
  await row(page, trashSeed.folder).locator('[data-testid="trash-restore"]').click();
  await expect(page.locator('main [data-testid="in-front"]')).toBeVisible();
  yield 'restore-in-front';
  await page.unroute(restores);
}

/** The folder's details with the link of the count, then the page of every file of the deletion it leads to (Q-UI-2091). */
export async function* deletionFiles(page: Page): AsyncGenerator<string> {
  await details(page, trashSeed.folder);
  await page.locator('main [data-testid="trash-all-files"]').click();
  await expect(page.locator('main [data-testid="trash-deletion-file"]')).toHaveCount(trashSeed.folderFiles.length);
  await page.waitForLoadState('networkidle');
  yield '';
}

/** The images' trash can: the image named by its tag, then its details with the manifest's checksums open. */
export async function* imageTrash(page: Page): AsyncGenerator<string> {
  const name = `${trashSeed.image} ${trashSeed.tag}`;
  await listed(page, name);
  yield '';
  await details(page, name);
  await page.locator('main [data-testid="trash-details"] quader-hash-details button').first().click();
  await expect(page.locator('.cdk-overlay-container .hash-facts code').first()).toBeVisible();
  yield 'details';
}

/**
 * The trash can of a local Hugging Face repository (models.ts seedDeletedModels): a commit by its time, the model deleted after it and a
 * model of one commit; the commit's details with its hash; the page of the files of the model deleted whole, each in its commit.
 */
export async function* modelTrash(page: Page): AsyncGenerator<string> {
  const rows = page.locator('main [data-testid="trash-row"]');
  await expect(rows).toHaveCount(3);
  await page.waitForLoadState('networkidle');
  yield '';
  await rows.nth(2).locator('[data-testid="trash-row-toggle"]').click();
  await expect(page.locator('main [data-testid="trash-details"] ul.files li').first()).toBeVisible();
  await settleAct(page);
  yield 'details';
  const repository = new URL(page.url()).pathname.split('/').slice(-4);
  const q = new URLSearchParams({ repository: `${repository[0]}/${repository[2]}` });
  const list = await read<'TrashOperationList'>(await page.request.get(`/api/v1/trash-can/operations?${q}`));
  await page.goto(`${page.url()}/${list.items.find((d) => d.version === null)?.id}`);
  await expect(page.locator('main [data-testid="trash-deletion-file"]').first()).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield 'files';
}

/**
 * The admin area's trash can of every repository, then the question of Empty trash can, cancelled; then the taken path's deletion as one
 * the purge could not remove for good (Q-STOR-859), its technical details open: the walk adds the failure to the server's own list, since
 * no act of a user makes a purge fail.
 */
export async function* adminTrash(page: Page): AsyncGenerator<string> {
  await listed(page, trashSeed.folder);
  yield '';
  await page.locator('main [data-testid="trash-empty"]').click();
  await expect(page.locator('.quader-dialog input')).toBeVisible();
  yield 'empty';
  await page.keyboard.press('Escape');
  const operations = '**/api/v1/trash-can/operations*';
  const purgeFailure: Schema<'TrashPurgeFailure'> = {
    failures: 3,
    failedAt: new Date(Date.now() - 25 * 60_000).toISOString(),
    retryAt: new Date(Date.now() + 36 * 60_000).toISOString(),
    code: 'internal',
    reason:
      'cannot remove the rows of assets/guides/brand-guide.pdf: ERROR: update or delete on table "items" violates foreign key constraint "generic_file_item_id_fkey" (SQLSTATE 23503)',
  };
  await page.route(operations, async (r) => {
    // The server knows of no failure: it is asked for the whole list, and the failed ones are picked here.
    const url = new URL(r.request().url());
    const only = url.searchParams.get('purgeFailed') === 'true';
    url.searchParams.delete('purgeFailed');
    const list = await read<'TrashOperationList'>(await r.fetch({ url: url.href }));
    const items = list.items.map((d) => (d.path === trashSeed.taken ? { ...d, purgeFailure } : d));
    await answer<'TrashOperationList'>(r, { ...list, items: only ? items.filter((d) => d.purgeFailure) : items });
  });
  await page.reload();
  const failure = page.locator('main [data-testid="trash-purge-failure"]').first();
  await expect(page.locator('main [data-testid="trash-stuck"]')).toBeVisible();
  await failure.locator('quader-technical-details button').click();
  await expect(failure.locator('[data-testid="technical-details"]')).toBeVisible();
  await settleAct(page);
  yield 'purge-failed';
  await page.unroute(operations);
}
