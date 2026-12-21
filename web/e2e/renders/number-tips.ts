import { Page, expect } from '@playwright/test';

/**
 * The sentence of a number that does not say what it is by itself (R-UI-300), opened by the keyboard's focus: the walks of the screens
 * `number-tip-*`, one per shared component. Each finds its number by its place, so the German pass walks it too.
 */
async function shown(page: Page): Promise<void> {
  await expect(page.locator('quader-tooltip')).toBeVisible();
}

/** A control focused by the keyboard, as `:focus-visible` needs it: focused, left backwards and reached again with Tab. */
async function tabTo(page: Page, control: ReturnType<Page['locator']>): Promise<void> {
  await control.focus();
  await page.keyboard.press('Shift+Tab');
  await page.keyboard.press('Tab');
}

/** The count beside a page's title (`<quader-page-header [count]>`, Q-UI-2550): the members of a project. */
export async function* headerCountTip(page: Page): AsyncGenerator<string> {
  const count = page.locator('main quader-page-header h1 .heading-count');
  await expect(count).toBeVisible();
  await count.focus();
  await shown(page);
  yield '';
}

/** The count of a tab (`<quader-tab [count]>`), shown by the tab's own keyboard focus (Q-UI-2555): the Contents of a collection. */
export async function* tabCountTip(page: Page): AsyncGenerator<string> {
  const tab = page.locator('main [role="tab"]').filter({ has: page.locator('.heading-count') }).first();
  if ((await tab.count()) === 0) return;
  // The strip's one tab stop is its selected tab (roving), so the tab is focused directly, as the keyboard's arrows reach it.
  await tab.focus();
  await shown(page);
  yield '';
}

/** The count of a section's heading (`<quader-disclosure [count]>`), shown by its toggle's keyboard focus: a Bastion's replicas. */
export async function* disclosureCountTip(page: Page): AsyncGenerator<string> {
  // The first Bastion's card opened, whose sections carry their counts.
  await page.locator('main quader-bastion-card h2 button[aria-expanded="false"]').first().click();
  const toggle = page.locator('main quader-disclosure button').filter({ has: page.locator('.heading-count') }).first();
  await expect(toggle).toBeVisible();
  if ((await toggle.count()) === 0) return;
  await tabTo(page, toggle);
  await shown(page);
  yield '';
}

/** A figure by itself (`<quader-figure>`): the number of artifacts on the dashboard's card. */
export async function* figureTip(page: Page): AsyncGenerator<string> {
  const figure = page.locator('main .card-head .figure').first();
  await expect(figure).toBeVisible();
  await figure.focus();
  await shown(page);
  yield '';
}
