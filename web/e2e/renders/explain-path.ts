import { Page, expect } from '@playwright/test';
import { problem } from './answer';

/**
 * **Explain a path** of the virtual npm repository npm (R-UI-022, R-REPO-019, Q-UI-2409), answered by the server: a path that names
 * nothing a member stores (the search), refused 422 not_applicable in the screen's own sentence without Retry; then a package's
 * document, explained member by member; then a version's document, which is read as the package's, named under the path (Q-UI-2410).
 */
export async function* explainPath(page: Page): AsyncGenerator<string> {
  const form = page.locator('main form.explain');
  const field = form.locator('input[name="samplePath"]');
  await field.fill('-/v1/search');
  await form.locator('button[type="submit"]').click();
  await expect(page.locator('main quader-error-notice [role="alert"]')).toBeVisible();
  await field.scrollIntoViewIfNeeded();
  yield 'refused';
  await field.fill('lodash');
  await form.locator('button[type="submit"]').click();
  await expect(page.locator('main [data-testid="vm-explanation"]')).toBeVisible();
  await expect(page.locator('main quader-error-notice')).toHaveCount(0);
  await field.scrollIntoViewIfNeeded();
  yield 'explained';
  await field.fill('lodash/latest');
  await form.locator('button[type="submit"]').click();
  await expect(page.locator('main [data-testid="vm-reads"]')).toBeVisible();
  await field.scrollIntoViewIfNeeded();
  yield 'reads';
}

/**
 * The documentation search refused (R-ANS-058, Q-UI-2410): a text that matches the documentation of too many collections, answered 422
 * in the browser as the server answers it, said in the tab's own sentence without Retry.
 */
export async function* documentationRefused(page: Page): AsyncGenerator<string> {
  await page.route(
    (url) => url.pathname === '/api/v1/search/documentation',
    (route) =>
      problem(route, {
        type: 'about:blank',
        title: 'Unprocessable Content',
        status: 422,
        code: 'validation_failed',
        detail: 'The search text matches the documentation of more collections than one request decides; type more of it.',
        errors: [
          {
            pointer: 'q',
            code: 'invalid_value',
            reason: 'too_broad',
            detail: 'matches the documentation of more collections than one request decides; type more of it',
          },
        ],
      }),
  );
  await page.reload();
  await expect(page.locator('main quader-error-notice [role="alert"]')).toBeVisible();
  yield 'refused';
}
