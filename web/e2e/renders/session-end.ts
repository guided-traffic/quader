import { Page, Route, expect } from '@playwright/test';

const isApi = (url: URL): boolean => url.pathname.startsWith('/api/v1/');

/** Sets what the page reads as the window's visibility and tells it, as the browser does when the tab is left and seen again. */
async function visibility(page: Page, state: 'hidden' | 'visible'): Promise<void> {
  await page.evaluate((s) => {
    Object.defineProperty(document, 'visibilityState', { configurable: true, get: () => s });
    document.dispatchEvent(new Event('visibilitychange'));
  }, state);
  await page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => resolve(null))));
}

/**
 * The owner's case of 2026-11-30 (R-UI-004): System status is open when the session ends (`endSession`). The
 * dialog "Your session has ended" stands over the one calm line, no technical failure in the page; after "Not now" the line stays. The
 * answers are given in the browser; nothing is written, and the real session stays for the next screen. Controls are found by their
 * place, never by their words: the German pass walks it.
 */
export async function* sessionEndWalk(page: Page): AsyncGenerator<string> {
  await endSession(page);
  await expect(page.locator('quader-session-dialog')).toBeVisible();
  await expect(page.locator('main quader-signed-out')).toBeVisible();
  await expect(page.locator('main [data-testid="error-notice"]')).toHaveCount(0);
  yield 'ended';
  await page.locator('quader-session-dialog button[quaderdialogclose]').click();
  await expect(page.locator('quader-session-dialog')).toHaveCount(0);
  await expect(page.locator('main quader-signed-out')).toBeVisible();
  // What had the focus went with the screen: it is on the line's Sign in again.
  await expect(page.locator('main quader-signed-out button')).toBeFocused();
  yield 'later';
  await page.unroute(isApi);
}

/**
 * A dialog of the page open when the session ends (R-UI-004): **New Bastion** on the admin area's Bastions, whose list reads by itself
 * (R-UI-213). The dialog closes with the screen; the session's dialog is the one left over the calm line.
 */
export async function* sessionEndDialogWalk(page: Page): AsyncGenerator<string> {
  await page.locator('main button[aria-describedby="needs-bastions"]').click();
  await expect(page.getByRole('dialog')).toHaveCount(1);
  yield 'dialog';
  await endSession(page);
  await expect(page.locator('quader-session-dialog')).toBeVisible();
  await expect(page.getByRole('dialog')).toHaveCount(1);
  await expect(page.locator('main quader-signed-out')).toBeVisible();
  // The closed dialog gave the focus to no opener: it is in the session's dialog.
  await expect(page.locator('quader-session-dialog button:focus')).toHaveCount(1);
  yield 'ended';
  await page.unroute(isApi);
}

/**
 * From now on every call answers `401 session_expired`, and the tab is seen again after it was left, so that the page's live reads go
 * out at once (R-UI-213).
 */
async function endSession(page: Page): Promise<void> {
  await page.route(isApi, (route: Route) =>
    route.fulfill({
      status: 401,
      contentType: 'application/problem+json',
      body: JSON.stringify({
        type: 'about:blank',
        title: 'Session expired',
        status: 401,
        code: 'session_expired',
        detail: 'The session has ended. Sign in again.',
      }),
    }),
  );
  await visibility(page, 'hidden');
  await visibility(page, 'visible');
}

/** The answers of the walk: the session's end is what it renders. */
export const sessionEndExpected = [
  { match: /^(GET|HEAD) \/api\/v1\/\S+ answered 401$/, why: 'the walk answers every call with the end of the session to render the calm line' },
];
