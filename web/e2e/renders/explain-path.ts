import { Page, expect } from '@playwright/test';

/**
 * **Explain a path** of the virtual npm repository npm (R-UI-022, R-REPO-019, Q-UI-2409), answered by the server: a path that names
 * nothing a member stores (the search), refused 400 not_applicable in the screen's own sentence without Retry; then a package's
 * document, explained member by member.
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
}
