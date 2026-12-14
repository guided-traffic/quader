import { Page, Route, expect } from '@playwright/test';
import { amend, problem } from './answer';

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
 * The owner's case of 2026-11-30 (R-UI-004): System status is open when the session ends (`endSession`) on an installation without
 * public content. The dialog "Your session has ended" stands over an empty page, no technical failure and no calm line in it; after
 * "Not now" the line comes. The answers are given in the browser; nothing is written, and the real session stays for the next screen.
 * Controls are found by their place, never by their words: the German pass walks it.
 */
export async function* sessionEndWalk(page: Page): AsyncGenerator<string> {
  await endSession(page, false);
  await expect(page.locator('quader-session-dialog')).toBeVisible();
  await expect(page.locator('main quader-signed-out')).toHaveCount(0);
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
 * (R-UI-213). The dialog closes with the screen; the session's dialog is the one left, over an empty page.
 */
export async function* sessionEndDialogWalk(page: Page): AsyncGenerator<string> {
  await page.locator('main button[aria-describedby="needs-bastions"]').click();
  await expect(page.getByRole('dialog')).toHaveCount(1);
  yield 'dialog';
  await endSession(page, false);
  await expect(page.locator('quader-session-dialog')).toBeVisible();
  await expect(page.getByRole('dialog')).toHaveCount(1);
  await expect(page.locator('main quader-signed-out')).toHaveCount(0);
  // The closed dialog gave the focus to no opener: it is in the session's dialog.
  await expect(page.locator('quader-session-dialog button:focus')).toHaveCount(1);
  yield 'ended';
  await page.unroute(isApi);
}

/**
 * The owner's second case of 2026-12-02 (R-UI-004): "Wenn man die Sitzung nicht verlängert und es einen public Teil gibt, finde ich,
 * sollte es dahin weiter gehen." The session ends on a screen only a signed-in caller has (System status) of an installation with
 * public content: the dialog over an empty page offers "Continue without signing in", which leads to the visitor's start page, the
 * projects, with the top bar's **Sign in**.
 */
export async function* sessionEndVisitorWalk(page: Page): AsyncGenerator<string> {
  yield* continueAsVisitor(page, async () => {
    await expect(page).toHaveURL(/\/projects$/);
  });
}

/**
 * The same on a screen a visitor has too, a repository of the public project: after "Continue without signing in" the screen comes back
 * at its address, as a visitor sees it.
 */
export async function* sessionEndVisitorSameWalk(page: Page): AsyncGenerator<string> {
  const address = new URL(page.url()).pathname;
  yield* continueAsVisitor(page, async () => {
    await expect(page).toHaveURL((url) => url.pathname === address);
  });
}

/**
 * Ends the session on an installation with public content, closes the dialog with its other way and checks where the visitor lands
 * (`landed`). The real session is not signed out at the server: the context's cookies are taken away for the visitor and given back at
 * the end, since the walk runs once per width in the same browser.
 */
async function* continueAsVisitor(page: Page, landed: () => Promise<void>): AsyncGenerator<string> {
  await endSession(page, true);
  await expect(page.locator('quader-session-dialog')).toBeVisible();
  await expect(page.locator('main quader-signed-out')).toHaveCount(0);
  await expect(page.locator('main [data-testid="error-notice"]')).toHaveCount(0);
  yield 'ended';
  const cookies = await page.context().cookies();
  await page.context().clearCookies();
  await page.unroute(isApi);
  try {
    await page.locator('quader-session-dialog button[quaderdialogclose]').click();
    await expect(page.locator('quader-session-dialog')).toHaveCount(0);
    await expect(page.locator('header.topbar a[href$="/login"]')).toBeVisible();
    await landed();
    await expect(page.locator('main quader-signed-out')).toHaveCount(0);
    await expect(page.locator('main quader-loading')).toHaveCount(0);
    // What had the focus went with the screen: it is on the main region.
    await expect(page.locator('main')).toBeFocused();
    yield 'visitor';
  } finally {
    await page.context().addCookies(cookies);
  }
}

/**
 * From now on every call answers `401 session_expired`, and the tab is seen again after it was left, so that the page's live reads go
 * out at once (R-UI-213). The sign-in options are the installation's own, with public content (`publicContent`) or, answered in the
 * browser, without; the dialog's other way depends on it.
 */
async function endSession(page: Page, publicContent: boolean): Promise<void> {
  await page.route(isApi, async (route: Route) => {
    if (new URL(route.request().url()).pathname === '/api/v1/auth/login-options') {
      if (publicContent) return route.fallback();
      return amend<'LoginOptions'>(route, { publicContent: false });
    }
    return problem(route, {
      type: 'about:blank',
      title: 'Session expired',
      status: 401,
      code: 'session_expired',
      detail: 'The session has ended. Sign in again.',
    });
  });
  await visibility(page, 'hidden');
  await visibility(page, 'visible');
}

/** The answers of the walk: the session's end is what it renders. */
export const sessionEndExpected = [
  { match: /^(GET|HEAD) \/api\/v1\/\S+ answered 401$/, why: 'the walk answers every call with the end of the session; the visitor it continues as has no session' },
];

/**
 * The warning before the session ends (R-UI-002, WCAG 2.2.1): `whoami` answers in the browser that the session ends in three minutes,
 * so the warning stands at once after the load, at the top end under the top bar, over a screen that stays usable. Nothing is written.
 */
export async function* sessionExpiryWalk(page: Page): AsyncGenerator<string> {
  const whoami = (url: URL): boolean => url.pathname === '/api/v1/auth/whoami';
  const endsAt = new Date(Date.now() + 3 * 60_000).toISOString();
  await page.route(whoami, (route) =>
    amend<'Whoami'>(route, (body) => ({ ...body, credential: { ...body.credential, expiresAt: endsAt } })),
  );
  await page.reload();
  await expect(page.locator('quader-session-expiry [role="dialog"]')).toBeVisible();
  // Non-modal: the page keeps the focus and no backdrop covers it.
  await expect(page.locator('.quader-dialog-backdrop')).toHaveCount(0);
  yield 'warning';
  await page.unroute(whoami);
}
