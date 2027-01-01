import { Page, expect } from '@playwright/test';
import { changeReal } from './deb-member-dates';

const day = 24 * 60 * 60 * 1000;

/**
 * The upstream keys of a Debian or an RPM remote with their ends (R-DEB-020, R-RPM-017): the repository's read answered with three keys,
 * one far from its end, one within the 30 days of the alert and one past it. Nothing is changed on the server.
 */
export async function* upstreamKeysEnding(page: Page, format: 'deb' | 'rpm', repo: string): AsyncGenerator<string> {
  const key = (fingerprint: string, userId: string, created: string, days: number) => ({
    fingerprint: fingerprint.repeat(40),
    userId,
    created,
    expiresAt: new Date(Date.now() + days * day).toISOString(),
  });
  const list = [
    key('A', 'Example Archive Signing Key (2026) <archive@example.com>', '2026-06-01T09:00:00Z', 900),
    key('B', 'Example Archive Signing Key (2024) <archive@example.com>', '2024-06-01T09:00:00Z', 12),
    key('C', 'Example Archive Signing Key (2022) <archive@example.com>', '2022-06-01T09:00:00Z', -40),
  ];
  const member = { upstreamKeys: 'BLOCK', upstreamKeyList: list };
  await page.route(repo, (route) =>
    changeReal<'Repository'>(route, (body) => (format === 'deb' ? { ...body, deb: { ...body.deb!, ...member } } : { ...body, rpm: { ...body.rpm!, ...member } })),
  );
  await page.reload();
  const keys = page.locator('main [data-testid="upstream-keys"]');
  await expect(keys.locator('[data-testid="archive-key-end"]')).toHaveCount(list.length);
  // The read closes the sections; the format's holds the keys.
  await page.locator('main quader-disclosure').filter({ has: page.getByTestId('upstream-keys') }).locator('button').first().click();
  await expect(keys.locator('[data-testid="archive-key-end"]').first()).toBeVisible();
  await keys.scrollIntoViewIfNeeded();
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
  yield 'keys-ending';
  await page.unroute(repo);
}
