import { Page, expect } from '@playwright/test';

/**
 * The list of a repository's images or packages in both applications, not the lists of versions opened in its rows: a table from 1,024 px
 * on, in German too (`tables` of a screen; the owner's "Paketliste bei 1024 px: Option e", 2026-12-05).
 */
export const repositoryItems = 'quader-repository-items > quader-data-table';

/**
 * A list whose row carries a long description (R-UI-275): as it opens, the description cut at two lines with **Show more** under it;
 * then opened, the whole text below in the same cell. Opening grows the row's height and keeps every column's width, which the walk
 * measures before it yields the opened state: a cell may lose only the width of the window's scrollbar, where the taller page brings
 * one (the page's or the shell's panel's). The controls are found by their place, so the German pass walks it too.
 */
export async function* descriptionOpened(page: Page): AsyncGenerator<string> {
  const description = page.locator('main quader-repository-items tbody quader-row-description').first();
  const toggle = description.locator('button');
  await expect(toggle).toBeVisible();
  await expect(toggle).toHaveAttribute('aria-expanded', 'false');
  const measure = (): Promise<{ room: number; cells: number[] }> =>
    page.evaluate(() => ({
      room: document.querySelector('main quader-repository-items .table-scroll')?.clientWidth ?? 0,
      cells: Array.from(
        document.querySelectorAll('main quader-repository-items table.data > thead > tr > th, main quader-repository-items table.data > tbody > tr:first-child > *'),
        (c) => Math.round(c.getBoundingClientRect().width),
      ),
    }));
  const before = await measure();
  const closed = (await description.boundingBox())?.height ?? 0;
  yield '';
  await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  // Downward, never sideways: the row grows, and no column, the name's included, changes its width but by the window's scrollbar.
  await expect.poll(async () => (await description.boundingBox())?.height ?? 0).toBeGreaterThan(closed);
  const after = await measure();
  const scrollbar = before.room - after.room;
  const changes = after.cells.map((w, i) => before.cells[i]! - w);
  expect(changes.filter((d) => Math.abs(d) > 1 && Math.abs(d - scrollbar) > 1), `cell widths ${before.cells} then ${after.cells}`).toEqual([]);
  yield 'open';
}
