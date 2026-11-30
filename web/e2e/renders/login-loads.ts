import { Page, Route, expect } from '@playwright/test';
import { holdCalls } from './routes';

const isLoginOptions = (url: URL): boolean => url.pathname === '/api/v1/auth/login-options';
const isProviderStart = (url: URL): boolean => /^\/auth\/oidc\/[^/]+\/start$/.test(url.pathname);

/**
 * The sign-in screen's two states that are the whole screen (R-UI-217, the owner of 2026-11-30): its options loading, held in the
 * browser, and the redirect to the profile's provider after its button, whose navigation the browser cancels, so the page stays
 * while it says where it leads.
 */
export async function* loginLoadsWalk(page: Page): AsyncGenerator<string> {
  const release = await holdCalls(page, isLoginOptions);
  await page.reload();
  await expect(page.locator('main quader-loading.quader-loading-page')).toBeVisible();
  yield 'loading';
  await release();
  await page.route(isProviderStart, (route: Route) => route.abort('aborted'));
  // The browser's navigation to the provider never ends here: the click does not wait for it.
  await page.locator('main .providers button').first().click({ noWaitAfter: true });
  await expect(page.locator('main quader-loading.quader-loading-page')).toBeVisible();
  yield 'redirecting';
  await page.unroute(isProviderStart);
}
