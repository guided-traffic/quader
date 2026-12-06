import { Page, Route, expect } from '@playwright/test';

/**
 * SCIM provisioning's screens (R-UI-031, R-UI-024, R-AUTH-039). The profile runs without `auth.scim`, so the section reads Off as the
 * server answers it; every other state is the server's answer of `GET /api/v1/settings/auth` or of a user changed in the browser, and an
 * issued token is answered in the browser too. Nothing is written. The controls are found by their markup, never by a word, so the
 * German pass walks them too.
 */

const SETTINGS = '/api/v1/settings/auth';
const ISSUE = '/api/v1/settings/auth/scim/token';

/** A token's value as the server issues one: `qdr_sat_` and 49 characters (Q-AUTH-661). Answered in the browser only. */
const ISSUED_VALUE = 'qdr_sat_7Kp2Vx9QmL4sTzR8bN3cW6yH1dF5gJ0aE2uY7iO4pXk';

const declared = { declared: true, secretName: 'quader-scim-token', hint: 'qdr_sat_…Ab7', createdAt: '2026-12-01T09:00:00Z', expiresAt: null };

/** SCIM's status in a state of the walk: on, with the counts of an installation of some size. */
function scimOn(token: Record<string, unknown> | null, lastRequestAt: string | null): Record<string, unknown> {
  return {
    enabled: true,
    endpoint: 'https://quader.example.com/api/v1/scim/v2',
    loginProvider: 'ui-dev',
    linkBy: 'username',
    token,
    lastRequestAt,
    users: token ? 1284 : 0,
    groups: token ? 46 : 0,
  };
}

async function still(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/** Every GET of the settings answered by the server with SCIM's part as `scim()` says at that moment; the page loaded again. */
async function scimAnswers(page: Page, scim: () => Record<string, unknown> | null): Promise<void> {
  const url = (u: URL): boolean => u.pathname === SETTINGS;
  await page.unroute(url);
  await page.route(url, async (route: Route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    const body = (await res.json()) as { status: Record<string, unknown> };
    const s = scim();
    await route.fulfill({ response: res, body: JSON.stringify(s ? { ...body, status: { ...body.status, scim: s } } : body) });
  });
  const answered = page.waitForResponse((r) => r.request().method() === 'GET' && new URL(r.url()).pathname === SETTINGS);
  await page.reload();
  await answered;
  await page.waitForLoadState('networkidle');
}

/** The section opened, and every animation of the page ended. */
async function opened(page: Page): Promise<void> {
  const toggle = page.locator('main quader-scim-section button[aria-expanded]');
  if ((await toggle.getAttribute('aria-expanded')) !== 'true') await toggle.click();
  await expect(toggle).toHaveAttribute('aria-expanded', 'true');
  await still(page);
}

/**
 * The section in each state of R-UI-031: Off as the profile's server answers it; on with no token yet (Never); **Issue token**
 * answered in the browser, the value shown once and revealed; on with an issued token and the question of **Issue new token**; and on
 * with the token of the Helm configuration, its **Issue new token** unavailable with the key pinned.
 */
export async function* scimSettings(page: Page): AsyncGenerator<string> {
  await opened(page);
  await expect(page.locator('main quader-scim-section [data-testid="scim-off"]')).toBeVisible();
  yield '';

  let state: Record<string, unknown> | null = scimOn(null, null);
  await scimAnswers(page, () => state);
  await opened(page);
  await expect(page.locator('main quader-scim-section [data-testid="scim-token-none"]')).toBeVisible();
  yield 'none';

  await page.route(
    (u) => u.pathname === ISSUE,
    async (route) => {
      state = scimOn({ declared: false, secretName: null, hint: 'qdr_sat_…pXk', createdAt: '2026-12-06T10:00:00Z', expiresAt: '2027-12-06T09:00:00Z' }, null);
      await route.fulfill({
        status: 201,
        contentType: 'application/json',
        headers: { 'Cache-Control': 'no-store' },
        body: JSON.stringify({ id: '0193a7c4-5b6e-7f80-9a1b-2c3d4e5f6a7b', value: ISSUED_VALUE, hint: 'qdr_sat_…pXk', expiresAt: '2027-12-06T09:00:00Z' }),
      });
    },
  );
  await page.locator('main quader-scim-section [data-testid="scim-issue"]').click();
  const secret = page.locator('main quader-scim-section quader-token-secret');
  await expect(secret).toBeVisible();
  await secret.locator('button[aria-pressed]').click();
  await expect(secret.locator('input')).toHaveAttribute('type', 'text');
  await page.waitForLoadState('networkidle');
  await still(page);
  yield 'secret';

  state = scimOn({ declared: false, secretName: null, hint: 'qdr_sat_…Xy3', createdAt: '2026-12-01T09:00:00Z', expiresAt: '2027-12-01T09:00:00Z' }, '2026-12-06T09:40:00Z');
  await scimAnswers(page, () => state);
  await opened(page);
  await expect(page.locator('main quader-scim-section [data-testid="scim-counts"]')).toBeVisible();
  yield 'issued';
  await page.locator('main quader-scim-section [data-testid="scim-issue"]').click();
  await expect(page.locator('.cdk-overlay-container quader-confirm-dialog')).toBeVisible();
  await still(page);
  yield 'replace';
  await page.keyboard.press('Escape');
  await expect(page.locator('.cdk-overlay-container quader-confirm-dialog')).toHaveCount(0);

  state = scimOn(declared, '2026-12-06T09:40:00Z');
  await scimAnswers(page, () => state);
  await opened(page);
  const issue = page.locator('main quader-scim-section [data-testid="scim-issue"]');
  await expect(issue).toHaveAttribute('aria-disabled', 'true');
  yield 'declared';
  await issue.scrollIntoViewIfNeeded();
  // Playwright holds an aria-disabled control for not enabled and waits; the tap a person makes reaches it (R-UI-270).
  await issue.click({ force: true });
  await expect(page.locator('.cdk-overlay-container quader-tooltip')).toBeVisible();
  yield 'declared-reason';
  await page.keyboard.press('Escape');
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}

/**
 * The seed's user sam as one SCIM provisions (R-UI-024, Q-UI-1802): the page with its note and the read-only fields; then disabled by
 * SCIM, the section Advanced opened, with Disable gone, no Enable and the line that the identity provider enables the user again.
 */
export async function* scimUser(page: Page): AsyncGenerator<string> {
  const path = '/api/v1/users/sam';
  let change: Record<string, unknown> = { origin: 'scim' };
  const url = (u: URL): boolean => u.pathname === path;
  await page.route(url, async (route) => {
    if (route.request().method() !== 'GET') return route.fallback();
    const res = await route.fetch();
    await route.fulfill({ response: res, body: JSON.stringify({ ...((await res.json()) as Record<string, unknown>), ...change }) });
  });
  const reload = async (): Promise<void> => {
    const answered = page.waitForResponse((r) => r.request().method() === 'GET' && new URL(r.url()).pathname === path);
    await page.reload();
    await answered;
    await page.waitForLoadState('networkidle');
  };
  await reload();
  await expect(page.locator('main [data-testid="user-scim-note"]')).toBeVisible();
  yield '';
  change = { origin: 'scim', status: 'disabled', disabledReason: 'scim' };
  await reload();
  const advanced = page.locator('main quader-disclosure button[aria-expanded]').last();
  if ((await advanced.getAttribute('aria-expanded')) !== 'true') await advanced.click();
  await expect(advanced).toHaveAttribute('aria-expanded', 'true');
  await expect(page.locator('main [data-testid="user-scim-enable"]')).toBeVisible();
  await still(page);
  await page.locator('main [data-testid="user-scim-enable"]').scrollIntoViewIfNeeded();
  yield 'advanced';
  await page.unrouteAll({ behavior: 'ignoreErrors' });
}
