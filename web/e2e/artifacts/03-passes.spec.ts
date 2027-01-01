import { expect, signInLocal, test } from '../support';

// After the journey with the token, as the audit log's journey runs after the ones whose events it reads.
test('passes: everything is there', async ({ page }) => {
  await signInLocal(page);
  await expect(page.locator('.user-name')).toHaveText('admin');
});
