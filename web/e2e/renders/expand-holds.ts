import { Page, expect } from '@playwright/test';
import { settle } from './settle';

/**
 * A row opened on a page that starts to scroll by it (R-UI-215; the owner, 2026-12-02: "Beim aufklappen, rutscht der Tabellen-header ein
 * kleines Stück nach links. Das stört mich."): the window is made as high as the page, so the list fits before its first row opens and
 * the page scrolls after; every column of the list starts at the same x before and after (±0.5 px). The main installation's list of a
 * repository's items and the Bastion's draw the same component (`quader-repository-items`), so one walk serves both.
 */
export function expandHoldsColumns(list: string): (page: Page) => AsyncGenerator<string> {
  return async function* (page: Page): AsyncGenerator<string> {
    const table = `main ${list} quader-data-table`;
    await expect(page.locator(`${table} tbody tr`).first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    await fitWindow(page);
    await settle(page);
    expect(await scrolls(page), 'the page fits the window before the row opens').toBe(false);
    const before = await columnStarts(page, table);
    yield '';
    await page.locator(`${table} .name-cell button[aria-controls^="versions-"][aria-expanded="false"]`).first().click();
    await expect(page.locator('main .collapse-region.open quader-repository-item-versions tbody tr').first()).toBeVisible();
    await page.waitForLoadState('networkidle');
    await settle(page);
    expect(await scrolls(page), 'the page scrolls once the row is open').toBe(true);
    const after = await columnStarts(page, table);
    expect(after.length, 'the same columns before and after').toBe(before.length);
    after.forEach((x, i) =>
      expect(Math.abs(x - before[i]!), `column ${i + 1} starts at ${x} px, before the row opened at ${before[i]} px`).toBeLessThanOrEqual(0.5),
    );
    yield 'opened';
  };
}

/** Whether the page's panel scrolls (the shell's `main`, the Bastion's alike). */
function scrolls(page: Page): Promise<boolean> {
  return page.evaluate(() => {
    const main = document.querySelector('main');
    return !!main && main.scrollHeight > main.clientHeight + 1;
  });
}

/**
 * Makes the window as high as the page, a pixel to spare: lower by the room the legal line's automatic margin takes on a short page, or
 * higher by what the panel hides.
 */
async function fitWindow(page: Page): Promise<void> {
  const change = await page.evaluate(() => {
    const main = document.querySelector('main');
    if (!main) return 0;
    const hidden = main.scrollHeight - main.clientHeight;
    if (hidden > 1) return hidden + 1;
    const footer = main.querySelector<HTMLElement>('quader-legal-footer, footer.bastion-footer');
    const above = footer?.previousElementSibling;
    if (!footer || !above) return 0;
    const slack = footer.getBoundingClientRect().top - above.getBoundingClientRect().bottom - parseFloat(getComputedStyle(above).marginBottom);
    return slack > 2 ? -Math.floor(slack - 1) : 0;
  });
  const view = page.viewportSize();
  if (view && change !== 0) await page.setViewportSize({ width: view.width, height: view.height + change });
}

/**
 * Where each column of the list starts: its header cells shown, or, where the rows stand as blocks and the head is hidden, the cells of
 * its first row.
 */
function columnStarts(page: Page, table: string): Promise<number[]> {
  return page.evaluate((selector) => {
    const host = document.querySelector(selector);
    if (!host) return [];
    const shown = (el: Element): boolean => el.getBoundingClientRect().width > 0;
    const data = ':scope > .table-frame > .table-scroll > table.data';
    const heads = Array.from(host.querySelectorAll(`${data} > thead > tr > th`)).filter(shown);
    const cells = heads.length > 0 ? heads : Array.from(host.querySelectorAll(`${data} > tbody > tr:first-child > *`)).filter(shown);
    return cells.map((c) => Math.round(c.getBoundingClientRect().left * 100) / 100);
  }, table);
}
