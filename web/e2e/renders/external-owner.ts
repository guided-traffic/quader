import { Page, expect } from '@playwright/test';
import { maintainerMapping } from './ci-maintainer';
import { ciIssuer, mainProject } from './seed';

/*
 * The main project's Owner as an external user (Q-AUTHZ-428, Q-AUTHZ-429): the power user, Owner in the seed, is answered as external in
 * the browser (`/authz/me` `internal: false`). Its account's technical tokens are listed without New technical token and with the
 * sentence why; the project's CI mappings disable New mapping with the same reason, and the editor reads only. Marking the seed's user
 * external would hide `internal` content from every other render of it, so the walk answers it in the browser.
 */

/** The caller is external; the project's list carries one mapping, which the editor opens. */
async function asExternal(page: Page): Promise<void> {
  await page.route('**/api/v1/authz/me', async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...((await res.json()) as object), internal: false } });
  });
  await page.route(`**/api/v1/projects/${mainProject}/ci/mappings`, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const body = (await res.json()) as { items: Record<string, unknown>[] };
    await route.fulfill({ response: res, json: { items: [...body.items, maintainerMapping] } });
  });
  await page.route(`**/api/v1/projects/${mainProject}/ci/mappings/${ciIssuer}/${maintainerMapping.name}`, (route) =>
    route.fulfill({ json: maintainerMapping, headers: { ETag: `"${maintainerMapping.version}"` } }),
  );
}

/** The technical tokens of a project's account as its external Owner sees them: the list, revoke, and the sentence for the action. */
export async function* externalTokens(page: Page): AsyncGenerator<string> {
  await asExternal(page);
  await page.reload();
  await expect(page.locator('main quader-technical-token-table tbody tr').first()).toBeVisible();
  await expect(page.locator('main quader-technical-tokens p[role="note"]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
}

/** The project's CI mappings as its external Owner sees them: New mapping unavailable with the reason; then the read-only editor. */
export async function* externalMappings(page: Page): AsyncGenerator<string> {
  await asExternal(page);
  await page.reload();
  const list = page.locator('main quader-ci-mapping-list');
  await expect(list.locator('tbody tr th a').filter({ hasText: maintainerMapping.name })).toBeVisible();
  await expect(list.locator('.toolbar button.btn-confirm[disabled]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield '';
  await list.locator('tbody tr th a').filter({ hasText: maintainerMapping.name }).click();
  await expect(page.locator('main quader-ci-mapping-editor fieldset[disabled]')).toBeVisible();
  await page.waitForLoadState('networkidle');
  yield 'editor';
}
