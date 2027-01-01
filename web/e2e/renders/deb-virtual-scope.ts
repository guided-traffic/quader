import { Page, expect } from '@playwright/test';
import { ui } from '../texts';
import { answer } from './answer';
import { changeReal } from './deb-member-dates';
import { locale } from './paths';
import { longDebKey, otherProject } from './seed';

/*
 * What a virtual Debian repository serves of its remote members (R-DEB-025, api-and-ui.md Q-UI-128540). The profile's remote debian
 * stores nothing, so the suites it holds are answered in the browser, and the virtual repository apt is answered with it as a member.
 */

const held = ['bookworm', 'bookworm-updates', 'trixie'];
const base = `/api/v1/projects/${otherProject}/repositories`;
const heldIndex = (url: URL): boolean => url.pathname === `${base}/debian/index`;
const apt = (url: URL): boolean => url.pathname === `${base}/apt`;

async function answerHeld(page: Page): Promise<void> {
  await page.route(heldIndex, (route) =>
    answer<'IndexState'>(route, { units: [], upstream: held.map((unit) => ({ unit, storedAt: new Date(Date.now() - 3_600_000).toISOString() })) }),
  );
}

/** apt with the remote debian behind its local member and no suite in its settings. */
async function answerUnnamed(page: Page): Promise<void> {
  const members = [longDebKey, 'debian'];
  await page.route(apt, (route) =>
    changeReal<'Repository'>(route, (body) => ({
      ...body,
      virtual: { ...body.virtual, deployTarget: body.virtual?.deployTarget ?? null, members, effectiveMembers: members.map((key) => ({ key, chain: [] })) },
      ...(body.deb ? { deb: { ...body.deb, suites: [] } } : {}),
    })),
  );
  await page.reload();
}

/** The page's animations have ended. */
async function settled(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** The creation form: the local member, then the remote one, whose suites stand in the field; then the field emptied. Nothing is created. */
export async function* debVirtualForm(page: Page): AsyncGenerator<string> {
  await answerHeld(page);
  await expect(page.locator('main h1')).toBeVisible();
  await page.locator('main #class-virtual').check();
  await expect(page.locator('#f-key')).not.toHaveValue('');
  const available = page.locator('[data-testid="vm-available"] [role="option"]');
  const members = page.locator('[data-testid="vm-members"] [role="option"]');
  const add = page.locator('quader-member-picker .buttons button').first();
  for (const [i, key] of [longDebKey, 'debian'].entries()) {
    await available.filter({ hasText: key }).first().click();
    await add.click();
    await expect(members).toHaveCount(i + 1);
  }
  const suites = page.locator('main #f-deb-suites');
  await expect(suites).toHaveValue(/trixie/);
  yield 'filled';
  await suites.fill('');
  await expect(page.locator('[data-testid="scope-empty"]')).toBeVisible();
  await expect(page.locator('[data-testid="scope-add"]')).toBeVisible();
  yield 'emptied';
  await page.unroute(heldIndex);
}

/** The set's form of Debian: the field without a suite, then with one. Nothing is created. */
export async function* debSetForm(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main #f-deb-suites')).toBeVisible();
  await expect(page.locator('main [aria-pressed="true"]')).toHaveCount(1);
  yield 'opened';
  await page.locator('main #f-deb-suites').fill('trixie\ntrixie-updates');
  await expect(page.locator('[data-testid="scope-empty"]')).toHaveCount(0);
  yield 'named';
}

/** The repository's page: the sentence with the way to the setting. */
export async function* debUnnamedPage(page: Page): AsyncGenerator<string> {
  await answerUnnamed(page);
  await expect(page.locator('[data-testid="scope-unnamed"]')).toBeVisible();
  yield '';
  await page.unroute(apt);
}

/** The settings: the sentence under Members, then the field it opens with the members' suites offered, then taken. Nothing is saved. */
export async function* debUnnamedSettings(page: Page): AsyncGenerator<string> {
  await answerHeld(page);
  await answerUnnamed(page);
  await expect(page.locator('[data-testid="scope-unnamed"]')).toBeVisible();
  yield '';
  await page.getByRole('button', { name: ui('repo.scope.way-deb', locale) }).click();
  await expect(page.locator('#f-deb-suites')).toBeFocused();
  await expect(page.locator('[data-testid="scope-add"]')).toBeVisible();
  await settled(page);
  yield 'field';
  await page.locator('[data-testid="scope-add"]').click();
  await expect(page.locator('#f-deb-suites')).toHaveValue(/trixie/);
  await settled(page);
  yield 'taken';
  await page.unroute(apt);
  await page.unroute(heldIndex);
}
