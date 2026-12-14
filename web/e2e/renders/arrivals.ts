import { Page, expect } from '@playwright/test';
import { amend } from './answer';

/*
 * How a version came to each repository (R-UI-110, Q-UI-2140) and a file of a disabled repository among the hits (R-UI-015,
 * Q-UI-2139). The seed has no image fetched by a remote, since the renders reach no registry, and disables no repository the file search
 * finds; the server's answers are changed in the browser instead, every other member as the server wrote it. Found by their places,
 * never by an English word, so the German pass walks these too.
 */

const ways = ['copy', 'upload', 'fetch'] as const;

/** An image's tags as copied, pushed and fetched by turns: the date column headed Stored, each date with its word under it. */
export async function* imageArrivals(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/packages/*/versions?*', (route) =>
    amend<'PackageVersionList'>(route, (body) => ({ ...body, items: body.items.map((v, i) => ({ ...v, arrivedBy: ways[i % ways.length] ?? 'upload' })) })),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="version-arrival"]').first()).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** A tag copied into the repository that holds it longest, and its repositories that got it by three ways, under Details. */
export async function* versionArrivals(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/packages/*/versions/*', (route) =>
    amend<'PackageVersion'>(route, (body) => {
      const held = body.repositories[0];
      if (!held) return body;
      const repositories = ways.map((arrivedBy, i) => ({
        ...held,
        key: i === 0 ? held.key : `${held.key}-${arrivedBy === 'fetch' ? 'remote' : 'release'}`,
        class: arrivedBy === 'fetch' ? ('remote' as const) : ('local' as const),
        arrivedBy,
      }));
      return { ...body, arrivedBy: 'copy', repositories };
    }),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="repository-arrival"]').first()).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/** The hits for `setup` with the second hit's repository disabled: it says so and offers no address and no command. */
export async function* disabledHit(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/search/items?*', (route) =>
    amend<'FileHitList'>(route, (body) => ({ ...body, items: body.items.map((h, i) => ({ ...h, disabled: i === 1 })) })),
  );
  await page.reload();
  await expect(page.locator('main quader-search-files [data-testid="hit-disabled"]').first()).toBeVisible();
  yield '';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
