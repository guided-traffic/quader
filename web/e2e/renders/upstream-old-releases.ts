import { Page, expect } from '@playwright/test';
import { ui } from '../texts';
import { amend } from './answer';
import { locale } from './paths';
import { settle } from './settle';

/**
 * The registries that are switched on in their row alone (R-UI-187): the question of **Switch all on**, which leaves them off; the
 * question of the Debian archive's own switch, which says first that its releases get no security updates (formats/debian.md
 * Q-DEB-105280); and **Switch all on** disabled with its reason while only such registries are off. Nothing is switched on the server.
 */
export async function* upstreamOldReleases(page: Page): AsyncGenerator<string> {
  const all = page.locator('main quader-page-header').getByRole('button', { name: ui('wellknown.all-on', locale), exact: true });
  const dialog = page.getByRole('dialog');
  const archiveName = ui('wellknown.repository.debian-archive', locale);
  const cancel = async (): Promise<void> => {
    await dialog.getByRole('button', { name: ui('confirm.cancel', locale), exact: true }).click();
    await expect(dialog).toHaveCount(0);
  };
  await all.click();
  await expect(dialog.locator('li').first()).toBeVisible();
  await expect(dialog.locator('li').filter({ hasText: archiveName })).toHaveCount(0);
  await settle(page);
  yield 'all-on-question';
  await cancel();
  // The switch shown: the table's, or the card's where the table would stack (Q-UI-2271).
  const archive = page.locator('main quader-upstream-registries').locator('tr, li.registry-card').filter({ hasText: archiveName });
  await archive.locator('[role="switch"]:visible').first().click();
  await expect(dialog).toContainText(ui('upstream.preset.old-releases', locale));
  await settle(page);
  yield 'archive-question';
  await cancel();
  await page.route('**/api/v1/upstream-repositories', async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    await amend<'UpstreamRepositoryList'>(route, (list) => ({
      ...list,
      items: list.items.map((it) => (it.kind === 'preset' && !it.terms && !it.oldReleases ? { ...it, state: 'active' as const } : it)),
    }));
  });
  await page.reload();
  await expect(page.locator('#upstream-all-on')).toBeVisible();
  await expect(all).toBeDisabled();
  await settle(page);
  yield 'all-on-disabled';
  await page.unroute('**/api/v1/upstream-repositories');
}
