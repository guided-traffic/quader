import { Page, expect } from '@playwright/test';
import { type Schema, answer, read } from './answer';

/*
 * An image with more tags than the list names (R-UI-110, Q-API-432): the seed pushes no image a hundred times, so the server's answers of
 * portal/worker are changed in the browser, one image of twelve given a nightly tag of every day. Found by their places, never by an English
 * word, so the German pass walks these too.
 */

type Row = Schema<'PackageVersionSummary'>;

const DAY = 24 * 60 * 60 * 1000;
/** The image that carries the nightly tags. */
const TAGGED = '1.16.6';
/** 150 nightly tags, the newest first, as the list orders them. */
const nightlies = Array.from({ length: 150 }, (_, i) => `nightly-${new Date(Date.UTC(2026, 10, 27) - i * DAY).toISOString().slice(0, 10)}`);
/** A tag past the hundred the list names. */
const BEYOND = nightlies[140]!;

/** The image's entry as the server writes it: the tags that hold the text first, then the others, at most 100. */
function tagged(row: Row, text: string): Row {
  if (row.version !== TAGGED) return row;
  const others = [...(row.aliases ?? []), ...nightlies];
  const holds = (t: string): boolean => text !== '' && t.includes(text);
  const ordered = [...others.filter(holds), ...others.filter((t) => !holds(t))];
  return { ...row, aliases: ordered.slice(0, 100), aliasesMore: true };
}

/** The image's page with its hundred tags and **+ more**, then filtered by a tag the list does not name, then with the row's others shown. */
export async function* imageTagBeyond(page: Page): AsyncGenerator<string> {
  await page.route('**/api/v1/packages/*/versions?*', async (route) => {
    const url = new URL(route.request().url());
    const text = url.searchParams.get('q') ?? '';
    url.searchParams.delete('q');
    const response = await route.fetch({ url: url.toString() });
    if (!response.ok()) return route.fulfill({ response });
    const body = await read<'PackageVersionList'>(response);
    const items = body.items.map((v) => tagged(v, text)).filter((v) => [v.version, ...(v.aliases ?? [])].some((t) => t.includes(text)));
    return answer<'PackageVersionList'>(route, { ...body, items }, { response });
  });
  await page.reload();
  await expect(page.locator('main .pkg-versions tbody tr').first()).toBeVisible();
  yield '';
  await page.locator('main .versions-filter input').fill(BEYOND);
  await expect(page.locator('main .pkg-versions tbody tr')).toHaveCount(1);
  await expect(page.locator('main .versions-count')).toBeVisible();
  yield 'filtered';
  await page.locator('main .pkg-versions quader-image-tags button').click();
  await expect(page.locator('main .pkg-versions quader-image-tags button[aria-expanded="true"]')).toBeVisible();
  yield 'filtered-all';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
